# Hybrid signing report

Branch: `stage2/hybrid-signing`
Report commit: `47346fa27cb87ae78e23c37274a902f11ca4054d`
Parent of that commit: `72a4e7b15d1e6537b3401cde808360e7ebd0d5ec`
Base: `restart/phase0` at `850641159dfc0b0eb47ba9227fccd1acac29ccd0`
`main` was not changed. No pull request.

`origin/stage2/ci-guardrails` at `aa61b256af5fc3e0bc8d16d4e9cfaf5ac90dfc9c`
is merged. The merge commit has two parents. It was not a rebase.

## Commits on this branch

| SHA | Subject |
| --- | --- |
| `1d49cd27ebd4bdbd38a27d9448413f696c01bda4` | Add the hybrid ML-DSA-65 and Ed25519 signature package. |
| `0ea83e252ef033ed778d1eb6f7f7267f712661ea` | Wire hybrid keys into account and consensus signing. |
| `9b1709f0aeb19d46e18a7de330d03f10eb630f4b` | Enforce the signing guard and record the hybrid design. |
| `72a4e7b15d1e6537b3401cde808360e7ebd0d5ec` | Merge origin/stage2/ci-guardrails into stage2/hybrid-signing. |
| `47346fa27cb87ae78e23c37274a902f11ca4054d` | Record the hybrid signing measurements and the localnet run. |

The merge also brings the guardrail commits `623883aa2`, `66899ff70`,
`3a109b7dc`, and `aa61b256a`.

## What was chosen

ML-DSA-65, not ML-DSA-44 or ML-DSA-87. It is the FIPS 204 category 3
parameter set. ML-DSA-87 signatures are 4595 bytes. This pass did not
measure a reason to take that size.

Go 1.26.11 has no `crypto/mldsa` directory. ML-DSA-65 is
`github.com/cloudflare/circl` v1.6.5. The `LICENSE` file at that tag is
the 3-clause BSD licence. Ed25519 is the Go 1.26.11 standard library.
A signature is accepted only when both halves verify. The first four
bytes are version, scheme id, and flags. Scheme id 1 is this pair.
Flags must be zero.

Design: `docs/adr/0004-hybrid-signing.md`.
Restart plan: `docs/fluentum-testnet-1-genesis.md`. Validator key files
stay on the VM. The plan does not copy them off the host.

## Files

| Path | Role |
| --- | --- |
| `crypto/hybrid/` | Scheme, verifier, tests, fuzz targets |
| `testdata/pq-vectors/hybrid-ed25519-ml-dsa-65.json` | Public keys and signatures. No private keys |
| `crypto/keys/hybrid/` | Cosmos SDK account key and keyring algorithm |
| `crypto/cometkey/` | CometBFT consensus key |
| `crypto/wire/` | Hooks into the patched SDK and CometBFT |
| `scripts/prepare-hybrid-fork.py` | Copies v0.40.0 and v0.55.1 and adds the field and hooks |
| `scripts/localnet.sh` | Four local validators |
| `app/ante_hybrid.go` | Rejects a non-hybrid transaction public key |
| `docs/adr/0004-hybrid-signing.md` | Design |
| `docs/fluentum-testnet-1-genesis.md` | Testnet restart plan |

`go.mod` replaces `github.com/cometbft/cometbft` and
`github.com/cosmos/cosmos-sdk` with `build/forks/cometbft` and
`build/forks/cosmos-sdk`. Those trees are committed. `make prepare`
checks `build/forks/SHA256SUMS`. A local replace is not a `go.sum` line.

## Wired

- One `hybrid.Verifier`. Account keys and consensus keys call it.
- New Cosmos key type `hybrid_ed25519_ml_dsa_65`. The software keyring
  lists only that algorithm. `keys add` defaults to it.
- The ante handler rejects secp256k1, Ed25519-only, and pure ML-DSA-65
  public keys. A unit test fails if one of those is accepted.
- `init` defaults to the hybrid consensus key and returns an error for
  any other algorithm, including `ed25519`.
- Vote and proposal bytes are signed and checked in unit tests.
- A gentx carries `/fluentum.crypto.hybrid.v1.PubKey` for both the
  validator key and the signer. Four of those gentxs were collected.
- `make localnet` started four processes. Height 3's previous commit
  had four signatures, each 3377 bytes.

## Not wired

- CometBFT `p2p/conn/secret_connection.go` still uses X25519
  (`golang.org/x/crypto/curve25519`) and an Ed25519 node key. That
  authenticates the connection. It does not sign a vote or a transaction.
  Changing it means a larger CometBFT patch than the one public-key
  field added here. It was not changed.
- Pure ML-DSA-65 remains in the SDK and CometBFT modules. Fluentum
  `init` and the ante handler do not select it.
- `keys add --dry-run` still constructs an in-memory keyring inside the
  SDK command, without this chain's keyring option.
- Multisig accounts are rejected.
- Vote extensions stay off. The same private key would sign them if
  they were enabled. That path was not run.
- The remote signer was not run. The read-limit patch makes the limit
  follow the current signature size. That was not exercised against a
  remote signer.

## Sizes and time

Encoding, fixed by the parameter sets:

