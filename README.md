# Fluentum

Status: the public testnet `fluentum-testnet-1` has been live since
9 December 2026, starting from block 1. It is an early research testnet.
It can be reset, it is not audited, and there is no mainnet. Test FLUM
has no value. Fluentum has never deployed FLUM as a real token.

- Join guide: https://fluentum.tech/join.html
- Public RPC and REST: `https://seed.fluentum.tech` (for example [`/status`](https://seed.fluentum.tech/status))
- Faucet: https://fluentum.tech/faucet.html
- Genesis SHA-256: `382f2f8812f71a946eea8846a3b10f6e0f6caf695a11562252571a8d43e74c89`
  (published at https://fluentum.tech/genesis.sha256)
- Release ref: `15b66137f46b87940fcc15bb4da8262b2282eaca` (`15b66137`),
  consensus-identical with the live binary build. To run a node on the
  public testnet, build from this ref as the join guide shows. `main`
  contains `crypto/hybrid` and the hybrid post-quantum signing code from
  `15b66137`, and `main` matches `15b66137` for consensus code.

## Signing

User accounts default to secp256k1, the key Keplr and Leap sign with.
A hybrid Ed25519 + ML-DSA-65 account
(`hybrid_ed25519_ml_dsa_65`) is opt-in via
`--key-type hybrid_ed25519_ml_dsa_65`. Other account key types,
including Ed25519-only, pure ML-DSA-65, and multisig, are rejected.
Validator votes stay on the hybrid scheme. `crypto/hybrid` forwards
that scheme to `github.com/fluentum-chain/hybrid-pq/sig` v0.1.0.

The node key is Ed25519. Peer encryption can be the hybrid ML-KEM-768
and X25519 handshake (`docs/adr/0006-p2p-handshake-modes.md`). That is
encrypted transport. It is not a post-quantum node identity, and it is
not a pure post-quantum signature. There is no mainnet.

## Token and faucet

The display ticker is FLUM (base unit `uflumx`, 1 FLUM = 1,000,000 uflumx).
SLIP-44 coin type 4400 is registered as FLUM. Test FLUM comes from the
faucet at https://fluentum.tech/faucet.html: 10 test FLUM per request,
one request per address and one per connection every 24 hours. Test FLUM
has no value.

## Wallet

`fluentumd keys add` derives a secp256k1 account on BIP-44 coin type 118
(`m/44'/118'/0'/0/0`). 118 is the coin type Keplr and Leap use when a
chain-registry entry does not override it. SLIP-44 coin type 4400 is
still registered as FLUM. A later chain-registry entry should set
`coinType` to 118 so those wallets match this default.

`fluentumd tx` signs with the key stored in the keyring. This change
does not re-derive a stored key. Genesis and operator mnemonics that
were derived with `--coin-type 4400` recover to the same address only
with `--coin-type 4400`. The new default derives a different, empty
address from that mnemonic. The note is in `docs/adr/0002-naming.md`.

```bash
fluentumd keys add mykey
fluentumd keys show mykey --address
fluentumd keys add pqkey --key-type hybrid_ed25519_ml_dsa_65 --coin-type 4400
```

Any `fluentumd tx` command on the public testnet needs gas flags, for
example `--gas auto --gas-adjustment 1.5 --gas-prices 0uflumx`:

```bash
fluentumd tx bank send mykey <flu1-recipient> 1000000uflumx \
  --chain-id fluentum-testnet-1 --gas auto --gas-adjustment 1.5 --gas-prices 0uflumx
```

A local single node (`fluentum-local-1`) and a local network
(`fluentum-local-4`) also produce blocks. See `docs/devnet.md`. The
public testnet `fluentum-testnet-1` has six validators: val-1, val-2,
val-3, val-4, eu-west, and us-west.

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
  builds match, and writes SHA-256 checksums.
- `make localnet` runs `scripts/devnet.sh prove`. That starts a single
  validator on `fluentum-local-1`, waits for a block, submits one bank
  send, stops that node, then does the same on `fluentum-local-4`.
  That local chain id is not the public testnet. `fluentum-testnet-1`
  has six validators: val-1, val-2, val-3, val-4, eu-west, and us-west.
  Homes stay under `build/devnet/` and are not committed. See
  `docs/devnet.md`.
- `fluentumd init` writes a node home. Listeners stay on `127.0.0.1`
  (RPC `26657`, P2P `26656`, pprof `6060`, gRPC `9090`). REST is disabled.
  The base denomination is `uflumx`.

Continuous integration runs on a push to this branch and to `main`, and on
a pull request into `main`. See `docs/ci.md` and `docs/CHECKS.md`.

## What does not work

- There is no mainnet.
- The node key is Ed25519. The hybrid P2P handshake is encrypted
  transport only. Pure post-quantum signatures are not the account or
  consensus scheme.
- Cosmos EVM, zero-knowledge proofs, and IBC are not in this branch.
  secp256k1 accounts are the signature type a later IBC module would
  expect. They do not add IBC.
- No throughput or latency number is stated. None has been measured.

## Names

| Item | Value |
| --- | --- |
| Account prefix | `flu` (`fluvaloper`, `fluvalcons`, and the `pub` forms) |
| Base denomination | `uflumx` (6 decimals, display ticker FLUM, display denomination `flumx`) |
| Local chain ids | `fluentum-local-1`, `fluentum-local-4` |
| Testnet chain id | `fluentum-testnet-1` |
| BIP-44 coin type | 118 for new keys (`m/44'/118'/0'/0/0`). SLIP-44 coin type 4400 is registered as FLUM. Recover a 4400 mnemonic with `--coin-type 4400` |

The local network uses `fluentum-local-4` so it does not share the
public testnet id. `fluentum-testnet-1` has six validators: val-1,
val-2, val-3, val-4, eu-west, and us-west. See `docs/adr/0002-naming.md`
and `docs/devnet.md`.

## Public testnet

| Item | Value |
| --- | --- |
| Chain id | `fluentum-testnet-1` |
| Chain start | Block 1, 9 December 2026 (a new chain) |
| Validators | 6: val-1, val-2, val-3, val-4, eu-west, and us-west |
| Signing | secp256k1 accounts by default; hybrid accounts opt-in; validator votes stay hybrid Ed25519 + ML-DSA-65 |
| P2P handshake | Hybrid ML-KEM-768 and X25519 transport when configured. Node identity stays Ed25519 |
| Release ref | `15b66137`, consensus-identical with the live binary build |
| Consensus | CometBFT v0.40.0 |
| Application | Cosmos SDK v0.55.1 (binary `fluentumd`) |
| Token | Test FLUM, base unit `uflumx` (1 FLUM = 1,000,000 uflumx). No value. |
| Faucet | https://fluentum.tech/faucet.html |
| Genesis SHA-256 | `382f2f8812f71a946eea8846a3b10f6e0f6caf695a11562252571a8d43e74c89` |
| Public RPC / REST | `https://seed.fluentum.tech` (for example [`/status`](https://seed.fluentum.tech/status)) |
| Join guide | https://fluentum.tech/join.html |
| Public site | https://fluentum.tech |

`scripts/join-testnet.sh` installs a node for this chain. It sets
`p2p.pex = false`, so the node talks only to the seed until the blocksync
and seed peer-exchange fix is out. On a host with 3 GiB of RAM or less it
sets `iavl-cache-size = 50000` and `GOMEMLIMIT=1000MiB`. It refuses to run
when the node home `/var/lib/fluentum/.fluentum` already exists. A
non-default `--release-tag` skips the hard-coded binary pin and checks
only that release's `SHA256SUMS.txt`.

Testnet tokens have no value. Do not commit genesis files, keys, or peer
lists.

## Build

Go 1.26.12 is required. The Makefile sets `GOTOOLCHAIN=go1.26.12`, so a
recent Go downloads that patch on the first build.

```bash
make build
./build/fluentumd version
```

That compiles the binary. `make localnet` is what starts local nodes. To
join the public testnet, follow the join guide at
https://fluentum.tech/join.html, which builds from the release ref
`15b66137`.

## Versions on this branch

| Component | Version |
| --- | --- |
| fluentumd | `stage2` |
| Cosmos SDK | v0.55.1 |
| CometBFT | v0.40.0 |
| Go | 1.26.12 |

How those versions were chosen is in `docs/adr/0001-stack-family.md`.
Cosmos EVM is not a dependency.

## Documentation

- `SECURITY.md` — how to report a vulnerability
- `CONTRIBUTING.md` — build, test, and review
- `docs/adr/` — stack, naming, and the no-plugin rule
- `docs/devnet.md` — local single node and local network `fluentum-local-4`
- `docs/ml-dsa.md` — how to enable ML-DSA-65 later
- `docs/threat-model.md` — draft threat model
- `docs/secrets-policy.md` — secrets policy
- `docs/owner-steps.md` — repository settings this branch does not change
- Join guide — https://fluentum.tech/join.html

## Contact

Email: info@tgi.biz.id

## Licence

Apache-2.0. See `LICENSE`.
