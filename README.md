# Fluentum

Status: the public testnet `fluentum-testnet-1` has been live since
9 December 2026, starting from block 1. It is an early research testnet.
It can be reset, it is not audited, and there is no mainnet. Test FLUMX
has no value. Fluentum has never deployed FLUMX as a real token.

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

Transaction signing is hybrid ML-DSA-65 + Ed25519
(`hybrid_ed25519_ml_dsa_65`). Classical-only accounts are rejected on this
chain. `crypto/hybrid` forwards that scheme to
`github.com/fluentum-chain/hybrid-pq/sig` v0.1.0.

The node-to-node (p2p) handshake is still classical. A post-quantum
handshake and pure post-quantum signing are later stages, with no dates.

## Token and faucet

The token and faucet denom is FLUMX for now (base unit `uflumx`). The
SLIP-44 registration for coin type 4400 is pending. The ticker becomes
FLUM once SLIP-44 approves that registration. Test FLUMX comes from the
faucet at https://fluentum.tech/faucet.html: 10 test FLUMX per request,
one request per address and one per connection every 24 hours. Test FLUMX
has no value.

## Wallet

`fluentumd keys add` derives accounts on BIP-44 coin type 4400 by default
(`m/44'/4400'/0'/0/0`). `fluentumd tx` signs with the key stored in the
keyring. 4400 is the requested SLIP-44 coin type. Registration is pending.
The display denom stays FLUMX until SLIP-44 approves it, at which point
the ticker becomes FLUM. The genesis validator account keys were created
with `--coin-type 4400`, which matches this default.

A testnet key derived earlier on coin type 118 comes out as a different
address from the same mnemonic. A key already stored in a keyring is
unchanged. Recover that mnemonic with `--coin-type 118` when the old
address is required. The migration note is in `docs/adr/0002-naming.md`.

```bash
fluentumd keys add mykey --key-type hybrid_ed25519_ml_dsa_65
fluentumd keys show mykey --address
```

Any `fluentumd tx` command on the public testnet needs gas flags, for
example `--gas auto --gas-adjustment 1.5 --gas-prices 0uflumx`:

```bash
fluentumd tx bank send mykey <flu1-recipient> 1000000uflumx \
  --chain-id fluentum-testnet-1 --gas auto --gas-adjustment 1.5 --gas-prices 0uflumx
```

A local single node (`fluentum-local-1`) and a local four-validator
network (`fluentum-local-4`) also produce blocks. See `docs/devnet.md`.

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
  send, stops that node, then does the same for four validators on
  `fluentum-local-4`. Homes stay under `build/devnet/` and are not
  committed. See `docs/devnet.md`.
- `fluentumd init` writes a node home. Listeners stay on `127.0.0.1`
  (RPC `26657`, P2P `26656`, pprof `6060`, gRPC `9090`). REST is disabled.
  The base denomination is `uflumx`.

Continuous integration runs on a push to this branch and to `main`, and on
a pull request into `main`. See `docs/ci.md` and `docs/CHECKS.md`.

## What does not work

- There is no mainnet.
- The node-to-node (p2p) handshake is still classical. A post-quantum
  handshake and pure post-quantum signing are later stages, with no dates.
- Cosmos EVM and IBC are not in this branch.
- No throughput or latency number is stated. None has been measured.

## Names

| Item | Value |
| --- | --- |
| Account prefix | `flu` (`fluvaloper`, `fluvalcons`, and the `pub` forms) |
| Base denomination | `uflumx` (6 decimals, display denomination `flumx`) |
| Local chain ids | `fluentum-local-1`, `fluentum-local-4` |
| Testnet chain id | `fluentum-testnet-1` |
| BIP-44 coin type | 4400 (`m/44'/4400'/0'/0/0`). Registration is pending; the ticker becomes FLUM once SLIP-44 approves it |

The four-validator local network uses `fluentum-local-4` so it does not
share the public testnet id. See `docs/adr/0002-naming.md` and
`docs/devnet.md`.

## Public testnet

| Item | Value |
| --- | --- |
| Chain id | `fluentum-testnet-1` |
| Chain start | Block 1, 9 December 2026 (a new chain) |
| Validators | 4 at genesis; outside validators can join |
| Signing | Hybrid ML-DSA-65 + Ed25519; classical-only accounts are rejected |
| P2P handshake | Still classical; a post-quantum handshake is a later stage, with no date |
| Release ref | `15b66137`, consensus-identical with the live binary build |
| Consensus | CometBFT v0.40.0 |
| Application | Cosmos SDK v0.55.1 (binary `fluentumd`) |
| Token | Test FLUMX, base unit `uflumx` (1 FLUMX = 1,000,000 uflumx). No value. |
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
- `docs/devnet.md` — local single node and four-validator testnet
- `docs/ml-dsa.md` — how to enable ML-DSA-65 later
- `docs/threat-model.md` — draft threat model
- `docs/secrets-policy.md` — secrets policy
- `docs/owner-steps.md` — repository settings this branch does not change
- Join guide — https://fluentum.tech/join.html

## Contact

Email: info@tgi.biz.id

## Licence

Apache-2.0. See `LICENSE`.
