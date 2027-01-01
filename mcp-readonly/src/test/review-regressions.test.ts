import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { execFile } from "node:child_process";
import { promisify } from "node:util";
import { fileURLToPath } from "node:url";
import { mkdtemp, readFile, rm, writeFile, chmod, mkdir } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { FluentumClient, createClientFromEnv, type FetchLike } from "../client.js";
import { runValidatorHealthCheck } from "../validator-kit/health.js";
import { formatChecklistMarkdown, getValidatorJoinChecklist } from "../validator-kit/checklist.js";
import { getAlertHintsMarkdown } from "../validator-kit/alerts.js";
import { buildMockFetch, makeJsonResponse } from "./fixture.js";

const exec = promisify(execFile);
const cli = fileURLToPath(new URL("../cli-validator-kit.js", import.meta.url));
const NOW = Date.parse("2027-01-01T02:00:05Z");
const SIGNING = "/cosmos/slashing/v1beta1/signing_infos";
const REST_UPGRADE = "/cosmos/upgrade/v1beta1/current_plan";
const GOV = "/cosmos/gov/v1/proposals";

function status(overrides: Record<string, unknown> = {}, network = "fluentum-testnet-1", time = "2027-01-01T02:00:00Z") {
  return {
    jsonrpc: "2.0",
    id: -1,
    result: {
      node_info: { network, moniker: "test-node", id: "node123", version: "0.39.0" },
      sync_info: {
        latest_block_height: "412200",
        latest_block_time: time,
        latest_block_hash: "HASH412200",
        earliest_block_height: "1",
        catching_up: false,
        ...overrides,
      },
    },
  };
}

type Override = (base: Response) => Response | Promise<Response>;

function mocked(overrides: Record<string, Override> = {}, blocked = true): FetchLike {
  const base = buildMockFetch({ restUpgradeBlocked: blocked });
  return async (input, init) => {
    const path = new URL(String(input)).pathname;
    const response = await base(input, init);
    return overrides[path] ? overrides[path](response) : response;
  };
}

function listen(server: Server): Promise<string> {
  return new Promise((resolve) =>
    server.listen(0, "127.0.0.1", () => resolve("http://127.0.0.1:" + (server.address() as AddressInfo).port)),
  );
}
function close(server: Server): Promise<void> {
  server.closeAllConnections();
  return new Promise((resolve, reject) => server.close((err) => (err ? reject(err) : resolve())));
}

async function withServer(fetchMock: FetchLike, fn: (url: string) => Promise<void>) {
  const server = createServer(async (req, res) => {
    const response = await fetchMock("http://127.0.0.1" + (req.url ?? "/"), { method: req.method });
    res.writeHead(response.status, { "Content-Type": "application/json" });
    res.end(await response.text());
  });
  const url = await listen(server);
  try {
    await fn(url);
  } finally {
    await close(server);
  }
}

async function runCli(args: string[], env: NodeJS.ProcessEnv = {}) {
  const cleanEnv = { ...process.env };
  for (const k of ["FLUENTUM_ENDPOINT", "FLUENTUM_RPC_URL", "FLUENTUM_REST_URL", "FLUENTUM_TIMEOUT_MS"]) delete cleanEnv[k];
  try {
    const r = await exec(process.execPath, [cli, ...args], { env: { ...cleanEnv, ...env }, timeout: 10000 });
    return { code: 0, stdout: r.stdout, stderr: r.stderr };
  } catch (err: any) {
    if (typeof err.code !== "number") throw err;
    return { code: err.code as number, stdout: String(err.stdout ?? ""), stderr: String(err.stderr ?? "") };
  }
}

async function health(overrides: Record<string, Override> = {}, blocked = true, validator?: string) {
  return runValidatorHealthCheck(new FluentumClient({ fetchImpl: mocked(overrides, blocked) }), { nowMs: NOW, validator });
}

function check(report: Awaited<ReturnType<typeof runValidatorHealthCheck>>, name: string) {
  const found = report.checks.find((c) => c.name === name);
  assert.ok(found, "missing check " + name);
  return found;
}

async function modify(base: Response, fn: (data: any) => void): Promise<Response> {
  const data = await base.json();
  fn(data);
  return makeJsonResponse(data);
}

const json = (body: unknown, code = 200): Override => () => makeJsonResponse(body, code);

