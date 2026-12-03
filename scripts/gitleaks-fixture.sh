#!/usr/bin/env bash
# Scan the working tree, then prove that gitleaks detects a secret planted
# outside the repository. The planted file is removed on exit.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
gitleaks="${GITLEAKS:-gitleaks}"

if [[ ! -x "$gitleaks" ]]; then
  echo "gitleaks binary not found at $gitleaks" >&2
  exit 1
fi

echo "scanning the working tree with gitleaks (current files only)"
"$gitleaks" detect --no-git --source "$root" --redact --no-banner

tmp="$(mktemp -d)"
cleanup() {
  rm -rf "$tmp"
}
trap cleanup EXIT

python3 - "$tmp/fixture.txt" <<'PY'
import sys
path = sys.argv[1]
# Pieces are not a credential. Joined, they match the gitleaks Slack bot
# token rule. The joined value is written only in the temporary directory.
token = "xoxb-" + "123456789012-" + "123456789012-" + "abcdefghijklmnopqrstuvwx"
with open(path, "w", encoding="utf-8") as fh:
    fh.write("slack_bot_token=" + token + "\n")
PY

report="$tmp/report.json"
echo "scanning the planted fixture outside the repository"
set +e
"$gitleaks" detect --no-git --source "$tmp" --report-format json --report-path "$report" --no-banner --exit-code 1
rc=$?
set -e

python3 - "$report" "$rc" <<'PY'
import json
import sys
report, rc = sys.argv[1], int(sys.argv[2])
with open(report, encoding="utf-8") as fh:
    findings = json.load(fh)
if not isinstance(findings, list) or len(findings) == 0:
    print("gitleaks did not report the planted fixture", file=sys.stderr)
    sys.exit(1)
if rc == 0:
    print("gitleaks exited 0 after finding a secret", file=sys.stderr)
    sys.exit(1)
print(f"gitleaks reported {len(findings)} finding(s) in the planted fixture (exit {rc})")
PY
