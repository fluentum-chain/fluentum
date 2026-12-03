#!/usr/bin/env bash
# Run govulncheck and allow only the unexpired ids in scripts/govulncheck-allow.txt.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

govulncheck="${GOVULNCHECK:-govulncheck}"
mode="${1:-source}"
allow_file="$root/scripts/govulncheck-allow.txt"

if [[ ! -x "$govulncheck" && -z "$(command -v "$govulncheck" || true)" ]]; then
  echo "govulncheck binary not found at $govulncheck" >&2
  exit 1
fi

tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT

set +e
if [[ "$mode" == "binary" ]]; then
  if [[ $# -lt 2 ]]; then
    echo "usage: $0 binary <path-to-binary>" >&2
    exit 1
  fi
  "$govulncheck" -json -mode=binary "$2" >"$tmp"
else
  "$govulncheck" -json ./... >"$tmp"
fi
rc=$?
set -e

# govulncheck exits 0 when nothing reachable is found, 3 when reachable
# findings exist, and other codes on a tool failure.
if [[ "$rc" -ne 0 && "$rc" -ne 3 ]]; then
  echo "govulncheck failed (exit $rc)" >&2
  exit "$rc"
fi

python3 - "$tmp" "$allow_file" "$rc" <<'PY'
import datetime
import json
import sys

report, allow_path, rc = sys.argv[1], sys.argv[2], int(sys.argv[3])
today = datetime.date.today()

allowed = {}
with open(allow_path, encoding="utf-8") as fh:
    for lineno, line in enumerate(fh, 1):
        line = line.split("#", 1)[0].strip()
        if not line:
            continue
        parts = line.split()
        if len(parts) != 2:
            raise SystemExit(f"{allow_path}:{lineno}: expected 'ID YYYY-MM-DD'")
        allowed[parts[0]] = datetime.date.fromisoformat(parts[1])

reachable = set()
text = open(report, encoding="utf-8").read()
decoder = json.JSONDecoder()
index = 0
length = len(text)
while index < length:
    while index < length and text[index].isspace():
        index += 1
    if index >= length:
        break
    msg, index = decoder.raw_decode(text, index)
    finding = msg.get("finding")
    if not finding:
        continue
    trace = finding.get("trace") or []
    if any(frame.get("function") for frame in trace):
        reachable.add(finding["osv"])

expired = sorted(v for v, day in allowed.items() if day < today and v in reachable)
unexpected = sorted(reachable - set(allowed))
if expired or unexpected:
    if unexpected:
        print("reachable vulnerabilities without an exception:", ", ".join(unexpected), file=sys.stderr)
    if expired:
        print("exceptions past their review date:", ", ".join(expired), file=sys.stderr)
    sys.exit(1)

if not reachable:
    print("govulncheck: no reachable vulnerabilities")
else:
    print("govulncheck: reachable findings covered by unexpired exceptions:")
    for vid in sorted(reachable):
        print(f"  {vid} review by {allowed[vid].isoformat()}")
PY
