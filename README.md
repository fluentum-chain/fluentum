# Fluentum

Status: hybrid signing on `stage2/hybrid-signing`. This is not a public
testnet, it is not mainnet, and it has not been audited.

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
- `fluentumd version` prints `stage2` and the Cosmos SDK version baked
  into the binary.
- `fluentumd init` writes a node home and a hybrid consensus key.
  Account keys from `keys add` use the same scheme. A transaction
  public key of another type is rejected.
- `make localnet` starts four local validators. One run reached height 3
  with four 3377-byte commit signatures. See `stage2-report.md`.

Continuous integration on this branch runs on a push here and on a pull
request into `main`. See `docs/ci.md` and `docs/CHECKS.md`.

## What does not work

- The P2P handshake is still CometBFT's X25519 and Ed25519 connection.
  The node key is still Ed25519. Neither is a vote or a transaction.
- Staking parameters, inflation, fees, and governance periods are SDK
  defaults where those modules are wired. They are not product decisions.
- Cosmos EVM, IBC, and a public testnet are not in this branch.
- Signature sizes and one timing run are in `stage2-report.md`. That
  file does not state a throughput or a security level beyond the
  parameter set.

## Names

| Item | Value |
| --- | --- |
| Account prefix | `flu` (`fluvaloper`, `fluvalcons`, and the `pub` forms) |
| Base denomination | `uflumx` (6 decimals, display denomination `flumx`) |
| Local chain id | `fluentum-local-1` |
| Testnet chain id | `fluentum-testnet-1` |

The chain is not running. See `docs/adr/0002-naming.md`.

## Build

Go 1.26.11 is required. The Makefile sets `GOTOOLCHAIN=go1.26.11`, so a
recent Go downloads that patch on the first build.

```bash
make build
./build/fluentumd version
```

That is the build. It does not start a node.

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
- `docs/adr/` — stack, naming, no plugins, and hybrid signing
- `docs/fluentum-testnet-1-genesis.md` — restart plan, keys stay on each VM
- `docs/threat-model.md` — draft threat model
- `docs/secrets-policy.md` — secrets policy
- `docs/owner-steps.md` — repository settings this branch does not change

## Licence

Apache-2.0. See `LICENSE`.
