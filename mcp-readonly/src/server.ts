import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { z } from "zod";
import { FluentumClient } from "./client.js";
import { READ_ONLY_TOOL_ANNOTATIONS } from "./readonly-guard.js";
import { runValidatorHealthCheck } from "./validator-kit/health.js";

export const SERVER_NAME = "fluentum-mcp-readonly";
export const SERVER_VERSION = "0.1.0";

export interface RegisteredToolInfo {
  name: string;
  description: string;
  annotations: typeof READ_ONLY_TOOL_ANNOTATIONS;
}

export const REGISTERED_TOOLS: readonly RegisteredToolInfo[] = [
  {
    name: "get_chain_status",
    description: "Read-only: get Fluentum chain status (chain id, latest block height/time, catching_up, node moniker).",
    annotations: READ_ONLY_TOOL_ANNOTATIONS,
  },
  {
    name: "get_block",
    description: "Read-only: fetch the latest block or a specific block by height.",
    annotations: READ_ONLY_TOOL_ANNOTATIONS,
  },
  {
    name: "get_latest_blocks",
    description: "Read-only: fetch the latest N block headers (1..20) and average block time.",
    annotations: READ_ONLY_TOOL_ANNOTATIONS,
  },
  {
    name: "get_tx",
    description: "Read-only: fetch a transaction by its 64-character hex hash.",
    annotations: READ_ONLY_TOOL_ANNOTATIONS,
  },
  {
    name: "search_txs",
    description: "Read-only: search indexed transactions using a Cosmos event query (e.g. tx.height>0).",
    annotations: READ_ONLY_TOOL_ANNOTATIONS,
  },
  {
    name: "get_account",
    description: "Read-only: inspect a Fluentum account (flu1...) metadata, pubkey type, and bank balances.",
    annotations: READ_ONLY_TOOL_ANNOTATIONS,
  },
  {
    name: "get_validators",
    description: "Read-only: list validators with bonded status, jailed flag, voting power, slashing params, and missed-block signing info.",
    annotations: READ_ONLY_TOOL_ANNOTATIONS,
  },
  {
    name: "get_proposals",
    description: "Read-only: list Cosmos gov v1 governance proposals with status and tallies.",
    annotations: READ_ONLY_TOOL_ANNOTATIONS,
  },
  {
    name: "get_proposal",
    description: "Read-only: fetch full details and live tally for a single governance proposal by id.",
    annotations: READ_ONLY_TOOL_ANNOTATIONS,
  },
  {
    name: "get_upgrade_schedule",
    description: "Read-only: inspect active or pending software upgrade plans and estimate upgrade time from live average block time.",
    annotations: READ_ONLY_TOOL_ANNOTATIONS,
  },
  {
    name: "get_validator_health",
    description: "Read-only: run validator and node health checks (sync, jailed/tombstoned, missed blocks, upgrade readiness). Never handles keys.",
    annotations: READ_ONLY_TOOL_ANNOTATIONS,
  },
] as const;

function jsonResult(payload: unknown) {
  return {
    content: [{ type: "text" as const, text: JSON.stringify(payload, null, 2) }],
  };
}

