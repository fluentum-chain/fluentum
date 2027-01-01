import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { createClientFromEnv } from "../client.js";
import { runValidatorHealthCheck } from "../validator-kit/health.js";

const ENABLED = process.env.FLUENTUM_LIVE_TEST === "1";

describe("Optional live smoke test (seed.fluentum.tech)", { skip: !ENABLED }, () => {
  const client = createClientFromEnv();

  it("reads chain status, latest blocks, validators, proposals, upgrade schedule, and validator health", async () => {
    const status = await client.getChainStatus();
    assert.equal(status.chainId, "fluentum-testnet-1");
    assert.ok(status.latestBlockHeight > 0);

    const latest = await client.getLatestBlocks(5);
    assert.equal(latest.count, 5);
    assert.ok((latest.averageBlockTimeSeconds ?? 0) > 0);

    const vals = await client.getValidators();
    assert.ok(vals.bondedValidators >= 1);
    assert.ok(vals.validators.some((v) => v.signingInfo !== null), "Expected at least one matched signing info");

    const props = await client.getProposals();
    assert.ok(props.length >= 1);

    const upgrade = await client.getUpgradeSchedule(50);
    assert.equal(upgrade.chainId, "fluentum-testnet-1");
    assert.ok((upgrade.averageBlockTimeSeconds ?? 0) > 0);

    const health = await runValidatorHealthCheck(client);
    assert.ok(["OK", "WARN", "CRITICAL"].includes(health.overallStatus));
  });
});
