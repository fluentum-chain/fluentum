# Fluentum Read-Only MCP Server & Validator Kit

Strictly read-only [Model Context Protocol (MCP)](https://modelcontextprotocol.io) stdio server and validator setup/monitoring kit for the Fluentum testnet (`fluentum-testnet-1`).

> **Status:** Not yet published to npm or any public MCP registry. Build and run from source.
> **Strictly Read-Only:** No signing, no key handling, no mnemonic input, no transaction broadcast, and no faucet calls. All outbound HTTP requests are enforced to `GET`/`HEAD` only, and broadcast/signing/faucet/key paths are unconditionally rejected by `src/readonly-guard.ts`.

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

Run the stdio server directly:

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