export function createFluentumMcpServer(client: FluentumClient): McpServer {
  const server = new McpServer({
    name: SERVER_NAME,
    version: SERVER_VERSION,
  });

  server.registerTool(
    "get_chain_status",
    {
      description: REGISTERED_TOOLS[0].description,
      inputSchema: {},
      annotations: READ_ONLY_TOOL_ANNOTATIONS,
    },
    async () => jsonResult(await client.getChainStatus()),
  );

  server.registerTool(
    "get_block",
    {
      description: REGISTERED_TOOLS[1].description,
      inputSchema: {
        height: z.number().int().positive().optional().describe("Block height (omit for latest block)."),
      },
      annotations: READ_ONLY_TOOL_ANNOTATIONS,
    },
    async ({ height }) => jsonResult(await client.getBlock(height)),
  );

  server.registerTool(
    "get_latest_blocks",
    {
      description: REGISTERED_TOOLS[2].description,
      inputSchema: {
        count: z.number().int().min(1).max(20).optional().describe("Number of recent blocks to return (1..20, default 10)."),
      },
      annotations: READ_ONLY_TOOL_ANNOTATIONS,
    },
    async ({ count }) => jsonResult(await client.getLatestBlocks(count ?? 10)),
  );

  server.registerTool(
    "get_tx",
    {
      description: REGISTERED_TOOLS[3].description,
      inputSchema: {
        hash: z.string().min(64).max(66).describe("64-character hex transaction hash (optional 0x prefix)."),
      },
      annotations: READ_ONLY_TOOL_ANNOTATIONS,
    },
    async ({ hash }) => jsonResult(await client.getTx(hash)),
  );

  server.registerTool(
    "search_txs",
    {
      description: REGISTERED_TOOLS[4].description,
      inputSchema: {
        query: z.string().min(1).describe("Cosmos event query string, e.g. 'tx.height>0' or \"message.action='/cosmos.gov.v1.MsgVote'\"."),
        limit: z.number().int().min(1).max(50).optional().describe("Max results to return (1..50, default 10)."),
        page: z.number().int().min(1).optional().describe("1-based page number (default 1)."),
        orderBy: z.enum(["ORDER_BY_ASC", "ORDER_BY_DESC"]).optional().describe("Sort order (default ORDER_BY_DESC)."),
      },
      annotations: READ_ONLY_TOOL_ANNOTATIONS,
    },
    async ({ query, limit, page, orderBy }) =>
      jsonResult(await client.searchTxs({ query, limit, page, orderBy })),
  );

  server.registerTool(
    "get_account",
    {
      description: REGISTERED_TOOLS[5].description,
      inputSchema: {
        address: z.string().min(10).describe("Fluentum bech32 account address (flu1...)."),
      },
      annotations: READ_ONLY_TOOL_ANNOTATIONS,
    },
    async ({ address }) => jsonResult(await client.getAccount(address)),
  );

  server.registerTool(
    "get_validators",
    {
      description: REGISTERED_TOOLS[6].description,
      inputSchema: {
        status: z
          .enum(["BOND_STATUS_BONDED", "BOND_STATUS_UNBONDING", "BOND_STATUS_UNBONDED"])
          .optional()
          .describe("Optional staking status filter."),
        limit: z.number().int().min(1).max(200).optional().describe("Max validators to return (default 100)."),
      },
      annotations: READ_ONLY_TOOL_ANNOTATIONS,
    },
    async ({ status, limit }) => jsonResult(await client.getValidators({ status, limit })),
  );

  server.registerTool(
    "get_proposals",
    {
      description: REGISTERED_TOOLS[7].description,
      inputSchema: {
        status: z
          .enum([
            "PROPOSAL_STATUS_DEPOSIT_PERIOD",
            "PROPOSAL_STATUS_VOTING_PERIOD",
            "PROPOSAL_STATUS_PASSED",
            "PROPOSAL_STATUS_REJECTED",
            "PROPOSAL_STATUS_FAILED",
          ])
          .optional()
          .describe("Optional proposal status filter."),
        limit: z.number().int().min(1).max(100).optional().describe("Max proposals to return (default 20)."),
      },
      annotations: READ_ONLY_TOOL_ANNOTATIONS,
    },
    async ({ status, limit }) => jsonResult(await client.getProposals({ status, limit })),
  );

  server.registerTool(
    "get_proposal",
    {
      description: REGISTERED_TOOLS[8].description,
      inputSchema: {
        id: z.string().regex(/^\d+$/).describe("Numeric governance proposal id."),
      },
      annotations: READ_ONLY_TOOL_ANNOTATIONS,
    },
    async ({ id }) => jsonResult(await client.getProposal(id)),
  );

  server.registerTool(
    "get_upgrade_schedule",
    {
      description: REGISTERED_TOOLS[9].description,
      inputSchema: {
        sampleWindow: z
          .number()
          .int()
          .min(1)
          .max(1000)
          .optional()
          .describe("Number of recent blocks to average for block-time estimation (default 100)."),
      },
      annotations: READ_ONLY_TOOL_ANNOTATIONS,
    },
    async ({ sampleWindow }) => jsonResult(await client.getUpgradeSchedule(sampleWindow ?? 100)),
  );

  server.registerTool(
    "get_validator_health",
    {
      description: REGISTERED_TOOLS[10].description,
      inputSchema: {
        validator: z
          .string()
          .optional()
          .describe("Optional validator operator address (fluvaloper1...), consensus address (fluvalcons1...), or moniker. Omit for fleet-wide check."),
      },
      annotations: READ_ONLY_TOOL_ANNOTATIONS,
    },
    async ({ validator }) => jsonResult(await runValidatorHealthCheck(client, { validator })),
  );

  return server;
}
