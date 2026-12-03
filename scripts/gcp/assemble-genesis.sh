#!/usr/bin/env bash
# Build the shared genesis for fluentum-testnet-1 from four public identities
# and their gentx files. Gentxs are signed transactions. This script does not
# read or print priv_validator_key.json, node_key.json, or mnemonics.
set -euo pipefail

CHAIN_ID=fluentum-testnet-1
DENOM=uflumx
# Live testnet amounts (1 flumx = 1_000_000 uflumx):
# 10,000,000 FLUMX per validator, 960,000,000 FLUMX reserve, 1B total.
BALANCE="10000000000000${DENOM}"
RESERVE_BALANCE="960000000000000${DENOM}"
TOTAL_SUPPLY="1000000000000000"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
BIN="${FLUENTUMD:-$ROOT/build/fluentumd}"
OUT="$ROOT/build/gcp-testnet"
INPUT=""
RESERVE_ADDR=""

usage() {
  echo "usage: assemble-genesis.sh validators.json --reserve-address ADDR [--out DIR]" >&2
  exit 2
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --out) OUT="$2"; shift 2 ;;
    --reserve-address) RESERVE_ADDR="$2"; shift 2 ;;
    -h|--help) usage ;;
    *)
      if [[ -n "$INPUT" ]]; then
        usage
      fi
      INPUT="$1"
      shift
      ;;
  esac
done

if [[ -z "$INPUT" || ! -f "$INPUT" || -z "$RESERVE_ADDR" ]]; then
  usage
fi
if [[ ! "$RESERVE_ADDR" =~ ^flu1[0-9a-z]{38,60}$ || "$RESERVE_ADDR" == fluval* ]]; then
  echo "reserve-address must be a flu account address" >&2
  exit 1
fi
if [[ ! -x "$BIN" ]]; then
  echo "fluentumd not found at $BIN (set FLUENTUMD or run make build)" >&2
  exit 1
fi

if find "$OUT" -type f \( -name 'priv_validator_key.json' -o -name 'node_key.json' \) 2>/dev/null | grep -q .; then
  echo "refusing to write into $OUT because it already contains key files" >&2
  exit 1
fi

WORK="$(mktemp -d)"
cleanup() {
  rm -rf "$WORK"
}
trap cleanup EXIT

python3 - "$INPUT" "$WORK/checked.json" <<'PY'
import json, sys
src, dest = sys.argv[1:]
vals = json.load(open(src))
if not isinstance(vals, list) or len(vals) != 4:
    sys.stderr.write("validators.json must be a list of exactly 4 validators\n")
    sys.exit(1)
seen = set()
for i, val in enumerate(vals):
    for field in ("ip", "node_id", "consensus_pubkey", "gentx_file"):
        if field not in val:
            sys.stderr.write(f"validator {i} is missing {field}\n")
            sys.exit(1)
    ip = val["ip"]
    node_id = val["node_id"].lower()
    if ip.count(".") != 3:
        sys.stderr.write(f"bad ip {ip}\n")
        sys.exit(1)
    if len(node_id) != 40 or any(c not in "0123456789abcdef" for c in node_id):
        sys.stderr.write(f"bad node_id {node_id}\n")
        sys.exit(1)
    if node_id in seen:
        sys.stderr.write(f"duplicate node_id {node_id}\n")
        sys.exit(1)
    seen.add(node_id)
    pub = val["consensus_pubkey"]
    if pub.get("@type") != "/cosmos.crypto.ed25519.PubKey" or not pub.get("key"):
        sys.stderr.write(f"validator {i} consensus_pubkey is not an ed25519 pubkey\n")
        sys.exit(1)
    gentx = json.load(open(val["gentx_file"]))
    msgs = gentx["body"]["messages"]
    if len(msgs) != 1 or msgs[0].get("@type") != "/cosmos.staking.v1beta1.MsgCreateValidator":
        sys.stderr.write(f"gentx for {node_id} is not a MsgCreateValidator\n")
        sys.exit(1)
    if msgs[0]["pubkey"].get("key") != pub["key"]:
        sys.stderr.write(f"gentx pubkey does not match consensus_pubkey for {node_id}\n")
        sys.exit(1)
    memo = gentx["body"].get("memo", "")
    expected = f"{node_id}@{ip}:26656"
    if memo != expected:
        sys.stderr.write(f"gentx memo is {memo!r}, expected {expected!r}\n")
        sys.exit(1)
    signer = gentx["auth_info"]["signer_infos"][0]["public_key"]
    val["node_id"] = node_id
    val["signer_pubkey"] = signer
json.dump(vals, open(dest, "w"))
PY

