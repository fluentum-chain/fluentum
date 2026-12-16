#!/usr/bin/env bash
# join-testnet.sh - install and start a fluentum-testnet-1 node on a Linux host.
#
# What it does, in order:
#   1. Checks you are root, the tools it needs exist, the moniker is valid and
#      no node home exists yet. Nothing is changed until these pass.
#   2. Downloads the pinned fluentumd release binary and SHA256SUMS.txt, and
#      verifies the sha256 BEFORE anything is installed.
#   3. Downloads genesis.json and verifies its sha256 against the pinned value.
#   4. Installs /usr/local/bin/fluentumd, creates the "fluentum" system user,
#      runs "fluentumd init" with the hybrid consensus key, installs the
#      genesis and edits config.toml / app.toml.
#   5. Installs and starts fluentumd.service, then prints the next steps.
#
# It never creates, prints or uploads an operator key. The consensus key is
# generated on this host by "fluentumd init" and stays in the node home.
#
# This is an early research testnet. It can be reset, it is not audited, and
# the test tokens have no value.
#
# Usage:
#   sudo ./join-testnet.sh --moniker my-node
#   ./join-testnet.sh --help

set -euo pipefail

# ---- pinned values -----------------------------------------------------------
# The release tag the binaries are downloaded from. Override with --release-tag
# or FLUENTUM_RELEASE_TAG. The default tag's binaries are built from commit
# 468f5a9be9b5. A non-default tag skips the hard-coded binary pin below and
# is checked only against that release's SHA256SUMS.txt.
DEFAULT_RELEASE_TAG="testnet-1"
RELEASE_BASE_URL="https://github.com/fluentum-chain/fluentum/releases/download"
# sha256 of the binaries in the default release tag. Checked in addition to
# SHA256SUMS.txt. A non-default --release-tag skips this pin.
PINNED_SHA256_AMD64="6bce08a2bd97d8e5b1c16673d0df326a787635af25b2f2d69b9b3e9b9acbdaf3"
PINNED_SHA256_ARM64="9b7e66884b89a7f407630582c6636e73a002a80c4581bc24c58c6b8093882754"

CHAIN_ID="fluentum-testnet-1"
CONSENSUS_ALGO="hybrid_ed25519_ml_dsa_65"
GENESIS_URL="https://fluentum.tech/genesis.json"
GENESIS_SHA256="382f2f8812f71a946eea8846a3b10f6e0f6caf695a11562252571a8d43e74c89"
SEED_ID="5a1cdecbffe9ea2750a11d7b97426b2ed76f2827"
SEED_ADDR="${SEED_ID}@seed.fluentum.tech:26656"

BIN_DEST="/usr/local/bin/fluentumd"
SVC_USER="fluentum"
SVC_HOME="/var/lib/fluentum"
NODE_HOME="${SVC_HOME}/.fluentum"
SERVICE_NAME="fluentumd.service"
SERVICE_FILE="/etc/systemd/system/${SERVICE_NAME}"
# Hosts with this much RAM or less get a smaller IAVL cache and a Go memory
# limit (3 GiB in KiB, as reported by /proc/meminfo).
LOW_RAM_KIB=3145728

MONIKER=""
RELEASE_TAG="${FLUENTUM_RELEASE_TAG:-$DEFAULT_RELEASE_TAG}"
TMP_DIR=""
LOW_RAM=0
ARCH=""
PINNED_SHA256=""
BINARY_TMP=""

log() { printf '==> %s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

usage() {
  cat <<EOF
Usage: join-testnet.sh --moniker NAME [--release-tag TAG]
       join-testnet.sh NAME

Install and start a ${CHAIN_ID} node. Run as root (for example with sudo).

Options:
  -m, --moniker NAME     Node name, 1-64 characters: letters, digits, . _ -
  -t, --release-tag TAG  Release to download the binary from
                         (default: ${DEFAULT_RELEASE_TAG}, or \$FLUENTUM_RELEASE_TAG).
                         A non-default tag skips the hard-coded binary pin
                         and is checked only against that release's SHA256SUMS.txt.
  -h, --help             Show this help

Files written:
  ${BIN_DEST}
  ${NODE_HOME}
  ${SERVICE_FILE}
EOF
}

cleanup() {
  if [[ -n "$TMP_DIR" && -d "$TMP_DIR" ]]; then
    rm -rf "$TMP_DIR"
  fi
}

parse_args() {
  while [[ $# -gt 0 ]]; do
    case "$1" in
      -h|--help) usage; exit 0 ;;
      -m|--moniker)
        [[ $# -ge 2 ]] || die "$1 needs a value"
        MONIKER="$2"; shift 2 ;;
      --moniker=*) MONIKER="${1#*=}"; shift ;;
      -t|--release-tag)
        [[ $# -ge 2 ]] || die "$1 needs a value"
        RELEASE_TAG="$2"; shift 2 ;;
      --release-tag=*) RELEASE_TAG="${1#*=}"; shift ;;
      -*) usage >&2; die "unknown option: $1" ;;
      *)
        [[ -z "$MONIKER" ]] || die "unexpected argument: $1"
        MONIKER="$1"; shift ;;
    esac
  done
}

