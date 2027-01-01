/**
 * Alerting thresholds and integration examples (cron, systemd, Prometheus/Alertmanager)
 * for Fluentum validator monitoring. Strictly read-only — never touches validator keys.
 */

export function getAlertHintsMarkdown(): string {
  return `# Fluentum Validator Alerting Hints (Read-Only)

All checks below use public or private-VPC read-only RPC/REST queries via \`fluentum-validator-kit\`.
Never place validator private keys (\`priv_validator_key.json\`, \`node_key.json\`, \`keyring-test/\`) on monitoring hosts.

## Recommended Thresholds (fluentum-testnet-1)

| Signal | Warn | Critical | Notes |
| --- | --- | --- | --- |
| \`catching_up\` | — | \`true\` | Node is behind chain tip and cannot sign consensus votes. |
| Block staleness | >= 30s | >= 120s | Compare \`latest_block_time\` against wall clock. |
| Missed blocks | >= 10% of jail budget (5/50) | >= 50% of jail budget (25/50) | Testnet slashing params: window 100 blocks, min signed 50% (jail at 50 missed). |
| Jailed / Tombstoned | — | \`jailed=true\` or \`tombstoned=true\` | Immediate operator page; tombstoned requires a new consensus key/validator. |
| Upgrade height ETA | <= 48h (or any active plan) | <= 12h | Prepare binary on host in advance, but do NOT replace running binary before halt height. |

## Exit Codes

\`fluentum-validator-kit health\` returns standard Nagios/cron exit codes:
- \`0\`: OK
- \`1\`: WARN
- \`2\`: CRITICAL

## 1) Cron + Webhook Example (every 2 minutes)

Save the script below as \`/usr/local/bin/fluentum-health-alert\` and make it executable. Cron does not load your shell environment, so add a line at the top of the script (after the shebang) to source a private environment file containing \`FLUENTUM_VALIDATOR\` and \`ALERT_WEBHOOK_URL\`. The webhook is sent by your operator-owned script, not by the MCP server or validator kit.

\`\`\`cron
*/2 * * * * /usr/local/bin/fluentum-health-alert
\`\`\`

\`\`\`bash
#!/usr/bin/env bash
set -uo pipefail
umask 077
TMP=$(mktemp -d) || exit 2
trap 'rm -rf "$TMP"' EXIT

rc=0
/usr/local/bin/fluentum-validator-kit health --validator "$FLUENTUM_VALIDATOR" --json \\
  > "$TMP/health.json" 2> "$TMP/error.txt" || rc=$?

if ! jq -se --arg rc "$rc" '
  length == 1 and
  (.[0] | type == "object" and
    (.exitCode == 0 or .exitCode == 1 or .exitCode == 2) and
    (.exitCode | tostring) == $rc and
    (.checks | type == "array"))
' "$TMP/health.json" >/dev/null 2>&1; then
  rc=2
  printf '%s\\n' '{"overallStatus":"CRITICAL","exitCode":2,"error":"Fluentum health check failed or returned invalid output"}' > "$TMP/health.json"
fi

if [ "$rc" -ne 0 ]; then
  curl -fsS -X POST -H 'Content-Type: application/json' \\
    -d @"$TMP/health.json" "$ALERT_WEBHOOK_URL" || exit 2
fi
exit "$rc"
\`\`\`

## 2) Prometheus Textfile Collector Example

Export the result into a node_exporter textfile directory (e.g. \`/var/lib/node_exporter/textfile_collector/fluentum.prom\`). Set \`FLUENTUM_VALIDATOR\` to your public validator operator address. If collection fails, the previous metrics are replaced with a critical result.

\`\`\`bash
#!/usr/bin/env bash
set -euo pipefail
umask 077
OUT=/var/lib/node_exporter/textfile_collector/fluentum.prom
TMP=$(mktemp -d) || exit 2
METRICS=""
trap 'rm -rf "$TMP"; if [ -n "$METRICS" ]; then rm -f "$METRICS"; fi' EXIT
METRICS=$(mktemp "$(dirname "$OUT")/.fluentum.XXXXXX")

rc=0
fluentum-validator-kit health --validator "$FLUENTUM_VALIDATOR" --json \\
  > "$TMP/health.json" 2> "$TMP/error.txt" || rc=$?

SUCCESS=0
CODE=2
HEIGHT=-1
MISSED=-1
if jq -se --arg rc "$rc" '
  length == 1 and
  (.[0] | type == "object" and
    (.exitCode == 0 or .exitCode == 1 or .exitCode == 2) and
    (.exitCode | tostring) == $rc and
    (.latestBlockHeight | type == "number") and
    (.checks | type == "array") and
    all(.checks[]; type == "object"))
' "$TMP/health.json" >/dev/null 2>&1; then
  SUCCESS=1
  CODE=$rc
  HEIGHT=$(jq -r '.latestBlockHeight' "$TMP/health.json")
  MISSED=$(jq -r '[.checks[] | select(.name == "missed_blocks") | if .details then .details.missedBlocksCounter else null end | numbers][0] // -1' "$TMP/health.json")
fi

cat > "$METRICS" <<EOF
# HELP fluentum_validator_health_collection_success Whether the health check returned a valid report
# TYPE fluentum_validator_health_collection_success gauge
fluentum_validator_health_collection_success $SUCCESS
# HELP fluentum_validator_health_exit_code 0=OK, 1=WARN, 2=CRITICAL
# TYPE fluentum_validator_health_exit_code gauge
fluentum_validator_health_exit_code $CODE
# HELP fluentum_latest_block_height Latest observed block height (-1 if unavailable)
# TYPE fluentum_latest_block_height gauge
fluentum_latest_block_height $HEIGHT
# HELP fluentum_validator_missed_blocks Missed blocks in current slashing window (-1 if unavailable)
# TYPE fluentum_validator_missed_blocks gauge
fluentum_validator_missed_blocks $MISSED
# HELP fluentum_validator_health_last_run_timestamp_seconds Time of the last health check
# TYPE fluentum_validator_health_last_run_timestamp_seconds gauge
fluentum_validator_health_last_run_timestamp_seconds $(date +%s)
EOF
chmod 0644 "$METRICS"
mv -f "$METRICS" "$OUT"
# Metrics, including critical ones, have been published.
exit 0
\`\`\`

## 3) Example Prometheus Alert Rules

\`\`\`yaml
groups:
  - name: fluentum-validator
    rules:
      - alert: FluentumValidatorCritical
        expr: fluentum_validator_health_exit_code == 2
        for: 2m
        labels:
          severity: critical
        annotations:
          summary: "Fluentum validator health CRITICAL"
          description: "Run fluentum-validator-kit health --json for full check breakdown."

      - alert: FluentumValidatorCollectionFailed
        expr: fluentum_validator_health_collection_success == 0
        for: 2m
        labels:
          severity: critical
        annotations:
          summary: "Fluentum validator health data could not be collected"

      - alert: FluentumValidatorMetricsStale
        expr: time() - fluentum_validator_health_last_run_timestamp_seconds > 600
        for: 2m
        labels:
          severity: warning
        annotations:
          summary: "Fluentum validator health metrics are stale"

      - alert: FluentumValidatorMissedBlocksHigh
        expr: fluentum_validator_missed_blocks >= 10
        for: 1m
        labels:
          severity: warning
        annotations:
          summary: "Fluentum validator missing blocks ({{ $value }})"
\`\`\`
`;
}
