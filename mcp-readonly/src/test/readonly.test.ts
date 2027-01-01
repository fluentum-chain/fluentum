import { describe, it } from "node:test";
import assert from "node:assert/strict";
import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { InMemoryTransport } from "@modelcontextprotocol/sdk/inMemory.js";
import {
  assertReadOnlyRequest,
  FORBIDDEN_TOOL_PATTERNS,
  ReadOnlyViolationError,
} from "../readonly-guard.js";
import { FluentumClient } from "../client.js";
import { createFluentumMcpServer, REGISTERED_TOOLS } from "../server.js";

describe("Strict read-only guarantees", () => {
  it("blocks every non-GET/HEAD HTTP method", () => {
    for (const method of ["POST", "PUT", "PATCH", "DELETE", "post", "delete"]) {
      assert.throws(
        () => assertReadOnlyRequest("https://seed.fluentum.tech/status", method),
        ReadOnlyViolationError,
        `Expected ${method} to be blocked`,
      );
    }
  });

  it("blocks broadcast, tx-submit, simulate, faucet, signing, and key endpoints even on GET", () => {
    const forbiddenUrls = [
      "https://seed.fluentum.tech/broadcast_tx_sync?tx=0x00",
      "https://seed.fluentum.tech/broadcast_tx_async?tx=0x00",
      "https://seed.fluentum.tech/broadcast_tx_commit?tx=0x00",
      "https://seed.fluentum.tech/check_tx?tx=0x00",
      "https://seed.fluentum.tech/cosmos/tx/v1beta1/simulate",
      "https://fluentum.tech/faucet",
      "https://fluentum.tech/api/faucet",
      "https://seed.fluentum.tech/sign",
      "https://seed.fluentum.tech/keys/list",
      "https://seed.fluentum.tech/wallet/export",
      "https://seed.fluentum.tech/unsafe_flush_mempool",
      "file:///etc/passwd",
    ];
    for (const url of forbiddenUrls) {
      assert.throws(
        () => assertReadOnlyRequest(url, "GET"),
        ReadOnlyViolationError,
        `Expected ${url} to be blocked`,
      );
    }
  });

  it("allows legitimate read-only GET endpoints", () => {
    const allowedUrls = [
      "https://seed.fluentum.tech/status",
      "https://seed.fluentum.tech/cosmos/base/tendermint/v1beta1/blocks/latest",
      "https://seed.fluentum.tech/cosmos/staking/v1beta1/validators",
      "https://seed.fluentum.tech/cosmos/slashing/v1beta1/signing_infos",
      "https://seed.fluentum.tech/cosmos/gov/v1/proposals",
      "https://seed.fluentum.tech/cosmos/upgrade/v1beta1/current_plan",
    ];
    for (const url of allowedUrls) {
      const parsed = assertReadOnlyRequest(url, "GET");
      assert.equal(parsed.protocol, "https:");
    }
  });

  it("registers only read-only MCP tools with zero write/broadcast/signing/faucet surfaces", async () => {
    const seenMethods: string[] = [];
    const mockFetch = async (input: string | URL, init?: RequestInit) => {
      seenMethods.push((init?.method ?? "GET").toUpperCase());
      const url = String(input);
      if (url.endsWith("/status")) {
        return new Response(
          JSON.stringify({
            result: {
              node_info: { network: "fluentum-testnet-1", moniker: "mock-seed", id: "abc", version: "0.39.0" },
              sync_info: {
                latest_block_height: "412000",
                latest_block_time: "2027-01-01T02:00:00Z",
                latest_block_hash: "AABB",
                earliest_block_height: "1",
                catching_up: false,
              },
            },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      return new Response("{}", { status: 404 });
    };

    const client = new FluentumClient({
      rpcUrl: "https://seed.fluentum.tech",
      restUrl: "https://seed.fluentum.tech",
      fetchImpl: mockFetch,
    });
    const server = createFluentumMcpServer(client);
    const [clientTransport, serverTransport] = InMemoryTransport.createLinkedPair();
    const mcpClient = new Client({ name: "readonly-audit-client", version: "1.0.0" });

    await Promise.all([server.connect(serverTransport), mcpClient.connect(clientTransport)]);
    try {
      const { tools } = await mcpClient.listTools();
      assert.equal(tools.length, REGISTERED_TOOLS.length);

      for (const tool of tools) {
        assert.equal(tool.annotations?.readOnlyHint, true, `Tool ${tool.name} must set readOnlyHint=true`);
        assert.equal(tool.annotations?.destructiveHint, false, `Tool ${tool.name} must set destructiveHint=false`);
        for (const pat of FORBIDDEN_TOOL_PATTERNS) {
          assert.equal(pat.test(tool.name), false, `Tool name "${tool.name}" matched forbidden pattern ${pat}`);
          assert.equal(
            pat.test(tool.description ?? ""),
            false,
            `Tool description for "${tool.name}" matched forbidden pattern ${pat}`,
          );
        }
        // Assert no schema property asks for keys, mnemonics, seeds, or raw signed tx bytes
        const propNames = Object.keys((tool.inputSchema as { properties?: Record<string, unknown> })?.properties ?? {});
        for (const prop of propNames) {
          assert.equal(
            /key|mnemonic|seed|priv|secret|signed|tx_bytes|password/i.test(prop),
            false,
            `Tool ${tool.name} must not accept sensitive/write parameter "${prop}"`,
          );
        }
      }

      // Exercise an actual MCP tool call through the SDK transport
      const res = await mcpClient.callTool({ name: "get_chain_status", arguments: {} });
      assert.ok(Array.isArray(res.content) && res.content.length === 1);
      const parsed = JSON.parse((res.content[0] as { text: string }).text);
      assert.equal(parsed.chainId, "fluentum-testnet-1");
      assert.equal(parsed.latestBlockHeight, 412000);
      assert.deepEqual(seenMethods, ["GET"]);
    } finally {
      await Promise.all([mcpClient.close(), server.close()]);
    }
  });
});