validate_inputs() {
  [[ -n "$MONIKER" ]] || { usage >&2; die "a moniker is required (--moniker NAME)"; }
  [[ "$MONIKER" =~ ^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$ ]] \
    || die "invalid moniker: use 1-64 letters, digits, '.', '_' or '-', starting with a letter or digit"
  [[ "$RELEASE_TAG" =~ ^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$ ]] \
    || die "invalid release tag: $RELEASE_TAG"
}

require_root() {
  [[ "$(id -u)" -eq 0 ]] || die "run as root, for example: sudo $0 --moniker NAME"
}

require_tools() {
  local missing=() tool
  for tool in curl sha256sum systemctl useradd runuser install awk grep sed uname mktemp; do
    command -v "$tool" >/dev/null 2>&1 || missing+=("$tool")
  done
  [[ ${#missing[@]} -eq 0 ]] || die "missing required tools: ${missing[*]}"
  [[ -d /run/systemd/system ]] || die "systemd is not running on this host"
}

detect_arch() {
  [[ "$(uname -s)" == "Linux" ]] || die "this script supports Linux only"
  case "$(uname -m)" in
    x86_64|amd64)  ARCH="amd64"; PINNED_SHA256="$PINNED_SHA256_AMD64" ;;
    aarch64|arm64) ARCH="arm64"; PINNED_SHA256="$PINNED_SHA256_ARM64" ;;
    *) die "unsupported architecture: $(uname -m) (supported: x86_64, aarch64)" ;;
  esac
}

refuse_existing_node() {
  # Any existing path is a node home, including a partial directory that
  # does not yet have config.toml or the consensus key.
  if [[ -e "$NODE_HOME" || -L "$NODE_HOME" ]]; then
    die "a node home already exists at ${NODE_HOME}; refusing to overwrite it. Move it away on purpose if you want a fresh node."
  fi
}

# fetch URL DEST: download over HTTPS only, fail on HTTP errors.
fetch() {
  curl --fail --silent --show-error --location \
    --proto '=https' --tlsv1.2 --retry 3 --connect-timeout 15 \
    --output "$2" "$1"
}

# check_sha256 FILE EXPECTED: compare the sha256 of FILE with EXPECTED.
check_sha256() {
  local file="$1" expected="$2" actual
  actual="$(sha256sum "$file" | awk '{print $1}')"
  [[ "$actual" == "$expected" ]] || die "sha256 mismatch for $(basename "$file"): expected ${expected}, got ${actual}"
}

download_binary() {
  local name="fluentumd-linux-${ARCH}" url line_count
  url="${RELEASE_BASE_URL}/${RELEASE_TAG}"
  log "Downloading ${name} and SHA256SUMS.txt from release ${RELEASE_TAG}"
  fetch "${url}/${name}" "${TMP_DIR}/${name}"
  fetch "${url}/SHA256SUMS.txt" "${TMP_DIR}/SHA256SUMS.txt"

  log "Verifying binary sha256"
  line_count="$(grep -c -- "^[0-9a-f]\{64\}  ${name}\$" "${TMP_DIR}/SHA256SUMS.txt" || true)"
  [[ "$line_count" -eq 1 ]] || die "SHA256SUMS.txt must list ${name} exactly once (found ${line_count})"
  grep -- "^[0-9a-f]\{64\}  ${name}\$" "${TMP_DIR}/SHA256SUMS.txt" > "${TMP_DIR}/SHA256SUMS.one"
  (cd "$TMP_DIR" && sha256sum -c --strict SHA256SUMS.one >/dev/null) || die "binary does not match SHA256SUMS.txt"
  if [[ "$RELEASE_TAG" == "$DEFAULT_RELEASE_TAG" ]]; then
    check_sha256 "${TMP_DIR}/${name}" "$PINNED_SHA256"
  else
    log "Note: release tag ${RELEASE_TAG} is not the pinned default; only SHA256SUMS.txt was checked"
  fi
  BINARY_TMP="${TMP_DIR}/${name}"
}