function freshStatus(): Override {
  return () => makeJsonResponse(status({}, "fluentum-testnet-1", new Date().toISOString()));
}

async function cliHealth(overrides: Record<string, Override>) {
  let result!: Awaited<ReturnType<typeof runCli>>;
  await withServer(mocked({ "/status": freshStatus(), ...overrides }), async (url) => {
    result = await runCli(["health", "--endpoint", url, "--json"]);
  });
  return result;
}

function varint(n: number): number[] {
  const out: number[] = [];
  while (n >= 128) {
    out.push((n & 127) | 128);
    n = Math.floor(n / 128);
  }
  out.push(n);
  return out;
}

function abciPlan(name: string, height: number): string {
  const plan = Buffer.from([
    0x0a, ...varint(Buffer.byteLength(name)), ...Buffer.from(name),
    0x18, ...varint(height),
    0x22, 2, ...Buffer.from("{}"),
  ]);
  return Buffer.from([0x0a, ...varint(plan.length), ...plan]).toString("base64");
}

function proposals(proposalStatus: string) {
  return {
    proposals: [{
      id: "3",
      title: "Upgrade",
      status: proposalStatus,
      messages: [{
        "@type": "/cosmos.upgrade.v1beta1.MsgSoftwareUpgrade",
        plan: { name: "pq-step2-enable-pure", height: "616000", info: "{}" },
      }],
    }],
  };
}

