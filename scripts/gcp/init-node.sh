#!/usr/bin/env bash
# Create this VM's validator keys and print the public identity.
# Stdout is two lines: node_id and consensus_pubkey. Nothing else.
# The mnemonic, priv_validator_key.json, and node_key.json are not printed.
set -euo pipefail

# One source of truth with app.CoinType. Use a preset value, otherwise
# scripts/coin-type.sh next to this directory.
if [[ -z "${FLUENTUM_COIN_TYPE:-}" ]]; then
  _coin_type_sh="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/../coin-type.sh"
  if [[ ! -f "$_coin_type_sh" ]]; then
    echo "FLUENTUM_COIN_TYPE is unset and scripts/coin-type.sh was not found" >&2
    exit 1
  fi
  # shellcheck source=../coin-type.sh
  source "$_coin_type_sh"
fi

CHAIN_ID=fluentum-testnet-1
DENOM=uflumx
# Live testnet amounts: 10,000,000 FLUMX stake and account balance per validator.
# 1 flumx = 1_000_000 uflumx. Changing these defaults does not affect nodes
# that already have a genesis and gentx.
STAKE="10000000000000${DENOM}"
BALANCE="10000000000000${DENOM}"
HOME_DIR=/var/lib/fluentum
BIN="${FLUENTUMD:-/usr/local/bin/fluentumd}"
IP=""
MONIKER=""
RUN_AS=""

usage() {
  echo "usage: init-node.sh --ip ADDR --moniker NAME [--home DIR]" >&2
  exit 2
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --ip) IP="$2"; shift 2 ;;
    --moniker) MONIKER="$2"; shift 2 ;;
    --home) HOME_DIR="$2"; shift 2 ;;
    *) usage ;;
  esac
done

if [[ -z "$IP" || -z "$MONIKER" ]]; then
  usage
fi
if [[ ! "$IP" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "ip must be an IPv4 address" >&2
  exit 1
fi
if [[ ! -x "$BIN" ]]; then
  echo "fluentumd not found at $BIN" >&2
  exit 1
fi

if [[ "$(id -u)" -eq 0 && "$HOME_DIR" == /var/lib/fluentum ]]; then
  if ! id fluentum >/dev/null 2>&1; then
    echo "run install-node.sh install before init-node.sh" >&2
    exit 1
  fi
  RUN_AS=fluentum
  install -d -o fluentum -g fluentum -m 0700 "$HOME_DIR"
fi

run() {
  if [[ -n "$RUN_AS" ]]; then
    sudo -u "$RUN_AS" -- "$BIN" "$@"
  else
    "$BIN" "$@"
  fi
}

log() { printf '%s\n' "$*" >&2; }

if [[ ! -f "$HOME_DIR/config/priv_validator_key.json" ]]; then
  run init "$MONIKER" --chain-id "$CHAIN_ID" --home "$HOME_DIR" >/dev/null 2>&1
fi

if ! run keys show "$MONIKER" --address --keyring-backend test --home "$HOME_DIR" >/dev/null 2>&1; then
  # stdout is JSON and includes the mnemonic. It is parsed and discarded.
  addr="$(run keys add "$MONIKER" --keyring-backend test --home "$HOME_DIR" --coin-type "$FLUENTUM_COIN_TYPE" --no-backup --output json 2>/dev/null | python3 -c 'import json,sys; print(json.load(sys.stdin)["address"])')"
  run genesis add-genesis-account "$addr" "$BALANCE" --home "$HOME_DIR" >/dev/null 2>&1
fi

shopt -s nullglob
gentxs=("$HOME_DIR"/config/gentx/gentx-*.json)
shopt -u nullglob
if [[ ${#gentxs[@]} -eq 0 ]]; then
  run genesis gentx "$MONIKER" "$STAKE" \
    --home "$HOME_DIR" \
    --chain-id "$CHAIN_ID" \
    --keyring-backend test \
    --moniker "$MONIKER" \
    --ip "$IP" \
    --p2p-port 26656 \
    --commission-rate 0.1 \
    --commission-max-rate 0.2 \
    --commission-max-change-rate 0.01 \
    --min-self-delegation 1 >/dev/null 2>&1
fi

python3 - "$HOME_DIR/config/config.toml" "$IP" <<'PY'
import sys
path, ip = sys.argv[1], sys.argv[2]
wanted = {
    "rpc": {"laddr": '"tcp://127.0.0.1:26657"'},
    "p2p": {
        "laddr": '"tcp://0.0.0.0:26656"',
        "external_address": f'"{ip}:26656"',
        "addr_book_strict": "false",
        "pex": "false",
        "seeds": '""',
    },
}
section = ""
out = []
seen = {s: set() for s in wanted}
for raw in open(path):
    line = raw.rstrip("\n")
    stripped = line.strip()
    if stripped.startswith("[") and stripped.endswith("]") and "." not in stripped[1:-1]:
        section = stripped[1:-1]
    if section in wanted and "=" in line and not stripped.startswith("#"):
        key = line.split("=", 1)[0].strip()
        if key in wanted[section]:
            out.append(f"{key} = {wanted[section][key]}")
            seen[section].add(key)
            continue
    out.append(line)
missing = [f"{s}.{k}" for s, keys in wanted.items() for k in keys if k not in seen[s]]
if missing:
    sys.stderr.write("config is missing: " + ", ".join(missing) + "\n")
    sys.exit(1)
open(path, "w").write("\n".join(out) + "\n")
PY

node_id="$(run comet show-node-id --home "$HOME_DIR")"
pubkey="$(run comet show-validator --home "$HOME_DIR")"
python3 - "$HOME_DIR/public-identity.json" "$node_id" "$pubkey" <<'PY'
import json, sys
path, node_id, pubkey = sys.argv[1:]
if "priv" in pubkey.lower() or "mnemonic" in pubkey.lower():
    sys.stderr.write("refusing to write an identity that looks like key material\n")
    sys.exit(1)
doc = {
    "node_id": node_id.strip(),
    "consensus_pubkey": json.loads(pubkey),
}
json.dump(doc, open(path, "w"))
open(path, "a").write("\n")
PY
if [[ -n "$RUN_AS" ]]; then
  chown "$RUN_AS:$RUN_AS" "$HOME_DIR/public-identity.json" "$HOME_DIR/config/config.toml"
fi

# stdout is the public identity only
printf 'node_id=%s\n' "$node_id"
printf 'consensus_pubkey=%s\n' "$pubkey"
log "gentx is under $HOME_DIR/config/gentx/ (signed transaction, not a private key)"
log "copy that gentx and $HOME_DIR/public-identity.json to the coordinator"
log "do not copy priv_validator_key.json, node_key.json, or keyring-test/"
