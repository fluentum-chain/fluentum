#!/usr/bin/env bash
# Start four local validators and wait until they commit a block whose
# vote signatures use the hybrid scheme.
#
# Each home directory stands in for one VM. priv_validator_key.json,
# node_key.json, and the keyring stay in that home. The only files copied
# between homes are genesis.json and gentx JSON.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

bin="${BIN:-$root/build/fluentumd}"
if [[ ! -x "$bin" ]]; then
  echo "localnet: missing $bin" >&2
  exit 1
fi

base="$root/build/localnet"
rm -rf "$base"
mkdir -p "$base"
chain_id="fluentum-local-1"
algo="hybrid_ed25519_ml_dsa_65"
denom="uflumx"
stake="1000000000000${denom}"
balance="2000000000000${denom}"
pids=()

cleanup() {
  for pid in "${pids[@]:-}"; do
    if [[ -n "$pid" ]] && kill -0 "$pid" 2>/dev/null; then
      kill "$pid" 2>/dev/null || true
      wait "$pid" 2>/dev/null || true
    fi
  done
}
trap cleanup EXIT

home_of() { echo "$base/node$1"; }

init_node() {
  local i="$1"
  local home
  home="$(home_of "$i")"
  "$bin" init "validator-$i" \
    --chain-id "$chain_id" \
    --home "$home" \
    --consensus-key-algo "$algo" \
    >/dev/null 2>&1
  "$bin" keys add "val" \
    --keyring-backend test \
    --home "$home" \
    --key-type "$algo" \
    >/dev/null 2>&1
}

echo "localnet: initialising 4 validators"
for i in 0 1 2 3; do
  init_node "$i"
done

addresses=()
for i in 0 1 2 3; do
  addresses+=("$("$bin" keys show val --address --keyring-backend test --home "$(home_of "$i")")")
done

node0="$(home_of 0)"
for addr in "${addresses[@]}"; do
  "$bin" genesis add-genesis-account "$addr" "$balance" --home "$node0" --keyring-backend test
done
cp "$node0/config/genesis.json" "$base/shared-genesis.json"
for i in 1 2 3; do
  cp "$base/shared-genesis.json" "$(home_of "$i")/config/genesis.json"
done

echo "localnet: creating gentx files"
for i in 0 1 2 3; do
  "$bin" genesis gentx val "$stake" \
    --chain-id "$chain_id" \
    --keyring-backend test \
    --home "$(home_of "$i")" \
    --moniker "validator-$i" \
    --ip 127.0.0.1 \
    >/dev/null 2>&1
done

mkdir -p "$node0/config/gentx"
for i in 1 2 3; do
  cp "$(home_of "$i")/config/gentx/"*.json "$node0/config/gentx/"
done
"$bin" genesis collect-gentxs --home "$node0" >/dev/null 2>&1
final="$node0/config/genesis.json"
for i in 1 2 3; do
  cp "$final" "$(home_of "$i")/config/genesis.json"
done

python3 - "$base" <<'PY'
import json, pathlib, sys
base = pathlib.Path(sys.argv[1])
genesis = json.loads((base / "node0/config/genesis.json").read_text())
types = genesis["consensus"]["params"]["validator"]["pub_key_types"]
if types != ["hybrid_ed25519_ml_dsa_65"]:
    raise SystemExit(f"localnet: consensus key types are {types}")
# Staking validators are created from gentxs at InitChain, not written
# into staking.validators by collect-gentxs.
txs = genesis["app_state"]["genutil"]["gen_txs"]
if len(txs) != 4:
    raise SystemExit(f"localnet: expected 4 gentxs, found {len(txs)}")
for tx in txs:
    body = tx["body"]["messages"][0]
    kind = body["pubkey"]["@type"]
    signer = tx["auth_info"]["signer_infos"][0]["public_key"]["@type"]
    if kind != "/fluentum.crypto.hybrid.v1.PubKey" or signer != kind:
        raise SystemExit(f"localnet: gentx key types {kind} {signer}")
print("localnet: genesis has 4 hybrid gentxs")
PY

node_ids=()
for i in 0 1 2 3; do
  node_ids+=("$("$bin" comet show-node-id --home "$(home_of "$i")")")
done