download_genesis() {
  log "Downloading genesis.json and verifying sha256"
  fetch "$GENESIS_URL" "${TMP_DIR}/genesis.json"
  check_sha256 "${TMP_DIR}/genesis.json" "$GENESIS_SHA256"
}

install_binary() {
  log "Installing ${BIN_DEST}"
  install -m 0755 -o root -g root "$BINARY_TMP" "$BIN_DEST"
}

create_user() {
  if id "$SVC_USER" >/dev/null 2>&1; then
    log "User ${SVC_USER} already exists"
  else
    log "Creating system user ${SVC_USER}"
    useradd --system --home-dir "$SVC_HOME" --shell /usr/sbin/nologin "$SVC_USER"
  fi
  install -d -o "$SVC_USER" -g "$SVC_USER" -m 0700 "$SVC_HOME"
  install -d -o "$SVC_USER" -g "$SVC_USER" -m 0700 "$NODE_HOME"
}

init_node() {
  log "Initialising node home ${NODE_HOME} (consensus key: ${CONSENSUS_ALGO})"
  runuser -u "$SVC_USER" -- "$BIN_DEST" init "$MONIKER" \
    --chain-id "$CHAIN_ID" \
    --consensus-key-algo "$CONSENSUS_ALGO" \
    --home "$NODE_HOME" >/dev/null
  install -m 0600 -o "$SVC_USER" -g "$SVC_USER" "${TMP_DIR}/genesis.json" "${NODE_HOME}/config/genesis.json"
}

