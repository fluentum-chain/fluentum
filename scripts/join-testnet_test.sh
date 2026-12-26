#!/usr/bin/env bash
# Checks that the retired scripts/join-testnet.sh installs nothing, exits
# non-zero for any arguments, and points to the join guide.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
script="${root}/scripts/join-testnet.sh"

for args in "" "--help" "--moniker test-node" "--moniker test-node --release-tag testnet-1"; do
  set +e
  # shellcheck disable=SC2086
  out="$(bash "$script" $args 2>&1)"
  rc=$?
  set -e
  if [[ "$rc" -eq 0 ]]; then
    echo "retired script exited 0 for args: '${args}'" >&2
    exit 1
  fi
  grep -q "https://fluentum.tech/join.html" <<<"$out"
  grep -q "releases/tag/testnet-1-secp" <<<"$out"
done

# The stub must not download, install or start anything.
if grep -Eq '^[^#]*\b(curl|wget|install|systemctl|useradd|fluentumd init)\b' "$script"; then
  echo "retired script still contains install commands" >&2
  exit 1
fi

echo "join-testnet_test: ok"