describe("Review regressions: health fails safe", () => {
  it("B1: health exits non-zero for malformed /status responses and invalid block times", async () => {
    const missing = (field: string) => {
      const s: any = status();
      delete s.result.sync_info[field];
      return s;
    };
    const cases: unknown[] = [
      {},
      null,
      [],
      { jsonrpc: "2.0", id: -1, error: { code: -32603, message: "internal" } },
      { ...status(), error: { code: -32603, message: "internal" } },
      missing("latest_block_time"),
      missing("latest_block_height"),
      missing("catching_up"),
      status({ latest_block_time: "not-a-time" }),
      status({ latest_block_time: "2027-02-31T00:00:00Z" }),
      status({ latest_block_height: "412200bad" }),
      status({ latest_block_height: "0" }),
      status({ catching_up: "false" }),
      status({}, ""),
    ];

    const healthy = await cliHealth({});
    assert.equal(healthy.code, 0, healthy.stderr + healthy.stdout);

    let current: unknown = null;
    await withServer(mocked({ "/status": () => makeJsonResponse(current) }), async (url) => {
      for (const body of cases) {
        current = body;
        const result = await runCli(["health", "--endpoint", url, "--json"]);
        assert.equal(result.code, 2, JSON.stringify(body) + " => " + result.stdout + result.stderr);
        assert.doesNotMatch(result.stdout, /"overallStatus": "OK"/);
      }
    });

    const client = new FluentumClient({ fetchImpl: mocked() });
    const valid = await client.getChainStatus();
    client.getChainStatus = async () => ({ ...valid, latestBlockTime: "" });
    const report = await runValidatorHealthCheck(client, { nowMs: NOW });
    assert.equal(check(report, "node_synced").status, "CRITICAL");
    assert.equal(report.exitCode, 2);
  });

  it("B2: fleet health warns when signing info is unavailable or malformed", async () => {
    assert.equal((await health()).exitCode, 0);
    const mutateInfo = (fn: (info: any) => void): Override => (base) => modify(base, (data) => fn(data.info[0]));
    const cases: Record<string, Record<string, Override>> = {
      "503": { [SIGNING]: json({ error: "unavailable" }, 503) },
      "invalid json": { [SIGNING]: () => new Response("not json", { status: 200 }) },
      "null": { [SIGNING]: json(null) },
      "object": { [SIGNING]: json({}) },
      "empty list": { [SIGNING]: json({ info: [] }) },
      "null entry": { [SIGNING]: json({ info: [null] }) },
      "bad counter": { [SIGNING]: mutateInfo((i) => { i.missed_blocks_counter = "bad"; }) },
      "partial counter": { [SIGNING]: mutateInfo((i) => { i.missed_blocks_counter = "0bad"; }) },
      "missing counter": { [SIGNING]: mutateInfo((i) => { delete i.missed_blocks_counter; }) },
      "bad tombstone": { [SIGNING]: mutateInfo((i) => { i.tombstoned = "false"; }) },
      "rpc validators unavailable": { "/validators": json({}, 503) },
      "slashing params unavailable": { "/cosmos/slashing/v1beta1/params": json({}, 503) },
    };
    for (const [name, overrides] of Object.entries(cases)) {
      const report = await health(overrides);
      assert.notEqual(report.exitCode, 0, name);
      assert.notEqual(check(report, "missed_blocks").status, "OK", name);
      assert.doesNotMatch(check(report, "missed_blocks").summary, /All bonded validators within missed-block threshold/, name);
    }

    const result = await cliHealth(cases["503"]);
    assert.equal(result.code, 1, result.stderr);
    assert.equal(JSON.parse(result.stdout).overallStatus, "WARN");

    const single = await health(cases["503"], true, "val-1");
    assert.notEqual(single.exitCode, 0);
  });

  it("B3: upgrade status is unknown and health warns when upgrade queries fail", async () => {
    const cases: Record<string, Override>[] = [
      { [REST_UPGRADE]: json({}, 403), [GOV]: json({}, 503), "/abci_query": json({}, 403) },
      { [REST_UPGRADE]: json({}, 503), [GOV]: json({}, 503), "/abci_query": json({}, 503) },
      { [GOV]: () => new Response("not json", { status: 200 }), "/abci_query": json({}, 403) },
      { [GOV]: json({ proposals: [] }), "/abci_query": json({ error: { code: -32603 } }) },
      { [GOV]: json({ proposals: [] }), "/abci_query": json({ result: { response: { code: 0, value: "/w==" } } }) },
      { [GOV]: json({}), "/abci_query": json({ result: { response: { code: 0, value: "" } } }) },
    ];
    for (const overrides of cases) {
      const upgrade = await new FluentumClient({ fetchImpl: mocked(overrides) }).getUpgradeSchedule();
      assert.equal(upgrade.status, "unknown");
      assert.ok(upgrade.dataErrors.length > 0);
      const report = await health(overrides);
      assert.notEqual(report.exitCode, 0);
      assert.equal(check(report, "upgrade_readiness").status, "WARN");
      assert.match(check(report, "upgrade_readiness").summary, /unknown/i);
      assert.doesNotMatch(check(report, "upgrade_readiness").summary, /No scheduled or pending software upgrades/);
    }

    const none = {
      [GOV]: json({ proposals: [] }),
      "/abci_query": json({ result: { response: { code: 0, value: "" } } }),
    };
    assert.equal((await new FluentumClient({ fetchImpl: mocked(none) }).getUpgradeSchedule()).status, "none");
    assert.equal((await health(none)).exitCode, 0);

    const decoded = await new FluentumClient({
      fetchImpl: mocked({
        "/abci_query": json({ result: { response: { code: 0, value: abciPlan("pq-step2-enable-pure", 616000) } } }),
      }),
    }).getUpgradeSchedule();
    assert.equal(decoded.status, "scheduled");
    assert.equal(decoded.activePlan?.source, "abci_current_plan");
    assert.equal(decoded.activePlan?.name, "pq-step2-enable-pure");
    assert.equal(decoded.activePlan?.height, 616000);
    assert.equal(decoded.activePlan?.info, "{}");
    assert.match(decoded.notes.join(" "), /Jan 6, 2027/);

    const result = await cliHealth(cases[0]);
    assert.equal(result.code, 1, result.stderr);
  });

  it("B4: checklist requires the current PQ Step 1 build and hybrid handshake", async () => {
    const checklist = getValidatorJoinChecklist();
    assert.equal(checklist.releaseRef, "605875bb73ed80ef82eb17e8c28569c56a19a5f0");
    assert.equal(checklist.releaseTag, "testnet-1-pq-step1");
    assert.equal(checklist.buildCommand, "make release UPGRADE_RELEASE=pre-pq-step2");
    assert.equal(checklist.binarySha256, "bf647c84b4a49e1c91127f02ede094e6ef97013f4b30c4e8ae77caf4018a1ab8");

    const md = formatChecklistMarkdown(checklist);
    assert.doesNotMatch(md, /15b66137/);
    assert.doesNotMatch(md, /optional hybrid/i);
    assert.match(md, /hybrid .*handshake is required/i);
    assert.match(md, /handshake = "hybrid-required"/);
    assert.match(md, /pq_identity_mode = "pq-identity-preferred"/);
    assert.match(md, /pq_shadow_verify = true/);
    assert.match(md, /616000/);
    assert.match(md, /conditional on .*Jan 6, 2027/);

    const result = await runCli(["checklist"]);
    assert.equal(result.code, 0);
    assert.match(result.stdout, /testnet-1-pq-step1/);
    assert.doesNotMatch(result.stdout, /15b66137/);
  });
});