mkdir -p "$WORK/home/config/gentx"
"$BIN" init coordinator --chain-id "$CHAIN_ID" --home "$WORK/home" >/dev/null 2>&1
# The coordinator init key is not a validator. Remove it before the temp dir is deleted.
rm -f "$WORK/home/config/priv_validator_key.json" "$WORK/home/config/node_key.json"
rm -rf "$WORK/home/keyring-test"

python3 - "$WORK/checked.json" "$WORK/home/config/gentx" <<'PY'
import json, os, shutil, sys
vals = json.load(open(sys.argv[1]))
gentx_dir = sys.argv[2]
os.makedirs(gentx_dir, exist_ok=True)
for val in vals:
    shutil.copy(val["gentx_file"], os.path.join(gentx_dir, val["node_id"] + ".json"))
PY

python3 - "$WORK/checked.json" "$BIN" "$WORK/addresses.txt" <<'PY'
import json, subprocess, sys
vals = json.load(open(sys.argv[1]))
binary = sys.argv[2]
lines = []
for val in vals:
    raw = json.dumps(val["signer_pubkey"])
    pub = subprocess.check_output([binary, "debug", "pubkey", raw], text=True)
    hex_addr = ""
    for line in pub.splitlines():
        if line.startswith("Address:"):
            hex_addr = line.split(":", 1)[1].strip()
    conv = subprocess.check_output([binary, "debug", "addr", hex_addr], text=True)
    addr = ""
    for line in conv.splitlines():
        if line.startswith("Bech32 Acc:"):
            addr = line.split(":", 1)[1].strip()
    if not addr.startswith("flu1"):
        sys.stderr.write("could not derive an account address from a gentx signer\n")
        sys.exit(1)
    lines.append(addr)
open(sys.argv[3], "w").write("\n".join(lines) + "\n")
PY
while read -r addr; do
  "$BIN" genesis add-genesis-account "$addr" "$BALANCE" --home "$WORK/home" >/dev/null
done <"$WORK/addresses.txt"
"$BIN" genesis add-genesis-account "$RESERVE_ADDR" "$RESERVE_BALANCE" --home "$WORK/home" >/dev/null

"$BIN" genesis collect-gentxs --home "$WORK/home" >/dev/null 2>&1

python3 - "$WORK/home/config/genesis.json" "$CHAIN_ID" "$TOTAL_SUPPLY" "$DENOM" <<'PY'
import json, sys
path, chain, total, denom = sys.argv[1:]
doc = json.load(open(path))
if doc.get("chain_id") != chain:
    sys.stderr.write("collected genesis has the wrong chain id\n")
    sys.exit(1)
genutil = doc["app_state"]["genutil"]
gentxs = genutil.get("gen_txs") or genutil.get("gentxs") or []
if len(gentxs) != 4:
    sys.stderr.write(f"expected 4 gentxs, found {len(gentxs)}\n")
    sys.exit(1)
zero = "0.000000000000000000"
mint = doc["app_state"]["mint"]
mint["minter"]["inflation"] = zero
mint["minter"]["annual_provisions"] = zero
mint["params"]["mint_denom"] = denom
mint["params"]["inflation_rate_change"] = zero
mint["params"]["inflation_max"] = zero
mint["params"]["inflation_min"] = zero
mint["params"]["max_supply"] = total
bank = doc["app_state"]["bank"]
amount = 0
for acc in bank.get("balances") or []:
    for coin in acc.get("coins") or []:
        if coin.get("denom") == denom:
            amount += int(coin["amount"])
if str(amount) != total:
    sys.stderr.write(f"bank balances total {amount}, expected {total}\n")
    sys.exit(1)
supply = bank.get("supply") or []
found = False
for coin in supply:
    if coin.get("denom") == denom:
        coin["amount"] = total
        found = True
        break
if not found:
    supply.append({"amount": total, "denom": denom})
bank["supply"] = supply
json.dump(doc, open(path, "w"))
open(path, "a").write("\n")
PY

mkdir -p "$OUT"
install -m 0644 "$WORK/home/config/genesis.json" "$OUT/genesis.json"
python3 - "$WORK/checked.json" "$OUT/persistent_peers.txt" <<'PY'
import json, sys
vals = json.load(open(sys.argv[1]))
peers = ",".join(f"{v['node_id']}@{v['ip']}:26656" for v in vals)
open(sys.argv[2], "w").write(peers + "\n")
print(f"wrote genesis and persistent_peers for {len(vals)} validators", file=sys.stderr)
PY

if find "$OUT" -type f \( -name 'priv_validator_key.json' -o -name 'node_key.json' -o -name 'key_seed.json' \) | grep -q .; then
  echo "assemble wrote key material; removing $OUT" >&2
  rm -rf "$OUT"
  exit 1
fi
