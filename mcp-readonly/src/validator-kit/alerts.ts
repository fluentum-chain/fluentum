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

\`\`\`cron
*/2 * * * * /usr/local/bin/fluentum-validator-kit health --validator fluvaloper1... --json > /tmp/fluentum-health.json || curl -fsS -X POST -H 'Content-Type: application/json' -d @/tmp/fluentum-health.json "$ALERT_WEBHOOK_URL"
\`\`\`

## 2) Prometheus Textfile Collector Example

Export the JSON result into a node_exporter textfile directory (e.g. \`/var/lib/node_exporter/textfile_collector/fluentum.prom\`):

\`\`\`bash
#!/usr/bin/env bash
set -euo pipefail
OUT=/var/lib/node_exporter/textfile_collector/fluentum.prom
JSON=$(fluentum-validator-kit health --validator "$FLUENTUM_VALIDATOR" --json || true)
CODE=$(echo "$JSON" | jq -r '.exitCode')
HEIGHT=$(echo "$JSON" | jq -r '.latestBlockHeight')
MISSED=$(echo "$JSON" | jq -r '.checks[] | select(.name=="missed_blocks") | .details.missedBlocksCounter // -1')
cat <<EOF > "\${OUT}.tmp"
# HELP fluentum_validator_health_exit_code 0=OK, 1=WARN, 2=CRITICAL
# TYPE fluentum_validator_health_exit_code gauge
fluentum_validator_health_exit_code \${CODE}
# HELP fluentum_latest_block_height Latest observed block height
# TYPE fluentum_latest_block_height gauge
fluentum_latest_block_height \${HEIGHT}
# HELP fluentum_validator_missed_blocks Missed blocks in current slashing window
# TYPE fluentum_validator_missed_blocks gauge
fluentum_validator_missed_blocks \${MISSED}
EOF
mv "\${OUT}.tmp" "$OUT"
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
