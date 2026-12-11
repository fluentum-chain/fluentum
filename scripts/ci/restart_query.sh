#!/usr/bin/env bash
# Start one node, query a balance, stop it, start it again, and query again.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"

bin="${BIN:-$root/build/fluentumd}"
if [[ ! -x "$bin" ]]; then
  echo "restart-query: missing $bin" >&2
  exit 1
fi

home="$(mktemp -d)"
cleanup() {
  if [[ -n "${pid:-}" ]] && kill -0 "$pid" 2>/dev/null; then
    kill -TERM "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -rf "$home"
}
trap cleanup EXIT

chain_id="t-1"
denom="uflumx"
rpc="127.0.0.1:27657"
grpc="127.0.0.1:29090"

"$bin" init node --chain-id "$chain_id" --home "$home" >/dev/null 2>&1
"$bin" keys add val --keyring-backend test --home "$home" --output json >"$home/key.json"
addr="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["address"])' "$home/key.json")"
"$bin" genesis add-genesis-account "$addr" "2000000000000${denom}" --home "$home" >/dev/null 2>&1
"$bin" genesis gentx val "1000000000000${denom}" --chain-id "$chain_id" --keyring-backend test --home "$home" >/dev/null 2>&1
"$bin" genesis collect-gentxs --home "$home" >/dev/null 2>&1

python3 - "$home" "$rpc" "$grpc" <<'PY'
import pathlib, sys
home, rpc, grpc = sys.argv[1:]
cfg = pathlib.Path(home, "config/config.toml")
text = cfg.read_text()
text = text.replace('laddr = "tcp://127.0.0.1:26657"', f'laddr = "tcp://{rpc}"', 1)
text = text.replace('laddr = "tcp://0.0.0.0:26656"', 'laddr = "tcp://127.0.0.1:27656"', 1)
text = text.replace('proxy_app = "tcp://127.0.0.1:26658"', 'proxy_app = "tcp://127.0.0.1:27658"', 1)
text = text.replace('pprof_laddr = "localhost:6060"', 'pprof_laddr = "127.0.0.1:27060"')
text = text.replace('pprof_laddr = "127.0.0.1:6060"', 'pprof_laddr = "127.0.0.1:27060"')
text = text.replace('timeout_commit = "5s"', 'timeout_commit = "200ms"', 1)
cfg.write_text(text)
app = pathlib.Path(home, "config/app.toml")
atext = app.read_text()
atext = atext.replace('address = "localhost:9090"', f'address = "{grpc}"')
atext = atext.replace('address = "127.0.0.1:9090"', f'address = "{grpc}"')
app.write_text(atext)
PY

start_node() {
  "$bin" start --home "$home" >"$home/node.log" 2>&1 &
  pid=$!
}

wait_height() {
  local want="$1"
  python3 - "$rpc" "$want" "$home/node.log" <<'PY'
import json, sys, time, urllib.request
rpc, want, log_path = sys.argv[1:]
want = int(want)
url = f"http://{rpc}/status"
deadline = time.time() + 90
while time.time() < deadline:
    try:
        with urllib.request.urlopen(url, timeout=2) as resp:
            body = json.load(resp)
        height = int(body["result"]["sync_info"]["latest_block_height"])
        if height >= want:
            print(height)
            raise SystemExit(0)
    except Exception:
        pass
    time.sleep(0.2)
log = open(log_path, errors="replace").read()[-3000:]
raise SystemExit("restart-query: height stayed below %s\n%s" % (want, log))
PY
}

query_balance() {
  "$bin" query bank balances "$addr" --home "$home" --node "tcp://$rpc" -o json
}

start_node
first="$(wait_height 2)"
before="$(query_balance)"
python3 -c 'import json,sys; body=json.loads(sys.argv[1]); assert any(c["denom"]=="uflumx" and int(c["amount"])>0 for c in body["balances"])' "$before"

kill -TERM "$pid"
set +e
wait "$pid"
status=$?
set -e
pid=""
echo "restart-query: SIGTERM exit status $status"
if grep -q 'panic:' "$home/node.log"; then
  echo "restart-query: log shows a panic" >&2
  tail -40 "$home/node.log" >&2
  exit 1
fi
if [[ "$status" -ne 0 ]]; then
  echo "restart-query: shutdown status $status" >&2
  tail -40 "$home/node.log" >&2
  exit 1
fi

start_node
second="$(wait_height "$((first + 1))")"
after="$(query_balance)"
if [[ "$before" != "$after" ]]; then
  echo "restart-query: balance changed" >&2
  echo "$before" >&2
  echo "$after" >&2
  exit 1
fi
echo "restart-query: height ${first} then ${second}, balance unchanged"
