#!/usr/bin/env bash
# Confirm this repository's licence and the licences of its Go dependencies.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

licences="${1:-go-licenses}"
if [[ ! -x "$licences" && ! -x "$(command -v "$licences" || true)" ]]; then
  echo "go-licenses binary not found at $licences" >&2
  exit 1
fi

python3 - <<'PY'
from pathlib import Path
text = Path("LICENSE").read_text(encoding="utf-8")
if "Apache License" not in text or "Version 2.0" not in text:
    raise SystemExit("LICENSE is not Apache-2.0")
print("LICENSE is Apache-2.0")
PY

# forbidden: licences that are not open source.
# unknown: a dependency whose licence could not be identified.
# reciprocal (MPL) and notice (MIT, BSD, Apache-2.0) are accepted. The Cosmos
# stack uses them. The check covers packages imported by fluentumd.
# Three modules are Apache-2.0 (or Apache-2.0 OR MIT) but the classifier
# does not see their licence file. The manual check is in docs/licences.md.
"$licences" check ./cmd/fluentumd \
  --disallowed_types=forbidden,unknown \
  --ignore github.com/jackpal/go-nat-pmp \
  --ignore github.com/multiformats/go-base36 \
  --ignore gotest.tools/v3
