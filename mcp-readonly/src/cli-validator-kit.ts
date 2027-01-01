#!/usr/bin/env node
import { createClientFromEnv } from "./client.js";
import { getAlertHintsMarkdown } from "./validator-kit/alerts.js";
import { formatChecklistMarkdown, getValidatorJoinChecklist } from "./validator-kit/checklist.js";
import { runValidatorHealthCheck } from "./validator-kit/health.js";

function printHelp() {
  console.log(`fluentum-validator-kit (strictly read-only — never touches validator keys)

Usage:
  fluentum-validator-kit checklist [--json]
  fluentum-validator-kit health [--validator <fluvaloper1...|fluvalcons1...|moniker>] [--endpoint <url>] [--json]
  fluentum-validator-kit alerts

Environment variables:
  FLUENTUM_ENDPOINT   Base RPC+REST URL (default: https://seed.fluentum.tech)
  FLUENTUM_RPC_URL    Optional RPC URL override
  FLUENTUM_REST_URL   Optional REST URL override
  FLUENTUM_TIMEOUT_MS Request timeout in milliseconds (default: 15000)
`);
}

function getFlagValue(args: string[], flag: string): string | undefined {
  const idx = args.indexOf(flag);
  if (idx === -1 || idx + 1 >= args.length) return undefined;
  return args[idx + 1];
}

async function main() {
  const args = process.argv.slice(2);
  const cmd = args[0];
  const asJson = args.includes("--json");

  if (!cmd || cmd === "-h" || cmd === "--help") {
    printHelp();
    process.exit(0);
  }

  if (cmd === "checklist") {
    const checklist = getValidatorJoinChecklist();
    if (asJson) {
      console.log(JSON.stringify(checklist, null, 2));
    } else {
      console.log(formatChecklistMarkdown(checklist));
    }
    process.exit(0);
  }

  if (cmd === "alerts") {
    console.log(getAlertHintsMarkdown());
    process.exit(0);
  }

  if (cmd === "health") {
    const endpoint = getFlagValue(args, "--endpoint");
    const validator = getFlagValue(args, "--validator");
    const client = createClientFromEnv(endpoint ? { rpcUrl: endpoint, restUrl: endpoint } : undefined);
    const report = await runValidatorHealthCheck(client, { validator });
    if (asJson) {
      console.log(JSON.stringify(report, null, 2));
    } else {
      console.log(`Fluentum Validator Health [${report.overallStatus}] — ${report.chainId} @ height ${report.latestBlockHeight}`);
      console.log(`Checked at: ${report.checkedAtUtc} | Endpoint: ${report.endpoint.rpcUrl}`);
      for (const c of report.checks) {
        console.log(`  [${c.status}] ${c.name}: ${c.summary}`);
      }
    }
    process.exit(report.exitCode);
  }

  console.error(`Unknown command: ${cmd}`);
  printHelp();
  process.exit(1);
}

main().catch((err) => {
  console.error(`fluentum-validator-kit error: ${err instanceof Error ? err.message : String(err)}`);
  process.exit(2);
});