# set_toml FILE SECTION KEY RAW_VALUE
# Replace an existing "KEY = ..." line inside SECTION ("" is the top level,
# before the first [section] header). RAW_VALUE is written as is, so strings
# need their own quotes. Fails if the key is not found, so a changed default
# config cannot silently leave a setting unapplied.
set_toml() {
  local file="$1" section="$2" key="$3" value="$4" tmp
  tmp="$(mktemp)"
  if awk -v want_section="$section" -v want_key="$key" -v value="$value" '
      BEGIN { current = ""; done = 0 }
      /^[[:space:]]*\[/ {
        header = $0
        sub(/^[[:space:]]*\[+/, "", header)
        sub(/\]+[[:space:]]*(#.*)?$/, "", header)
        current = header
      }
      !done && current == want_section && $0 ~ ("^[[:space:]]*" want_key "[[:space:]]*=") {
        print want_key " = " value
        done = 1
        next
      }
      { print }
      END { exit(done ? 0 : 3) }
    ' "$file" > "$tmp"; then
    cat "$tmp" > "$file"
    rm -f "$tmp"
  else
    rm -f "$tmp"
    die "could not find '${key}' in [${section}] of ${file}"
  fi
}

detect_low_ram() {
  local mem_kib
  mem_kib="$(awk '/^MemTotal:/ {print $2}' /proc/meminfo)"
  [[ "$mem_kib" =~ ^[0-9]+$ ]] || die "could not read MemTotal from /proc/meminfo"
  if [[ "$mem_kib" -le "$LOW_RAM_KIB" ]]; then
    LOW_RAM=1
    log "Host RAM is ${mem_kib} KiB (<= ${LOW_RAM_KIB} KiB): using iavl-cache-size 50000 and GOMEMLIMIT=1000MiB"
  fi
}

configure_node() {
  local cfg="${NODE_HOME}/config/config.toml" app="${NODE_HOME}/config/app.toml"
  log "Configuring config.toml and app.toml"
  set_toml "$cfg" "" db_backend '"goleveldb"'
  set_toml "$cfg" "p2p" seeds "\"${SEED_ADDR}\""
  set_toml "$cfg" "p2p" persistent_peers "\"${SEED_ADDR}\""
  # TEMPORARY: peer exchange is off until the blocksync / seed PEX fix lands.
  # The node talks only to the seed above. Turn it back on when that fix is out.
  set_toml "$cfg" "p2p" pex false
  # RPC listens on loopback only. Do not expose it publicly.
  set_toml "$cfg" "rpc" laddr '"tcp://127.0.0.1:26657"'

  set_toml "$app" "" app-db-backend '"goleveldb"'
  set_toml "$app" "" minimum-gas-prices '"0uflumx"'
  if [[ "$LOW_RAM" -eq 1 ]]; then
    set_toml "$app" "" iavl-cache-size 50000
  fi
  chown -R "${SVC_USER}:${SVC_USER}" "$NODE_HOME"
}

install_service() {
  log "Installing ${SERVICE_FILE}"
  local mem_line=""
  if [[ "$LOW_RAM" -eq 1 ]]; then
    mem_line='Environment="GOMEMLIMIT=1000MiB"'
  fi
  {
    cat <<EOF
[Unit]
Description=Fluentum testnet node (${CHAIN_ID})
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=${SVC_USER}
Group=${SVC_USER}
WorkingDirectory=${SVC_HOME}
ExecStart=${BIN_DEST} start --home ${NODE_HOME}
EOF
    if [[ -n "$mem_line" ]]; then
      printf '%s\n' "$mem_line"
    fi
    cat <<EOF
Restart=on-failure
RestartSec=5
LimitNOFILE=65535
NoNewPrivileges=true
PrivateTmp=true
ProtectHome=true
ProtectSystem=strict
ReadWritePaths=${SVC_HOME}

[Install]
WantedBy=multi-user.target
EOF
  } > "$SERVICE_FILE"
  chmod 0644 "$SERVICE_FILE"
  systemctl daemon-reload
  systemctl enable --now "$SERVICE_NAME"
}

print_next_steps() {
  cat <<EOF

fluentumd is installed and running as ${SERVICE_NAME}.
Node home: ${NODE_HOME}
Logs:      journalctl -u fluentumd -f

Next steps
----------
1. Wait until the node has caught up (this prints "false" when it has):

     curl -s http://127.0.0.1:26657/status | jq .result.sync_info.catching_up

2. Create an operator key ON THIS HOST. Account derivation defaults to
   coin type 4400 (m/44'/4400'/0'/0/0). SLIP-44 coin type 4400 is
   registered as FLUM. The display ticker is FLUM. The flag below sets
   that path explicitly. Write the mnemonic down offline and never share
   it. The file keyring asks for a passphrase.

     sudo -u ${SVC_USER} fluentumd keys add validator --home ${NODE_HOME} \\
       --keyring-backend file --key-type ${CONSENSUS_ALGO} --coin-type 4400

   Show the address with:

     sudo -u ${SVC_USER} fluentumd keys show validator --address --home ${NODE_HOME} --keyring-backend file

3. Paste the flu1... address into the faucet to get test FLUM:

     https://fluentum.tech/faucet.html

4. Create the validator. Print the consensus public key, then put it in
   validator.json (in a directory the ${SVC_USER} user can read):

     sudo -u ${SVC_USER} fluentumd comet show-validator --home ${NODE_HOME}

     {
       "pubkey": {
         "@type": "/fluentum.crypto.hybrid.v1.PubKey",
         "key": "<BASE64_KEY_FROM_show-validator>"
       },
       "amount": "5000000uflumx",
       "moniker": "${MONIKER}",
       "commission-rate": "0.10",
       "commission-max-rate": "0.20",
       "commission-max-change-rate": "0.01",
       "min-self-delegation": "1"
     }

     sudo -u ${SVC_USER} fluentumd tx staking create-validator validator.json \\
       --from validator --home ${NODE_HOME} --keyring-backend file \\
       --chain-id ${CHAIN_ID} --gas auto --gas-adjustment 1.5 --gas-prices 0uflumx

Never share priv_validator_key.json, node_key.json, a mnemonic or the keyring.
This is an unaudited research testnet; test tokens have no value.
EOF
}

main() {
  parse_args "$@"
  validate_inputs
  require_root
  require_tools
  detect_arch
  refuse_existing_node

  TMP_DIR="$(mktemp -d)"
  trap cleanup EXIT

  download_binary
  download_genesis
  detect_low_ram

  install_binary
  create_user
  init_node
  configure_node
  install_service
  print_next_steps
}

# Run main only when executed, not when sourced, so the helpers can be tested.
if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  main "$@"
fi
