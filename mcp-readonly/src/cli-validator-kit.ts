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

function parseOptions(cmd: string, args: string[]) {
  const allowed = new Set<string>(["--help"]);
  if (cmd === "checklist" || cmd === "health") allowed.add("--json");
  if (cmd === "health") {
    allowed.add("--validator");
    allowed.add("--endpoint");
  }
  const values = new Map<string, string>();
  const switches = new Set<string>();
  for (let i = 0; i < args.length; i++) {
    const arg = args[i];
    const eq = arg.indexOf("=");
    const flag = arg.startsWith("--") && eq !== -1 ? arg.slice(0, eq) : arg;
    if (!allowed.has(flag)) throw new Error("Unknown or unsupported argument: " + arg);
    if (values.has(flag) || switches.has(flag)) throw new Error("Duplicate option: " + flag);
    if (flag === "--validator" || flag === "--endpoint") {
      const value = eq !== -1 ? arg.slice(eq + 1) : args[++i];
      if (value === undefined || value.trim() === "" || value.startsWith("-")) {
        throw new Error(flag + " requires a non-empty value.");
      }
      values.set(flag, value.trim());
    } else {
      if (eq !== -1) throw new Error(flag + " does not take a value.");
      switches.add(flag);
    }
  }
  return { values, switches };
}

async function main() {
  const args = process.argv.slice(2);
  const cmd = args[0];

  if (!cmd || cmd === "-h" || cmd === "--help") {
    if (args.length > 1) throw new Error("Unknown or unsupported argument: " + args[1]);
    printHelp();
    return;
  }
  if (cmd !== "checklist" && cmd !== "alerts" && cmd !== "health") {
    throw new Error("Unknown command: " + cmd);
  }

  const { values, switches } = parseOptions(cmd, args.slice(1));
  const asJson = switches.has("--json");
  if (switches.has("--help")) {
    printHelp();
    return;
  }

  if (cmd === "checklist") {
    const checklist = getValidatorJoinChecklist();
    console.log(asJson ? JSON.stringify(checklist, null, 2) : formatChecklistMarkdown(checklist));
    return;
  }

  if (cmd === "alerts") {
    console.log(getAlertHintsMarkdown());
    return;
  }

  const endpoint = values.get("--endpoint");
  const validator = values.get("--validator");
  const client = createClientFromEnv(endpoint ? { rpcUrl: endpoint, restUrl: endpoint } : undefined);
  const report = await runValidatorHealthCheck(client, { validator });
  if (asJson) {
    console.log(JSON.stringify(report, null, 2));
  } else {
    console.log("Fluentum Validator Health [" + report.overallStatus + "] — " + report.chainId + " @ height " + report.latestBlockHeight);
    console.log("Checked at: " + report.checkedAtUtc + " | Endpoint: " + report.endpoint.rpcUrl);
    for (const c of report.checks) {
      console.log("  [" + c.status + "] " + c.name + ": " + c.summary);
    }
  }
  process.exitCode = report.exitCode;
}

main().catch((err) => {
  console.error("fluentum-validator-kit error: " + (err instanceof Error ? err.message : String(err)));
  process.exitCode = 2;
});