| Object | Bytes |
| --- | --- |
| Public key | 1988 (4 + 32 + 1952) |
| Signature | 3377 (4 + 64 + 3309) |
| Encoded private key | 36 (4 + 32-byte seed) |

Ed25519-only sizes for comparison: public key 32, signature 64.

`TestMeasuredSizesAndTime` is the mean of 16 sequential calls on one
goroutine, after one warmup sign. Machine: 4 vCPU, the kernel reports
`Intel(R) Xeon(R) Processor`, Go 1.26.11. Two runs:

| Run | Key generation | Sign | Verify |
| --- | --- | --- | --- |
| 1 | 196 µs | 83 µs | 204 µs |
| 2 | 194 µs | 189 µs | 201 µs |

Sign time changed between the runs. These are not a throughput number
and not a constant-time measurement.

Localnet, one machine, four processes, chain `fluentum-local-1`,
height 3 previous commit:

| Item | Value |
| --- | --- |
| Signatures in the commit | 4 |
| Each signature | 3377 bytes |
| Commit signature bytes | 13508 |
| Same commit with 64-byte signatures | 256 |
| Difference in that commit | 13252 bytes |

The proposal signature is the same 3377 bytes. It was not read off the
network. It is not a field of the committed block. Public keys are in
genesis and validator updates, not repeated in every commit.

## Classical crypto sweep

First-party production Go calls Ed25519 and ML-DSA only from
`crypto/hybrid/`. The signing guard is in `enforce` mode and reports
no finding outside that directory. Tests import the stock key types so
they can show those keys are rejected. Dependencies are not scanned by
that guard.

| Item | Where | Class |
| --- | --- | --- |
| Ed25519 inside the hybrid | `crypto/hybrid` | Part of the scheme. The standard-library verifier rejects a non-canonical scalar |
| secp256k1 transaction signature | SDK `crypto/keys/secp256k1`, still linked | must-change for use. The ante handler rejects it. The keyring does not offer it |
| Ed25519-only transaction signature | SDK `crypto/keys/ed25519` | must-change for use. The ante handler rejects it |
| Pure ML-DSA-65 transaction or consensus signature | SDK and CometBFT `mldsa65` | must-change for use. Not this scheme. Ante and `init` reject it |
| Ed25519 consensus implementation left in CometBFT | `crypto/ed25519` in the v0.40.0 tree | later. `init` refuses the algorithm. The code is still in the module |
| secp256k1 left in the SDK, including ledger paths | SDK crypto packages | later. Not selected by this chain's keyring or ante handler |
| BIP-32 seed for the hybrid account key | `crypto/keys/hybrid` calls `hd.Secp256k1.Derive` | acceptable for testnet. It returns 32 bytes. It does not produce a secp256k1 signature |
| P2P node key, Ed25519 | CometBFT `p2p` | acceptable for testnet. Later if the transport identity changes |
| `SecretConnection`, X25519 and Ed25519 | CometBFT `p2p/conn/secret_connection.go` | acceptable for testnet. It is the connection handshake, not a block or a transaction. Later for a post-quantum handshake |

## Tests run here

- `go test` on `./crypto/hybrid`, `./crypto/keys/hybrid`, `./crypto/cometkey`, `./crypto/wire`, `./app`, and `./cmd/fluentumd/cmd`.
- Signing guard, enforce mode, no findings.
- Guard unit tests: 22 tests, after the merge.
- `make localnet`: height 3, four hybrid commit signatures.
- `go test -race -count=1` on `./crypto/...`, `./app`, `./cmd/...`, and `./internal/...`.
- `scripts/gitleaks-fixture.sh` with gitleaks v8.30.1: the working tree had no finding, and the planted fixture outside the tree was reported. `.gitleaks.toml` keeps the default rules and skips `build/`, which is gitignored and holds the patched module copies and the localnet homes.
- Fuzz targets `FuzzParse` and `FuzzVerify` exist. The smoke job runs each for 10 seconds. That job was not the source of the numbers above.

GitHub Actions on the push of this branch is not in this file yet.

## Risks

- `make prepare` checks the committed fork trees before a Go build.
- The protobuf descriptor for the account key is built in process from a hand-written message description. It matches field 1 as bytes. A later field has to be added in both the marshal code and that description.
- The CometBFT patch edits generated `keys.pb.go` in place. Regenerating that file with another plugin would drop field 6 unless the patch is reapplied.
- ML-DSA signing uses the FIPS 204 zero randomness input so the vectors and the consensus signature are deterministic. This report does not measure whether that leaks through timing.
- The two sign-time runs above do not agree. Do not quote one of them as the cost of a block.
- The localnet is four processes on one machine. It is not four VMs and it is not `fluentum-testnet-1`.
- No audit.

## Open questions

- Whether the P2P handshake should move in a later patch, and which KEM.
- Whether pure ML-DSA-65 and secp256k1 should be deleted from the linked SDK, or left unreachable.
- Whether account derivation should stop using BIP-32. At the time of this report, ADR 0002 left the coin type undecided. The default is now coin type 4400. See `docs/adr/0002-naming.md`.
- Whether a later scheme id should be ML-DSA-87, a different classical half, or a signature that does not carry Ed25519.
- Vote extensions are off. Turning them on needs a run that checks the extension signature, not only the vote.
