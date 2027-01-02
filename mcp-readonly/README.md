# Fluentum Read-Only MCP Server & Validator Kit

[![Fluentum Read-Only MCP server](https://mcprush.com/badge/fluentum-read-only-mcp/card.svg)](https://mcprush.com/to/fluentum-read-only-mcp?ref=badge)

Strictly read-only [Model Context Protocol (MCP)](https://modelcontextprotocol.io) stdio server and validator setup/monitoring kit for the Fluentum testnet (`fluentum-testnet-1`).

> **Status:** Version 0.1.0 is published on npm as [`@fluentum/mcp-readonly`](https://www.npmjs.com/package/@fluentum/mcp-readonly) and listed in the official MCP Registry as `io.github.fluentum-chain/mcp-readonly`.
> **Strictly Read-Only:** No signing, no key handling, no mnemonic input, no transaction broadcast, and no faucet calls. All runtime outbound HTTP requests are enforced to `GET`, HTTP redirects are rejected, and broadcast/signing/faucet/key paths are rejected by `src/readonly-guard.ts`.

## Install and Use

Requires Node.js 20 or newer. Run the stdio MCP server from npm:

```bash
npx -y @fluentum/mcp-readonly
```

The command waits for an MCP client on standard input. No account, API key, or wallet key is needed. You can also install it globally:

```bash
npm install -g @fluentum/mcp-readonly
fluentum-mcp-readonly
```

### Claude Desktop

Open Settings → Developer → Edit Config to edit `claude_desktop_config.json`, add the following, and restart Claude Desktop:

```json
{
  "mcpServers": {
    "fluentum-readonly": {
      "command": "npx",
      "args": [
        "-y",
        "@fluentum/mcp-readonly"
      ],
      "env": {
        "FLUENTUM_ENDPOINT": "https://seed.fluentum.tech"
      }
    }
  }
}
```

On Windows, if `npx` is not found, use:

```json
{
  "mcpServers": {
    "fluentum-readonly": {
      "command": "cmd",
      "args": [
        "/c",
        "npx",
        "-y",
        "@fluentum/mcp-readonly"
      ]
    }
  }
}
```

### Cursor

Add the same configuration to `~/.cursor/mcp.json` (all projects) or `.cursor/mcp.json` (one project), then enable `fluentum-readonly` in Cursor's MCP settings:

```json
{
  "mcpServers": {
    "fluentum-readonly": {
      "command": "npx",
      "args": [
        "-y",
        "@fluentum/mcp-readonly"
      ],
      "env": {
        "FLUENTUM_ENDPOINT": "https://seed.fluentum.tech"
      }
    }
  }
}
```

The `env` section is optional. Omit it to use the public Fluentum testnet endpoint.

## Configuration

| Environment Variable | Default | Description |
| --- | --- | --- |
| `FLUENTUM_ENDPOINT` | `https://seed.fluentum.tech` | Base URL for both CometBFT RPC and Cosmos REST |
| `FLUENTUM_RPC_URL` | `FLUENTUM_ENDPOINT` | Optional CometBFT RPC URL override |
| `FLUENTUM_REST_URL` | `FLUENTUM_ENDPOINT` | Optional Cosmos REST URL override |
| `FLUENTUM_TIMEOUT_MS` | `15000` | Per-request HTTP timeout in milliseconds |

## Build & Test

```bash
cd mcp-readonly
npm install
npm run build
npm test
```

Optional live smoke test against `https://seed.fluentum.tech`:

```bash
npm run test:live
```

## MCP Server (stdio)

Run the stdio server directly from a source build:

```bash
node dist/cli-mcp.js
```

Example MCP client configuration (Claude Desktop / Cursor):

```json
{
  "mcpServers": {
    "fluentum-readonly": {
      "command": "node",
      "args": ["/path/to/fluentum/mcp-readonly/dist/cli-mcp.js"],
      "env": {
        "FLUENTUM_ENDPOINT": "https://seed.fluentum.tech"
      }
    }
  }
}
```

### Registered Tools (11, all read-only)

1. `get_chain_status` — Chain ID, latest block height/time/hash, `catching_up`, node moniker.
2. `get_block` — Latest block or specific block by height.
3. `get_latest_blocks` — Latest N block headers (1..20) and live average block time.
4. `get_tx` — Transaction detail by 64-character hex hash.
5. `search_txs` — Search transactions via Cosmos event query (e.g. `tx.height>0`).
6. `get_account` — Account metadata, pubkey type, and bank balances (`uflumx` + formatted `FLUM`).
7. `get_validators` — Validator set, bonded status, jailed flag, voting power %, slashing params, and matched signing info / missed blocks.
8. `get_proposals` — Cosmos `gov/v1` governance proposals list.
9. `get_proposal` — Single governance proposal detail and live tally.
10. `get_upgrade_schedule` — Active `current_plan` (when REST is open) or ABCI + pending `MsgSoftwareUpgrade` governance proposals, with estimated upgrade time from live average block time.
11. `get_validator_health` — Read-only node & validator health check (sync, jailed/tombstoned, missed blocks, upgrade readiness).

## Validator Setup & Monitoring Kit

Uses the same read-only client. Never touches validator keys (`priv_validator_key.json`, `node_key.json`, `keyring-test/`).

Run the validator kit without a global install:

```bash
npx -y --package=@fluentum/mcp-readonly fluentum-validator-kit checklist
npx -y --package=@fluentum/mcp-readonly fluentum-validator-kit health
npx -y --package=@fluentum/mcp-readonly fluentum-validator-kit alerts
```

Or, after building from source:

```bash
# Print the fluentum-testnet-1 validator join checklist
node dist/cli-validator-kit.js checklist

# Run fleet-wide or single-validator health checks (exit code 0=OK, 1=WARN, 2=CRITICAL)
node dist/cli-validator-kit.js health
node dist/cli-validator-kit.js health --validator fluvaloper1... --json

# Print alerting thresholds and cron / Prometheus wiring examples
node dist/cli-validator-kit.js alerts
```

## License

Apache-2.0 — see [`LICENSE`](./LICENSE).

## Monitoring notes

Health checks warn when the endpoint reports a chain id other than `fluentum-testnet-1`, or when signing or upgrade data is unavailable. An invalid or missing CLI flag value exits with code 2. Malformed `/status` data also exits with code 2.

The public seed blocks the REST upgrade endpoint. The client then decodes the read-only ABCI `CurrentPlan` response and also lists pending governance proposals.

PQ Step 2a (`pq-step2-enable-pure`) at height 616000 is estimated for Thu Jan 7, 2027 around 14:07 WIB (07:07 UTC). It is conditional on the PQ Step 1 `pq_shadow_verify` window passing on Jan 6, 2027 at 17:58 WIB with zero mismatches. See https://fluentum.tech/join.html for the current build and upgrade notices.
