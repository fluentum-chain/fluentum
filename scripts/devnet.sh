#!/usr/bin/env bash
# Start a local Fluentum devnet and submit one bank send.
#
# Homes, keyrings, and consensus keys are written under build/devnet.
# That directory is gitignored. This script does not print mnemonics,
# private keys, or keyring files.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

BIN="${BIN:-$ROOT/build/fluentumd}"
BASE="${DEVNET_DIR:-$ROOT/build/devnet}"
DENOM="uflumx"
KEYRING="test"

mkdir -p "$BASE"
PIDFILE="$BASE/pids"
LOGDIR="$BASE/logs"
mkdir -p "$LOGDIR"
: >"$PIDFILE"

log() { printf '%s\n' "$*" >&2; }

stop_nodes() {
  if [[ -f "$PIDFILE" ]]; then
    while read -r pid; do
      if [[ -n "${pid}" ]] && kill -0 "$pid" 2>/dev/null; then
        kill "$pid" 2>/dev/null || true
        wait "$pid" 2>/dev/null || true
      fi
    done <"$PIDFILE"
    : >"$PIDFILE"
  fi
}

require_bin() {
  if [[ ! -x "$BIN" ]]; then
    make build
  fi
}

# Read a JSON field from a command's stdout. Stderr is discarded so a
# keys-add mnemonic warning cannot land in the script output.
json_field() {
  local field="$1"
  shift
  local out errfile
  errfile="$(mktemp)"
  if ! out="$("$@" --output json 2>"$errfile")"; then
    rm -f "$errfile"
    log "command failed: $1"
    return 1
  fi
  rm -f "$errfile"
  printf '%s' "$out" | python3 -c 'import json,sys; print(json.load(sys.stdin)[sys.argv[1]])' "$field"
}

start_node() {
  local home="$1"
  local name="$2"
  "$BIN" start --home "$home" --minimum-gas-prices "0${DENOM}" >"$LOGDIR/${name}.log" 2>&1 &
  echo $! >>"$PIDFILE"
}

wait_height() {
  local node="$1"
  local min_height="$2"
  local http="${node/tcp:\/\//http://}"
  local i height
  for i in $(seq 1 90); do
    if height="$(curl -sf "${http}/status" | python3 -c 'import json,sys; print(json.load(sys.stdin)["result"]["sync_info"]["latest_block_height"])' 2>/dev/null)"; then
      if [[ "$height" =~ ^[0-9]+$ ]] && (( height >= min_height )); then
        printf '%s' "$height"
        return 0
      fi
    fi
    sleep 1
  done
  log "timed out waiting for height >= ${min_height} on ${node}"
  return 1
}

assert_secp_account() {
  local home="$1"
  local node="$2"
  local addr="$3"
  local out
  if ! out="$("$BIN" query auth account "$addr" --home "$home" --node "$node" --output json 2>/dev/null)"; then
    log "account query failed for ${addr}"
    return 1
  fi
  printf '%s' "$out" | python3 -c '
import json, sys
want = "/cosmos.crypto.secp256k1.PubKey"
def find(obj):
    if isinstance(obj, dict):
        for key in ("@type", "type"):
            val = obj.get(key)
            if val == want:
                return val
        for val in obj.values():
            found = find(val)
            if found:
                return found
    elif isinstance(obj, list):
        for val in obj:
            found = find(val)
            if found:
                return found
    return ""
found = find(json.load(sys.stdin))
if found != want:
    raise SystemExit("account key is %s" % (found or "missing"))
'
}

assert_hybrid_commit() {
  local node="$1"
  local http="${node/tcp:\/\//http://}"
  python3 -c '
import base64, json, sys, urllib.request
url = sys.argv[1] + "/block"
with urllib.request.urlopen(url, timeout=5) as resp:
    block = json.load(resp)
sigs = block["result"]["block"]["last_commit"]["signatures"]
sizes = []
for sig in sigs:
    raw = sig.get("signature")
    if not raw:
        continue
    decoded = base64.b64decode(raw)
    if len(decoded) < 4 or decoded[0] != 1 or decoded[1] != 1:
        raise SystemExit("commit signature is not hybrid: %s" % decoded[:4].hex())
    sizes.append(len(decoded))
if not sizes:
    raise SystemExit("commit has no signatures")
print("hybrid commit signatures %d bytes %s" % (len(sizes), sizes))
' "$http"
}