python3 - "$base" <<'PY'
import pathlib, sys
base = pathlib.Path(sys.argv[1])
ports = [(26656, 26657, 9090, 6060), (26666, 26667, 9190, 6160), (26676, 26677, 9290, 6260), (26686, 26687, 9390, 6360)]
for i, (p2p, rpc, grpc, pprof) in enumerate(ports):
    cfg = (base / f"node{i}/config/config.toml").read_text()
    cfg = cfg.replace('laddr = "tcp://127.0.0.1:26656"', f'laddr = "tcp://127.0.0.1:{p2p}"', 1)
    cfg = cfg.replace('laddr = "tcp://127.0.0.1:26657"', f'laddr = "tcp://127.0.0.1:{rpc}"', 1)
    cfg = cfg.replace('pprof_laddr = "127.0.0.1:6060"', f'pprof_laddr = "127.0.0.1:{pprof}"', 1)
    cfg = cfg.replace("allow_duplicate_ip = false", "allow_duplicate_ip = true")
    cfg = cfg.replace("addr_book_strict = true", "addr_book_strict = false")
    cfg = cfg.replace('timeout_commit = "5s"', 'timeout_commit = "1s"')
    (base / f"node{i}/config/config.toml").write_text(cfg)
    app = (base / f"node{i}/config/app.toml").read_text()
    app = app.replace('address = "127.0.0.1:9090"', f'address = "127.0.0.1:{grpc}"', 1)
    (base / f"node{i}/config/app.toml").write_text(app)
print("localnet: rewrote listen addresses")
PY

# persistent peers use the public node id, not the node key file.
peers=()
p2p_ports=(26656 26666 26676 26686)
for i in 0 1 2 3; do
  peers+=("${node_ids[$i]}@127.0.0.1:${p2p_ports[$i]}")
done
joined=$(IFS=, ; echo "${peers[*]}")
for i in 0 1 2 3; do
  python3 - "$base/node$i/config/config.toml" "$joined" <<'PY'
import pathlib, re, sys
path, peers = sys.argv[1:]
file = pathlib.Path(path)
text = file.read_text()
updated, count = re.subn(r'(?m)^persistent_peers = ".*"$', f'persistent_peers = "{peers}"', text, count=1)
if count != 1:
    raise SystemExit("localnet: persistent_peers line missing")
file.write_text(updated)
PY
done

echo "localnet: starting 4 nodes"
for i in 0 1 2 3; do
  "$bin" start --home "$(home_of "$i")" >"$base/node$i.log" 2>&1 &
  pids+=("$!")
done

python3 - "$base" <<'PY'
import base64, json, pathlib, sys, time, urllib.request
base = pathlib.Path(sys.argv[1])
url = "http://127.0.0.1:26657/status"
deadline = time.time() + 180
height = 0
while time.time() < deadline:
    try:
        with urllib.request.urlopen(url, timeout=2) as resp:
            body = json.load(resp)
        height = int(body["result"]["sync_info"]["latest_block_height"])
        if height >= 3:
            break
    except Exception:
        pass
    time.sleep(1)
else:
    log = (base / "node0.log").read_text(errors="replace")[-4000:]
    raise SystemExit("localnet: height stayed below 3\n" + log)

with urllib.request.urlopen("http://127.0.0.1:26657/block?height=3", timeout=5) as resp:
    block = json.load(resp)
sigs = block["result"]["block"]["last_commit"]["signatures"]
sizes = []
for sig in sigs:
    raw = sig.get("signature")
    if not raw:
        continue
    decoded = base64.b64decode(raw)
    if len(decoded) < 4 or decoded[0] != 1 or decoded[1] != 1:
        raise SystemExit(f"localnet: signature is not hybrid: {decoded[:4].hex()}")
    sizes.append(len(decoded))
if len(sizes) < 4:
    raise SystemExit(f"localnet: expected 4 hybrid signatures, found {len(sizes)}")
summary = {
    "height": height,
    "commit_signature_count": len(sizes),
    "commit_signature_bytes": sizes,
    "commit_signature_bytes_total": sum(sizes),
}
(base / "summary.json").write_text(json.dumps(summary, indent=2) + "\n")
print("localnet:", json.dumps(summary))
PY

addr="${addresses[0]}"
balance_of() {
  "$bin" query bank balances "$addr" --home "$(home_of 0)" --node tcp://127.0.0.1:26657 -o json
}
echo "localnet: querying node 0"
before="$(balance_of)"
echo "localnet: stopping node 0"
kill -TERM "${pids[0]}"
wait "${pids[0]}" || true
echo "localnet: starting node 0 again"
"$bin" start --home "$(home_of 0)" >>"$base/node0.log" 2>&1 &
pids[0]=$!
python3 - <<'PY'
import json, time, urllib.request
url = "http://127.0.0.1:26657/status"
deadline = time.time() + 90
while time.time() < deadline:
    try:
        with urllib.request.urlopen(url, timeout=2) as resp:
            height = int(json.load(resp)["result"]["sync_info"]["latest_block_height"])
        if height >= 4:
            print(f"localnet: node 0 height {height} after restart")
            break
    except Exception:
        pass
    time.sleep(1)
else:
    raise SystemExit("localnet: node 0 height stayed below 4 after restart")
PY
after="$(balance_of)"
if [[ "$before" != "$after" ]]; then
  echo "localnet: balance changed after restart" >&2
  exit 1
fi
echo "localnet: balance unchanged after restart"