describe("Review regressions: transport, upgrades, and CLI", () => {
  it("does not let a passed proposal override an authoritative empty current plan", async () => {
    const passed = json(proposals("PROPOSAL_STATUS_PASSED"));
    const rest = await new FluentumClient({
      fetchImpl: mocked({ [REST_UPGRADE]: json({ plan: null }), [GOV]: passed }, false),
    }).getUpgradeSchedule();
    assert.equal(rest.activePlan, null);
    assert.equal(rest.status, "none");

    const abci = await new FluentumClient({ fetchImpl: mocked({ [GOV]: passed }) }).getUpgradeSchedule();
    assert.equal(abci.activePlan, null);
    assert.equal(abci.status, "none");

    const pending = await new FluentumClient({
      fetchImpl: mocked({ [REST_UPGRADE]: json({ plan: null }) }, false),
    }).getUpgradeSchedule();
    assert.equal(pending.activePlan, null);
    assert.equal(pending.status, "pending");
    assert.equal(pending.pendingGovernanceUpgradeProposals.length, 1);
  });

  it("warns when the endpoint reports a different chain id", async () => {
    const report = await health({ "/status": json(status({}, "fluentum-local-1")) });
    assert.equal(check(report, "chain_id").status, "WARN");
    assert.match(check(report, "chain_id").summary, /mismatch/);
    assert.equal(report.exitCode, 1);
  });

  it("blocks HTTP redirects to other servers and to forbidden paths", async () => {
    let destinationHits = 0;
    let sourceHits = 0;
    const destination = createServer((_req, res) => {
      destinationHits++;
      res.end(JSON.stringify(status()));
    });
    const destUrl = await listen(destination);
    let location = destUrl + "/status";
    const source = createServer((req, res) => {
      if (req.url === "/status") {
        sourceHits++;
        res.writeHead(302, { Location: location });
        res.end();
      } else {
        destinationHits++;
        res.end(JSON.stringify(status()));
      }
    });
    const url = await listen(source);
    try {
      const client = new FluentumClient({ rpcUrl: url, restUrl: url });
      await assert.rejects(client.getChainStatus());
      location = "/broadcast_tx_sync";
      await assert.rejects(client.getChainStatus());
      assert.equal(sourceHits, 2);
      assert.equal(destinationHits, 0);
    } finally {
      await close(source);
      await close(destination);
    }

    let calls = 0;
    const mock = new FluentumClient({
      fetchImpl: async (_input, init) => {
        calls++;
        assert.equal(init?.redirect, "error");
        return new Response(JSON.stringify(status()), { status: 302, headers: { Location: "https://example.com/" } });
      },
    });
    await assert.rejects(mock.getChainStatus(), /redirects are forbidden/);
    assert.equal(calls, 1);
  });

  it("rejects missing, empty, duplicate, and unknown CLI flags", async () => {
    const cases = [
      ["health", "--validator"],
      ["health", "--endpoint"],
      ["health", "--validator", "--json"],
      ["health", "--validator", ""],
      ["health", "--validator="],
      ["health", "--validator", "a", "--validator", "b"],
      ["health", "--unknown"],
      ["health", "extra"],
      ["checklist", "--validator", "val-1"],
      ["alerts", "--json"],
    ];
    for (const args of cases) {
      const result = await runCli(args, { FLUENTUM_ENDPOINT: "http://127.0.0.1:1" });
      assert.equal(result.code, 2, JSON.stringify(args) + result.stderr);
      assert.match(result.stderr, /requires a non-empty value|Duplicate option|Unknown or unsupported/, JSON.stringify(args));
      assert.equal(result.stdout, "");
    }
  });

  it("treats empty RPC and REST environment overrides as unset", () => {
    const keys = ["FLUENTUM_ENDPOINT", "FLUENTUM_RPC_URL", "FLUENTUM_REST_URL"];
    const saved = new Map(keys.map((k) => [k, process.env[k]]));
    try {
      process.env.FLUENTUM_ENDPOINT = "https://example.com";
      process.env.FLUENTUM_RPC_URL = "";
      process.env.FLUENTUM_REST_URL = "  ";
      const client = createClientFromEnv();
      assert.equal(client.rpcUrl, "https://example.com");
      assert.equal(client.restUrl, "https://example.com");
    } finally {
      for (const k of keys) {
        const value = saved.get(k);
        if (value === undefined) delete process.env[k];
        else process.env[k] = value;
      }
    }
  });

  it("monitoring examples report failed checks instead of keeping stale metrics", async (t) => {
    if (process.platform === "win32") {
      t.skip("requires bash");
      return;
    }
    try {
      await exec("jq", ["--version"]);
    } catch {
      t.skip("requires jq");
      return;
    }
    const dir = await mkdtemp(join(tmpdir(), "fluentum-monitor-"));
    try {
      const bin = join(dir, "bin");
      await mkdir(bin);
      const kit = join(bin, "fluentum-validator-kit");
      await writeFile(kit, ['#!/usr/bin/env bash', 'printf "%s" "$MOCK_OUTPUT"', 'exit "$MOCK_CODE"', ""].join("\n"));
      await chmod(kit, 0o755);
      const curl = join(bin, "curl");
      await writeFile(curl, [
        "#!/usr/bin/env bash",
        'for arg in "$@"; do',
        '  if [[ "$arg" == @* ]]; then cp "DOLLAR{arg#@}" "$CURL_CAPTURE"; fi',
        "done",
        "",
      ].join("\n").replace("DOLLAR", String.fromCharCode(36)));
      await chmod(curl, 0o755);

      const fence = String.fromCharCode(96).repeat(3);
      const blocks = getAlertHintsMarkdown()
        .split(fence + "bash\n")
        .slice(1)
        .map((part) => part.split(fence)[0]);
      assert.equal(blocks.length, 2);
      const out = join(dir, "fluentum.prom");
      const capture = join(dir, "webhook.json");
      const cronPath = join(dir, "cron.sh");
      const promPath = join(dir, "prom.sh");
      await writeFile(cronPath, blocks[0].replace("/usr/local/bin/fluentum-validator-kit", kit));
      await writeFile(promPath, blocks[1].replace("/var/lib/node_exporter/textfile_collector/fluentum.prom", out));

      const cases = [
        { code: 0, output: JSON.stringify({ exitCode: 0, latestBlockHeight: 100, checks: [{ name: "missed_blocks", details: { missedBlocksCounter: 0 } }] }), expected: 0, success: 1 },
        { code: 1, output: JSON.stringify({ exitCode: 1, latestBlockHeight: 101, checks: [{ name: "missed_blocks", details: { missedBlocksCounter: 8 } }] }), expected: 1, success: 1 },
        { code: 2, output: "", expected: 2, success: 0 },
        { code: 2, output: '{"exitCode":', expected: 2, success: 0 },
        { code: 0, output: "", expected: 2, success: 0 },
      ];
      for (const c of cases) {
        await rm(capture, { force: true });
        await writeFile(out, "stale metric\n");
        const env = {
          ...process.env,
          PATH: bin + ":" + (process.env.PATH ?? ""),
          TMPDIR: dir,
          FLUENTUM_VALIDATOR: "val-1",
          ALERT_WEBHOOK_URL: "https://example.invalid/alert",
          CURL_CAPTURE: capture,
          MOCK_OUTPUT: c.output,
          MOCK_CODE: String(c.code),
        };
        await exec("bash", [promPath], { env });
        const metrics = await readFile(out, "utf8");
        assert.doesNotMatch(metrics, /stale metric/);
        assert.match(metrics, new RegExp("^fluentum_validator_health_exit_code " + c.expected + "$", "m"));
        assert.match(metrics, new RegExp("^fluentum_validator_health_collection_success " + c.success + "$", "m"));

        let cronCode = 0;
        try {
          await exec("bash", [cronPath], { env });
        } catch (err: any) {
          cronCode = err.code;
        }
        assert.equal(cronCode, c.expected);
        if (c.expected === 0) {
          await assert.rejects(readFile(capture, "utf8"));
        } else {
          assert.equal(JSON.parse(await readFile(capture, "utf8")).exitCode, c.expected);
        }
      }
    } finally {
      await rm(dir, { recursive: true, force: true });
    }
  });
});
