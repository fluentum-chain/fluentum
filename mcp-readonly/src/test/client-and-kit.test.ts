import { SAMPLE_CONS_ADDR, SAMPLE_TX_HASH, buildMockFetch } from "./fixture.js";
import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { FluentumClient, formatUflumxAsFlum } from "../client.js";
import { formatChecklistMarkdown, getValidatorJoinChecklist } from "../validator-kit/checklist.js";
import { runValidatorHealthCheck } from "../validator-kit/health.js";
import { getAlertHintsMarkdown } from "../validator-kit/alerts.js";

describe("FluentumClient (mocked HTTP)", () => {
  it("formats uflumx into FLUM display units", () => {
    assert.equal(formatUflumxAsFlum("1000000"), "1 FLUM");
    assert.equal(formatUflumxAsFlum("10500000"), "10.5 FLUM");
    assert.equal(formatUflumxAsFlum("1"), "0.000001 FLUM");
  });

  it("reads status, blocks, txs, accounts, validators, proposals, and upgrade schedule", async () => {
    const client = new FluentumClient({ fetchImpl: buildMockFetch() });

    const status = await client.getChainStatus();
    assert.equal(status.chainId, "fluentum-testnet-1");
    assert.equal(status.latestBlockHeight, 412200);
    assert.equal(status.catchingUp, false);

    const block = await client.getBlock();
    assert.equal(block.height, 412200);
    assert.equal(block.txCount, 1);

    const latest = await client.getLatestBlocks(3);
    assert.equal(latest.count, 3);
    assert.equal(latest.averageBlockTimeSeconds, 2);

    const tx = await client.getTx(SAMPLE_TX_HASH);
    assert.equal(tx.ok, true);
    assert.deepEqual(tx.messageTypes, ["/cosmos.gov.v1.MsgVote"]);

    const search = await client.searchTxs({ query: "tx.height>0" });
    assert.equal(search.count, 1);

    const acct = await client.getAccount("flu1nhxudv642tcf266var08frtys82wmgs5kzk49f");
    assert.equal(acct.exists, true);
    assert.equal(acct.balances[0]?.formatted, "10.5 FLUM");

    const vals = await client.getValidators();
    assert.equal(vals.bondedValidators, 1);
    assert.equal(vals.validators[0]?.consensusAddress, SAMPLE_CONS_ADDR);
    assert.equal(vals.validators[0]?.signingInfo?.missedBlocksCounter, 0);
    assert.equal(vals.validators[0]?.votingPowerPercent, 25);
    assert.equal(vals.slashingParams?.maxMissedBlocksBeforeJail, 50);

    const props = await client.getProposals();
    assert.equal(props.length, 1);
    assert.equal(props[0]?.id, "3");

    const prop = await client.getProposal("3");
    assert.equal(prop.liveTally?.yesCount, "3980100000000");

    const upgrade = await client.getUpgradeSchedule(100);
    assert.equal(upgrade.restCurrentPlanAvailable, true);
    assert.equal(upgrade.averageBlockTimeSeconds, 2);
    assert.equal(upgrade.activePlan?.name, "pq-step2-enable-pure");
    assert.equal(upgrade.activePlan?.blocksRemaining, 203800);
    assert.equal(upgrade.activePlan?.estimatedSecondsRemaining, 407600);
  });

  it("falls back cleanly to gov/v1 proposals when REST current_plan returns 403", async () => {
    const client = new FluentumClient({ fetchImpl: buildMockFetch({ restUpgradeBlocked: true }) });
    const upgrade = await client.getUpgradeSchedule(100);
    assert.equal(upgrade.restCurrentPlanAvailable, false);
    assert.equal(upgrade.activePlan, null);
    assert.equal(upgrade.pendingGovernanceUpgradeProposals.length, 1);
    assert.equal(upgrade.pendingGovernanceUpgradeProposals[0]?.name, "pq-step2-enable-pure");
    assert.equal(upgrade.pendingGovernanceUpgradeProposals[0]?.proposalId, "3");
    assert.equal(upgrade.pendingGovernanceUpgradeProposals[0]?.blocksRemaining, 203800);
  });
});

describe("Validator kit (checklist, health checks, alert hints)", () => {
  it("provides a complete join checklist grounded in fluentum-testnet-1 docs", () => {
    const checklist = getValidatorJoinChecklist();
    assert.equal(checklist.chainId, "fluentum-testnet-1");
    assert.ok(checklist.items.length >= 7);
    const md = formatChecklistMarkdown(checklist);
    assert.match(md, /fluentum-testnet-1/);
    assert.match(md, /382f2f8812f71a946eea8846a3b10f6e0f6caf695a11562252571a8d43e74c89/);
    assert.match(md, /NEVER handles validator keys/);
  });

  it("reports OK for a synced, healthy validator with 0 missed blocks", async () => {
    const client = new FluentumClient({
      fetchImpl: buildMockFetch({ restUpgradeBlocked: true, missedBlocks: 0, jailed: false }),
    });
    const report = await runValidatorHealthCheck(client, {
      validator: "val-1",
      nowMs: Date.parse("2027-01-01T02:00:05Z"),
    });
    assert.equal(report.overallStatus, "OK");
    assert.equal(report.exitCode, 0);
  });

  it("reports WARN for elevated missed blocks and CRITICAL for jailed or catching_up", async () => {
    const warnClient = new FluentumClient({
      fetchImpl: buildMockFetch({ restUpgradeBlocked: true, missedBlocks: 8, jailed: false }),
    });
    const warnReport = await runValidatorHealthCheck(warnClient, {
      validator: "val-1",
      nowMs: Date.parse("2027-01-01T02:00:05Z"),
    });
    assert.equal(warnReport.overallStatus, "WARN");
    assert.equal(warnReport.exitCode, 1);

    const critClient = new FluentumClient({
      fetchImpl: buildMockFetch({ restUpgradeBlocked: true, missedBlocks: 30, jailed: true, catchingUp: true }),
    });
    const critReport = await runValidatorHealthCheck(critClient, {
      validator: "val-1",
      nowMs: Date.parse("2027-01-01T02:00:05Z"),
    });
    assert.equal(critReport.overallStatus, "CRITICAL");
    assert.equal(critReport.exitCode, 2);
  });

  it("includes Prometheus and cron alerting hints without touching keys", () => {
    const md = getAlertHintsMarkdown();
    assert.match(md, /Prometheus/i);
    assert.match(md, /cron/i);
    assert.match(md, /Never place validator private keys/i);
  });
});
