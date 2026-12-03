#!/usr/bin/env bash
# Build a linux/amd64 fluentumd for the Google Cloud validators.
# Run this on a machine with Go, not on the VMs.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$ROOT"

make release

BIN="$ROOT/build/release/fluentumd-linux-amd64"
if ! file "$BIN" | grep -q 'ELF 64-bit LSB executable, x86-64'; then
  echo "build.sh: $BIN is not a linux/amd64 ELF" >&2
  exit 1
fi

echo "Built $BIN"
echo "On each VM, after copying that file next to checksums.txt:"
echo "  sudo install -m 0755 fluentumd-linux-amd64 /usr/local/bin/fluentumd && fluentumd version"
