#!/usr/bin/env node
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { createClientFromEnv } from "./client.js";
import { createFluentumMcpServer } from "./server.js";

async function main() {
  const client = createClientFromEnv();
  const server = createFluentumMcpServer(client);
  const transport = new StdioServerTransport();
  await server.connect(transport);
}

main().catch((err) => {
  process.stderr.write(`fluentum-mcp-readonly fatal error: ${err instanceof Error ? err.message : String(err)}\n`);
  process.exit(1);
});