send_tx() {
  local home="$1"
  local node="$2"
  local chain="$3"
  local from_key="$4"
  local to_addr="$5"
  local http="${node/tcp:\/\//http://}"
  local out code hash
  if ! out="$("$BIN" tx bank send "$from_key" "$to_addr" "1000${DENOM}" \
    --home "$home" --node "$node" --chain-id "$chain" --keyring-backend "$KEYRING" \
    --gas 200000 --gas-prices "0${DENOM}" --broadcast-mode sync --yes --output json 2>/dev/null)"; then
    log "bank send failed"
    return 1
  fi
  code="$(printf '%s' "$out" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("code", 0))')"
  hash="$(printf '%s' "$out" | python3 -c 'import json,sys; print(json.load(sys.stdin)["txhash"])')"
  if [[ "$code" != "0" || -z "$hash" ]]; then
    local raw
    raw="$(printf '%s' "$out" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("raw_log",""))' 2>/dev/null || true)"
    log "bank send rejected (code ${code}) ${raw}"
    return 1
  fi
  local i body tx_height tx_code
  for i in $(seq 1 40); do
    if body="$(curl -sf "${http}/tx?hash=0x${hash}" 2>/dev/null)"; then
      tx_height="$(printf '%s' "$body" | python3 -c 'import json,sys; print(json.load(sys.stdin)["result"]["height"])' 2>/dev/null || true)"
      tx_code="$(printf '%s' "$body" | python3 -c 'import json,sys; print(json.load(sys.stdin)["result"]["tx_result"]["code"])' 2>/dev/null || true)"
      if [[ "$tx_height" =~ ^[0-9]+$ && "$tx_code" == "0" ]]; then
        printf '%s %s' "$tx_height" "$hash"
        return 0
      fi
      if [[ "$tx_code" != "" && "$tx_code" != "0" ]]; then
        log "tx ${hash} included with code ${tx_code}"
        return 1
      fi
    fi
    sleep 1
  done
  log "timed out waiting for tx ${hash}"
  return 1
}

prove_single() {
  local home="$BASE/single"
  local chain="fluentum-local-1"
  local node="tcp://127.0.0.1:26657"
  rm -rf "$home"
  "$BIN" init localnode --chain-id "$chain" --home "$home" >"$LOGDIR/single-init.log" 2>&1
  local val recip
  val="$(json_field address "$BIN" keys add validator --keyring-backend "$KEYRING" --home "$home" --no-backup)"
  recip="$(json_field address "$BIN" keys add recipient --keyring-backend "$KEYRING" --home "$home" --no-backup)"
  "$BIN" genesis add-genesis-account "$val" "1000000000000${DENOM}" --home "$home" >"$LOGDIR/single-genesis.log" 2>&1
  "$BIN" genesis gentx validator "100000000${DENOM}" \
    --home "$home" \
    --chain-id "$chain" \
    --keyring-backend "$KEYRING" \
    --moniker localnode \
    --commission-rate 0.1 \
    --commission-max-rate 0.2 \
    --commission-max-change-rate 0.01 \
    --min-self-delegation 1 >>"$LOGDIR/single-genesis.log" 2>&1
  "$BIN" genesis collect-gentxs --home "$home" >>"$LOGDIR/single-genesis.log" 2>&1
  start_node "$home" single
  local height hash
  height="$(wait_height "$node" 2)"
  local sent
  if ! sent="$(send_tx "$home" "$node" "$chain" validator "$recip")"; then
    return 1
  fi
  read -r height hash <<<"$sent"
  assert_secp_account "$home" "$node" "$val"
  assert_hybrid_commit "$node"
  log "single height=${height} tx=${hash}"
  printf 'single %s %s\n' "$height" "$hash" >>"$BASE/result.txt"
}

prove_four() {
  local out="$BASE/testnet"
  local chain="fluentum-local-4"
  local node="tcp://127.0.0.1:26657"
  rm -rf "$out"
  "$BIN" testnet init-files \
    --chain-id "$chain" \
    --validator-count 4 \
    --single-host \
    --keyring-backend "$KEYRING" \
    --output-dir "$out" \
    --minimum-gas-prices "0${DENOM}" \
    --staking-denom "$DENOM" \
    --commit-timeout 1s \
    --home "$BASE/client" >"$LOGDIR/four-init.log" 2>&1
  local i home
  for i in 0 1 2 3; do
    home="$out/node${i}/fluentum"
    start_node "$home" "node${i}"
  done
  local height peers hash recip
  height="$(wait_height "$node" 2)"
  peers="$(curl -sf "http://127.0.0.1:26657/net_info" | python3 -c 'import json,sys; print(json.load(sys.stdin)["result"]["n_peers"])')"
  if (( peers < 1 )); then
    log "four-node network has no peers"
    return 1
  fi
  recip="$("$BIN" keys show node1 --address --keyring-backend "$KEYRING" --home "$out/node1/fluentum")"
  local sender sent
  sender="$("$BIN" keys show node0 --address --keyring-backend "$KEYRING" --home "$out/node0/fluentum")"
  if ! sent="$(send_tx "$out/node0/fluentum" "$node" "$chain" node0 "$recip")"; then
    return 1
  fi
  read -r height hash <<<"$sent"
  assert_secp_account "$out/node0/fluentum" "$node" "$sender"
  assert_hybrid_commit "$node"
  log "four height=${height} peers=${peers} tx=${hash}"
  printf 'four %s %s %s\n' "$height" "$peers" "$hash" >>"$BASE/result.txt"
}

trap 'stop_nodes' EXIT

cmd="${1:-prove}"
case "$cmd" in
  stop)
    stop_nodes
    log "stopped"
    ;;
  single)
    require_bin
    stop_nodes
    : >"$BASE/result.txt"
    prove_single
    ;;
  four)
    require_bin
    stop_nodes
    : >"$BASE/result.txt"
    prove_four
    ;;
  prove)
    require_bin
    stop_nodes
    : >"$BASE/result.txt"
    prove_single
    stop_nodes
    prove_four
    stop_nodes
    log "result file: build/devnet/result.txt"
    ;;
  *)
    log "usage: scripts/devnet.sh [prove|single|four|stop]"
    exit 2
    ;;
esac
