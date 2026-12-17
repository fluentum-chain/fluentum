# ADR 0007: secp256k1 accounts by default

- Status: accepted
- Date: 2026-12-17

## Context

On 12 December 2026 the chain architecture was locked as follows.
Validator consensus stays the hybrid Ed25519 and ML-DSA-65 scheme.
The peer handshake can be the hybrid ML-KEM-768 and X25519 transport.
User accounts are standard secp256k1 by default, so Keplr, Leap, and a
later IBC client can sign. Hybrid accounts stay available as an opt-in.
There is no EVM and no zero-knowledge layer.

ADR 0004 required every account signature to be hybrid. The ante
handler rejected secp256k1, so a Keplr transaction could not be
accepted. `fluentumd keys add` defaulted to the hybrid algorithm and
to BIP-44 coin type 4400. This ADR supersedes that account rule.
It does not change consensus keys, the consensus `pub_key_types` list,
or the P2P handshake.

The P2P layer, when `handshake` is `hybrid-preferred` or
`hybrid-required`, encrypts the connection. It does not make the node
identity post-quantum. The node key stays Ed25519. There is no mainnet.

## Decision

### Which account keys verify

A transaction signer is accepted when the public key is either:

- the Cosmos SDK secp256k1 account key, protobuf type
  `/cosmos.crypto.secp256k1.PubKey`, 33-byte compressed SEC1 key, or
- a hybrid key whose type is `hybrid_ed25519_ml_dsa_65` and whose bytes
  parse as that scheme.

Any other concrete type is rejected. That includes Ed25519-only, pure
ML-DSA-65, secp256r1, secp256k1eth, a truncated secp256k1 key, and
multisig. Multisig stays rejected because a nested key could be one of
those types, and this decision adds secp256k1 rather than a third
account class. The SDK ante handler still verifies the signature of an
admitted key. Admitting the type does not skip that check.

When the transaction omits the key, the account's stored key is checked
the same way. Simulation still skips a missing key so gas can be
estimated first. A genesis account with no public key is still allowed.
A genesis account whose key is present must be one of the two admitted
types. Hybrid genesis accounts already on `fluentum-testnet-1` stay
valid. Account storage is unchanged, so there is no state migration
and no upgrade handler.

Consensus votes and proposals stay on `crypto/cometkey`. `fluentumd
init` and `fluentumd testnet init-files` still reject a consensus
algorithm other than `hybrid_ed25519_ml_dsa_65`.

### CLI

`fluentumd keys add` defaults to `--key-type secp256k1`. The hybrid
type is `--key-type hybrid_ed25519_ml_dsa_65`. The software keyring
lists those two algorithms. Ed25519-only and pure ML-DSA-65 are not
offered. Ledger support is secp256k1 only.

New derivation uses BIP-44 coin type 118, path `m/44'/118'/0'/0/0`.
118 is the coin type Keplr and Leap use when a chain-registry entry
does not set another value. SLIP-44 coin type 4400 stays registered
as FLUM. The HD coin type and the SLIP-44 registration are different
choices. A later chain-registry entry should set `coinType` to 118 so
those wallets match this default. Setting it to 4400 would make a
wallet address differ from `keys add`.

Changing the default does not rewrite a keyring. A stored private key
is what `keys show` and `tx` use. Recovering a mnemonic that was
derived on coin type 4400 requires `--coin-type 4400`. The same
mnemonic with the new default produces a different address, and that
address starts empty. Consensus keys (`priv_validator_key.json`,
`node_key.json`) are not BIP-44 account keys.

`keys add --dry-run` still builds an in-memory SDK keyring that does
not receive this chain's keyring option. Dry-run of the default
secp256k1 key works. Dry-run of the hybrid type does not.

### What this does not do

- No EVM, and secp256k1eth is not an account key.
- No zero-knowledge proofs.
- IBC is not wired in this branch. secp256k1 accounts are the signature
  scheme a later IBC module would expect. They do not add IBC.
- The base denomination stays `uflumx`. The display denomination string
  stays `flumx`. Renaming either is a separate change.
- Pure post-quantum account or consensus signatures are not introduced.
  The hybrid account scheme is still Ed25519 together with ML-DSA-65.

## Consequences

A secp256k1 transaction that the previous binary rejected is valid on
this binary. A hybrid transaction stays valid. Rolling this onto
`fluentum-testnet-1` is a transaction-validity change, not a store
migration. The rollout steps are `docs/secp256k1-account-rollout.md`.

An upgraded proposer that includes a secp256k1 transaction while any
validator still runs the previous binary produces a different app hash
on the two binaries. A rejected key type does not.
`DeterministicExecTxResult` hashes Code, Data, GasWanted, and GasUsed,
and those match on both binaries when both reject the key. Log differs
and is not hashed. An upgrade height is not required for the store. It
would be required only if operators cannot keep secp256k1 transactions
out of blocks until every validator runs this binary.
