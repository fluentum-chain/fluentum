# Fluentum

Status: restart in progress (Phase 1). A local single node and a local
four-validator testnet produce blocks. This is not a public testnet, it is
not mainnet, and it has not been audited.

The previous tree was an experimental prototype. That code is not in this
branch. Git history before the restart is still in the repository.

`flumx-logo.png` is kept from the previous tree. It is a one-byte file, not
a PNG, so it is not used as a logo here.

## What works

- `make build` compiles `fluentumd`. Go downloads modules. There is no
  `vendor/` directory.
- `make test` runs `go test -race ./...`.
- `make lint` runs golangci-lint with gosec.
- `make vuln` runs govulncheck in source mode. One reachable finding,
  `GO-2026-5932`, comes from the SDK's dependency on
  `golang.org/x/crypto/openpgp`, which has no fixed release. It is recorded
  in `docs/vuln-exceptions.md`. The scan reports no other reachable finding.
- `make proto` runs `buf lint`.
- `make secrets` scans the working tree and checks that a temporary fixture
  outside the tree is detected.
- `make licence` checks the Apache-2.0 `LICENSE` file and dependency licences.
- `make release` builds a linux/amd64 binary twice, checks that the two
  builds match, and writes SHA-256 checksums.
- `fluentumd version` prints `phase1` and the Cosmos SDK version baked
  into the binary.
- `make localnet` runs `scripts/devnet.sh prove`. That starts a single
  validator on `fluentum-local-1`, waits for a block, submits one bank
  send, stops that node, then does the same for four validators on
  `fluentum-local-4`. Homes stay under `build/devnet/` and are not
  committed. See `docs/devnet.md`.
- `fluentumd init` writes a node home. Listeners stay on `127.0.0.1`
  (RPC `26657`, P2P `26656`, pprof `6060`, gRPC `9090`). REST is disabled.
  The base denomination is `uflumx`.

Continuous integration on `restart/phase0` runs the checks above. See
`docs/ci.md`.

## What does not work

- Google Cloud validators are not in this branch. A public testnet is not
  either. `fluentum-testnet-1` is reserved and unused.
- ML-DSA-65 is registered by the SDK and is not enabled in genesis. See
  `docs/ml-dsa.md`.
- Staking parameters, inflation, fees, and governance periods are SDK
  defaults where those modules are wired. They are not product decisions.
- Cosmos EVM and IBC are not in this branch.
- No throughput or latency number is stated. None has been measured.

## Names

| Item | Value |
| --- | --- |
| Account prefix | `flu` (`fluvaloper`, `fluvalcons`, and the `pub` forms) |
| Base denomination | `uflumx` (6 decimals, display denomination `flumx`) |
| Local chain id | `fluentum-local-1` |
| Testnet chain id | `fluentum-testnet-1` |

The four-validator local network uses `fluentum-local-4` so it does not
take the reserved public testnet id. See `docs/adr/0002-naming.md` and
`docs/devnet.md`.

## Build

Go 1.26.11 is required. The Makefile sets `GOTOOLCHAIN=go1.26.11`, so a
recent Go downloads that patch on the first build.

```bash
make build
./build/fluentumd version
```

That compiles the binary. `make localnet` is what starts nodes.

## Versions on this branch

| Component | Version |
| --- | --- |
| Cosmos SDK | v0.55.1 |
| CometBFT | v0.40.0 |
| Go | 1.26.11 |

How those versions were chosen is in `docs/adr/0001-stack-family.md`.
Cosmos EVM is not a dependency.

## Documentation

- `SECURITY.md` — how to report a vulnerability
- `CONTRIBUTING.md` — build, test, and review
- `docs/adr/` — stack, naming, and the no-plugin rule
- `docs/devnet.md` — local single node and four-validator testnet
- `docs/gcp-validators.md` — four Debian 12 validators in one VPC
- `docs/ml-dsa.md` — how to enable ML-DSA-65 later (not enabled now)
- `docs/threat-model.md` — draft threat model
- `docs/secrets-policy.md` — secrets policy
- `docs/owner-steps.md` — repository settings this branch does not change

## Licence

Apache-2.0. See `LICENSE`.
