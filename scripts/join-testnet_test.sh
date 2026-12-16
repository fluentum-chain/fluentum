#!/usr/bin/env bash
# Checks for scripts/join-testnet.sh that do not install a node.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
script="${root}/scripts/join-testnet.sh"

help_text="$(bash "$script" --help)"
grep -q "skips the hard-coded binary pin" <<<"$help_text"

# Peer exchange stays off, and small hosts keep the lower memory settings.
grep -q 'set_toml "$cfg" "p2p" pex false' "$script"
grep -q 'iavl-cache-size 50000' "$script"
grep -q 'GOMEMLIMIT=1000MiB' "$script"

refuse() {
  local home="$1"
  bash -c 'source "$1"; NODE_HOME="$2"; refuse_existing_node' _ "$script" "$home"
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

if ! refuse "${tmp}/absent"; then
  echo "missing node home was refused" >&2
  exit 1
fi

mkdir -p "${tmp}/partial/data"
printf 'x\n' > "${tmp}/partial/data/application.db"
if refuse "${tmp}/partial"; then
  echo "existing node home was accepted" >&2
  exit 1
fi

ln -s "${tmp}/absent-target" "${tmp}/dangling"
if refuse "${tmp}/dangling"; then
  echo "dangling node home symlink was accepted" >&2
  exit 1
fi

echo "join-testnet_test: ok"
