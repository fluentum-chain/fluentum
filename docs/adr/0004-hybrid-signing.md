# ADR 0004: Hybrid ML-DSA-65 and Ed25519 signatures

- Status: accepted
- Date: 2026-12-09

Account admission in the sections below was superseded on 17 December
2026 by `docs/adr/0007-secp256k1-accounts.md`. Consensus signing in this
ADR is unchanged. The account text is kept as the record of the rule
that `fluentum-testnet-1` launched with.

## Context

Account transactions and validator votes on this chain must not be valid
when only a classical signature checks. The scheme also has to be
replaceable later, so the encoding carries a version and a scheme id.

ADR 0001 pins Cosmos SDK v0.55.1, CometBFT v0.40.0, and Go 1.26.11.
Go 1.26.11 has `crypto/mlkem` and no `crypto/mldsa` package. Checked on
9 December 2026 against the `go1.26.11` toolchain: `src/crypto/mldsa`
is absent.

CometBFT v0.40.0 and the SDK already contain a pure ML-DSA-65 key type.
That type is not a hybrid: one ML-DSA signature is enough. This ADR does
not use it for Fluentum accounts or consensus.

ADR 0003 still forbids loading signature code as a plugin. The hybrid
implementation is compiled into `fluentumd`.

## Decision

### Scheme

The scheme id is 1, version is 1. The name is `hybrid_ed25519_ml_dsa_65`.

ML-DSA-65 is the FIPS 204 parameter set at NIST security category 3.
ML-DSA-44 is category 2. ML-DSA-87 is category 5 and has a larger
signature (4595 bytes against 3309). Category 3 is the set used here.
No performance or security ranking beyond the published parameter sets
is claimed.

ML-DSA-65 is `github.com/cloudflare/circl` v1.6.5,
`sign/mldsa/mldsa65`. The module `LICENSE` at that tag is the 3-clause
BSD licence. Ed25519 is `crypto/ed25519` from Go 1.26.11. That verifier
rejects a non-canonical scalar. It is not CometBFT's ZIP-215 verifier.

A signature is 4 byte header, 64 byte Ed25519 signature, 3309 byte
ML-DSA-65 signature: 3377 bytes. A public key is 4 + 32 + 1952 = 1988
bytes. The private key encoding is the 4 byte header plus a 32 byte
master seed. HKDF-SHA-256 expands that seed into the two scheme seeds.

The header is `version || scheme id || flags`. Flags must be zero.
Another version or scheme id is rejected. Callers use
`hybrid.Verifier`. The Ed25519 and ML-DSA libraries are called inside
`github.com/fluentum-chain/hybrid-pq/sig` v0.1.0. `crypto/hybrid`
forwards the exported sign, verify, key generation, and parse functions
to that module. The module is the extracted copy of this scheme, and the
error values are the same ones this package exports.

Ed25519 signs the prefix `fluentum-hybrid-v1` and a zero byte, then the
message. ML-DSA-65 signs the message with the context
`fluentum/hybrid/1` and the FIPS 204 zero randomness input, so signing
is deterministic. A stock CometBFT ML-DSA signature uses an empty
context and is not a valid half of this scheme.

Both halves are checked. The error does not say which half failed.

### Account keys

`crypto/keys/hybrid` is a Cosmos SDK public and private key. It is
registered on the interface registry. The software keyring offers only
this algorithm. `keys add` defaults to it.

The ante handler rejects a transaction whose signer public key is any
other concrete type, including secp256k1, Ed25519, and pure ML-DSA-65.
When the transaction omits the key, the account's stored key is checked
the same way. A genesis account whose public key is present and is not
this scheme is rejected. Simulation skips the stored-key check so gas
can be estimated before a key is selected. A real transaction does not. Proto, JSON, and amino decoding
call `ParsePublicKey` or `ParsePrivateKey` before the key is stored.
`Address` is empty when the encoding does not parse.

### Consensus keys

Validator votes and proposals are signed by `crypto/cometkey`, which
calls the same package.

CometBFT stores consensus public keys in a closed protobuf oneof, and
the SDK converts SDK keys to that oneof in a closed type switch.
Those two functions cannot see a type that lives in this module, and
this module cannot be imported by either of them. `scripts/prepare-hybrid-fork.py`
records how CometBFT v0.40.0 and Cosmos SDK v0.55.1 were copied and
patched. The patched trees are committed under `build/forks/` and
`go.mod` replaces the two modules with those directories. `make prepare`
checks `build/forks/SHA256SUMS`. The patch adds:

- oneof field `hybrid_ed25519_mldsa65 = 6` on `tendermint.crypto.PublicKey`,
  with the matching marshal and unmarshal code
- `HybridPubKeyToProto`, `HybridPubKeyFromProto`, and `HybridKeyType`
- `ExtraToCmtProto` and `ExtraFromCmtProto`
- `ExtraValidatorPrivKey`
- the remote-signer read limit, so it follows the signature size instead
  of a value captured at process start

Stock key types are unchanged. `crypto/wire` sets the hooks at process
start. A local replace is not a `go.sum` line. The committed trees and
`build/forks/SHA256SUMS` are the pin.

`init` defaults to this consensus algorithm and rejects any other.
Genesis `validator.pub_key_types` is that single name. The vote
signature limit is raised by the difference between 3377 and the
previous maximum, and the commit-byte budget moves by the same amount.

`priv_validator_key.json` uses the amino names
`cometbft/PubKeyHybridEd25519MlDsa65` and
`cometbft/PrivKeyHybridEd25519MlDsa65`.

## What this pass does not change

- CometBFT `SecretConnection` still authenticates the P2P connection
  with X25519 and Ed25519. The node key is still Ed25519. That is the
  transport handshake, not a vote or a transaction.
- Pure ML-DSA-65, secp256k1, and Ed25519 remain inside the SDK and
  CometBFT modules. The Fluentum ante handler and `init` do not select
  them. The signing guard does not scan those modules.
- `keys add --dry-run` still builds an in-memory keyring inside the SDK
  without this chain's keyring option. The normal `keys add` path uses
  the option.
- Multisig accounts are rejected by the ante handler.
- Vote extensions stay at the SDK default, off. If they are enabled
  later, the same private key signs the extension bytes.

## Consequences

- `make prepare` must run before a Go command. `make build` and
  `make test` do that.
- A new scheme is a new scheme id in `github.com/fluentum-chain/hybrid-pq/sig`,
  a forwarder update in `crypto/hybrid`, and a review of the consensus
  oneof if the public key length changes.
- Switching a running chain to this scheme is a new genesis. See
  `docs/fluentum-testnet-1-genesis.md`.
