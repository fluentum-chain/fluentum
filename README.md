# Fluentum

Status: test network `fluentum-testnet-1` is live on the `phase1` binary.
It runs four validators on Google Cloud (three in Jakarta, one in
Singapore). P2P is private between those validators. RPC, REST, and gRPC
are not public. The public way to watch the chain and request test tokens
is the website full node and API at https://fluentum.tech
(`network.html` for the block counter, `faucet.html` for the faucet).

This branch, `stage2/hybrid-signing`, adds hybrid ML-DSA-65 and Ed25519
account and consensus keys. It is not the live binary, it is not mainnet,
and it has not been audited.

There is no mainnet. FLUMX has never been deployed as a real token.
Testnet tokens have no value. The tokenomics figures below are a draft
used by the live testnet, not a listing or a circulating supply claim.

A local single node (`fluentum-local-1`) and a local four-validator
network also produce blocks. See `docs/devnet.md` and `stage2-report.md`.

The previous tree was an experimental prototype. That code is not in this
branch. Git history before the restart is still in the repository. Any
whitepaper, roadmap, or network-metrics text from that tree is an
outdated draft and is not a description of the chain that runs now.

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
  builds match, and writes SHA-256 checksums. The live testnet binary is
  version `phase1`, linux/amd64 SHA-256
  `982ce2ed40d2d4f34d7db3f0980b66736d3ddac50e1dfa8ba62c9cd81b83735f`.
- `fluentumd version` on this branch prints `stage2` and the Cosmos SDK
  version baked into the binary.
- `fluentumd init` writes a node home and a hybrid consensus key.
  Account keys from `keys add` use the same scheme. A transaction
  public key of another type is rejected. Listeners stay on `127.0.0.1`
  (RPC `26657`, P2P `26656`, pprof `6060`, gRPC `9090`). REST is disabled.
  The base denomination is `uflumx`.
- `make localnet` starts four local validators, checks hybrid commit
  signatures, stops one node, starts it again, and checks a balance
  query. Homes stay under `build/localnet/` and are not committed.
- `scripts/devnet.sh prove` can also start a single local validator and
  a four-validator local network. See `docs/devnet.md`.
- Four Google Cloud validators on `fluentum-testnet-1` produce blocks.
  How they were built and started is in `docs/gcp-validators.md`.

Continuous integration runs on a push to this branch and to `main`, and on
a pull request into `main`. See `docs/ci.md` and `docs/CHECKS.md`.

## What does not work

- There is no mainnet, and validator RPC, REST, and gRPC are not public.
- The P2P handshake is still CometBFT's X25519 and Ed25519 connection.
  The node key is still Ed25519. Neither is a vote or a transaction.
  A later pure post-quantum signature and a later post-quantum handshake
  are noted in `docs/roadmap.md`.
- Pure ML-DSA-65 remains available in the SDK. See `docs/ml-dsa.md`.
  This branch's account and consensus keys are the hybrid scheme.
- Cosmos EVM and IBC are not in this branch.
- Signature sizes are in `stage2-report.md`. No throughput number is stated.

## Names

| Item | Value |
| --- | --- |
| Account prefix | `flu` (`fluvaloper`, `fluvalcons`, and the `pub` forms) |
| Base denomination | `uflumx` (6 decimals, display denomination `flumx`) |
| Local chain ids | `fluentum-local-1`, `fluentum-local-4` |
| Testnet chain id | `fluentum-testnet-1` |

The four-validator local network uses `fluentum-local-4` so it does not
share the live testnet id. See `docs/adr/0002-naming.md` and
`docs/devnet.md`.

## Live testnet

| Item | Value |
| --- | --- |
| Chain id | `fluentum-testnet-1` |
| Validators | 4 (three in Jakarta, one in Singapore) |
| Binary | `phase1`, CometBFT v0.40.0, Cosmos SDK v0.55.1 |
| linux/amd64 SHA-256 | `982ce2ed40d2d4f34d7db3f0980b66736d3ddac50e1dfa8ba62c9cd81b83735f` |
| Total supply | 1,000,000,000 FLUMX (`1000000000000000uflumx`) |
| Inflation | 0 |
| Mint `max_supply` | equal to total supply |
| Each validator | 10,000,000 FLUMX |
| Testnet reserve | 960,000,000 FLUMX |
| Faucet | 100,000,000 FLUMX, sent from the reserve after launch |
| Faucet amount | 10 FLUMX per request, 1 per address and 3 per IP per 24 h |
| Genesis SHA-256 | `1350f8dcfa65a293a1c4d4e0b46900f110d55b78f19a6a1f0e6104ae7292f71d` |
| Public site | https://fluentum.tech |

The faucet is not in genesis. It is funded with a bank send from the
reserve once the chain is producing blocks. Testnet tokens have no value.
Do not commit genesis files, keys, or peer lists.

## Build

Go 1.26.11 is required. The Makefile sets `GOTOOLCHAIN=go1.26.11`, so a
recent Go downloads that patch on the first build.

```bash
make build
./build/fluentumd version
```

That compiles the binary. `make localnet` is what starts local nodes.
Validator setup is in `docs/gcp-validators.md`.

## Versions on this branch

| Component | Version |
| --- | --- |
| fluentumd on this branch | `stage2` |
| Live testnet binary | `phase1` |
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
- `docs/devnet.md` — local single node and four-validator testnet
- `docs/gcp-validators.md` — four Google Cloud validators for `fluentum-testnet-1`
- `docs/ml-dsa.md` — pure ML-DSA-65 in the SDK
- `docs/roadmap.md` — later handshake and pure post-quantum signing
- `docs/threat-model.md` — draft threat model
- `docs/secrets-policy.md` — secrets policy
- `docs/owner-steps.md` — repository settings this branch does not change

## Licence

Apache-2.0. See `LICENSE`.
