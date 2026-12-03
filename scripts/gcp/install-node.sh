#!/usr/bin/env bash
# Install fluentumd on a Debian 12 validator VM, or apply a shared genesis.
# Run as root. This script does not print private keys.
set -euo pipefail

HOME_DIR=/var/lib/fluentum
BIN_DEST=/usr/local/bin/fluentumd
SERVICE=fluentum-validator
USER_NAME=fluentum

usage() {
  echo "usage: install-node.sh install /path/to/fluentumd" >&2
  echo "       install-node.sh apply --genesis FILE --peers-file FILE --ip ADDR" >&2
  exit 2
}

require_root() {
  if [[ "$(id -u)" -ne 0 ]]; then
    echo "install-node.sh must run as root" >&2
    exit 1
  fi
}

reject_secret_files() {
  local dir="$1"
  if find "$dir" -type f \( -name 'priv_validator_key.json' -o -name 'node_key.json' -o -name 'key_seed.json' \) | grep -q .; then
    echo "refusing to copy a directory that contains validator key files" >&2
    exit 1
  fi
}

patch_toml() {
  python3 - "$1" "$2" <<'PY'
import sys
path, spec = sys.argv[1], sys.argv[2]
# spec is section=key=value lines, value is the raw TOML token
wanted = {}
for line in spec.splitlines():
    if not line.strip():
        continue
    section, key, value = line.split("=", 2)
    wanted.setdefault(section, {})[key] = value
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
missing = []
for sec, keys in wanted.items():
    for key in keys:
        if key not in seen[sec]:
            missing.append(f"{sec}.{key}")
if missing:
    sys.stderr.write("config is missing: " + ", ".join(missing) + "\n")
    sys.exit(1)
open(path, "w").write("\n".join(out) + "\n")
PY
}

install_binary() {
  local src="$1"
  if [[ ! -f "$src" ]]; then
    echo "binary not found: $src" >&2
    exit 1
  fi
  if command -v file >/dev/null && ! file "$src" | grep -q 'ELF 64-bit LSB executable, x86-64'; then
    echo "binary is not a linux/amd64 ELF: $src" >&2
    exit 1
  fi
  if ! id "$USER_NAME" >/dev/null 2>&1; then
    useradd --system --home "$HOME_DIR" --shell /usr/sbin/nologin "$USER_NAME"
  fi
  install -d -o "$USER_NAME" -g "$USER_NAME" -m 0700 "$HOME_DIR"
  install -m 0755 -o root -g root "$src" "$BIN_DEST"
  cat >"/etc/systemd/system/${SERVICE}.service" <<EOF
[Unit]
Description=Fluentum validator
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=${USER_NAME}
Group=${USER_NAME}
WorkingDirectory=${HOME_DIR}
ExecStart=${BIN_DEST} start --home ${HOME_DIR}
Restart=on-failure
RestartSec=5
LimitNOFILE=65535
NoNewPrivileges=true
PrivateTmp=true
ProtectHome=true
ProtectSystem=strict
ReadWritePaths=${HOME_DIR}

[Install]
WantedBy=multi-user.target
EOF
  systemctl daemon-reload
  echo "installed ${BIN_DEST}; service ${SERVICE} is not started"
}

apply_bundle() {
  local genesis="" peers="" ip=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --genesis) genesis="$2"; shift 2 ;;
      --peers-file) peers="$2"; shift 2 ;;
      --ip) ip="$2"; shift 2 ;;
      *) usage ;;
    esac
  done
  if [[ -z "$genesis" || -z "$peers" || -z "$ip" ]]; then
    usage
  fi
  if [[ ! -f "$HOME_DIR/config/priv_validator_key.json" ]]; then
    echo "run init-node.sh on this VM before apply" >&2
    exit 1
  fi
  reject_secret_files "$(dirname "$genesis")"
  python3 - "$genesis" <<'PY'
import json, sys
doc = json.load(open(sys.argv[1]))
if doc.get("chain_id") != "fluentum-testnet-1":
    sys.stderr.write("genesis chain_id is not fluentum-testnet-1\n")
    sys.exit(1)
PY
  local peer_line
  peer_line="$(tr -d '[:space:]' <"$peers")"
  if [[ -z "$peer_line" ]]; then
    echo "peers file is empty" >&2
    exit 1
  fi
  install -m 0644 -o "$USER_NAME" -g "$USER_NAME" "$genesis" "$HOME_DIR/config/genesis.json"
  patch_toml "$HOME_DIR/config/config.toml" "$(cat <<EOF
rpc=laddr="tcp://127.0.0.1:26657"
p2p=laddr="tcp://0.0.0.0:26656"
p2p=external_address="${ip}:26656"
p2p=persistent_peers="${peer_line}"
p2p=seeds=""
p2p=addr_book_strict=false
p2p=pex=false
EOF
)"
  patch_toml "$HOME_DIR/config/app.toml" "$(cat <<'EOF'
api=enable=false
api=address="tcp://127.0.0.1:1317"
grpc=address="127.0.0.1:9090"
EOF
)"
  chown "$USER_NAME:$USER_NAME" "$HOME_DIR/config/config.toml" "$HOME_DIR/config/app.toml"
  echo "applied genesis and peers; RPC and API stay on localhost"
}

require_root
cmd="${1:-}"
shift || true
case "$cmd" in
  install) install_binary "${1:-}" ;;
  apply) apply_bundle "$@" ;;
  *) usage ;;
esac
