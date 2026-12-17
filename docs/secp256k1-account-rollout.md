# secp256k1 account rollout

This binary accepts a secp256k1 account signature and still accepts a
hybrid Ed25519 + ML-DSA-65 account signature. Consensus keys stay
hybrid. The node key stays Ed25519. Peer encryption, when the config
says so, stays the hybrid ML-KEM-768 and X25519 handshake. That
handshake is transport confidentiality. It is not a post-quantum node
identity. There is no mainnet.

Account bytes already stored for a hybrid key are unchanged. There is
no genesis edit and no upgrade handler. See
`docs/adr/0007-secp256k1-accounts.md`.

## Why a rolling restart works

For a block that contains only transactions the previous binary already
accepted, both binaries write the same state and the same tx results.
Hybrid account signatures take the same ante path as before. Consensus
signatures are untouched.

A secp256k1 transaction is the case that splits the app hash. The
previous binary fails it in ante and leaves state unchanged. This
binary executes it. `DeterministicExecTxResult` hashes Code, Data,
GasWanted, and GasUsed. For a rejected key type those four fields match
on the old and new binaries. Log differs, and Log is not hashed, so a
rejected key type does not split the chain.

The safe condition is: every validator runs this binary before any
secp256k1 transaction is included in a block. That has to be enforced
operationally. The code does not hold the new rule back until a height.
An upgrade height is not required to migrate state. Use one only if
that operational rule cannot be kept. A halt-at-height upgrade is a
different procedure and is not what this note describes.

The seed sentry and `fluentum-web` do not vote. Upgrading them does not
by itself change the app hash. An upgraded RPC will CheckTx-accept a
secp256k1 transaction and gossip it. An upgraded validator can then put
it in a block. Do not send one, and do not point users at an upgraded
RPC, until all six validators are on this binary.

## Order

The six validators are val-1, val-2, val-3, val-4, eu-west, and us-west.
Restart one validator at a time. Leave the other five running.

1. Build the linux/amd64 binary and record its SHA-256. Install that
   exact file. Do not rebuild separately on each VM unless every build
   matches that checksum.
2. Tell every operator not to broadcast a secp256k1 transaction, and
   not to import a secp256k1 key into Keplr or Leap against this chain,
   until step 7. Leave the faucet on its current hybrid key.
3. On one validator: stop the process, replace the binary, start it
   with the same home and the same config. The handshake mode already
   in config stays as it is. This change does not edit `config.toml`.
4. Wait until that validator is at the same height as the others and
   its vote is in a commit. Then do the next validator. A reasonable
   order is eu-west, us-west, val-1, val-2, val-3, val-4. Any order is
   fine if it is one node at a time and each node is signing before the
   next restart.
5. After all six are on this binary and blocks are still committing,
   replace the binary on the seed sentry and on `fluentum-web` the same
   way, one at a time. Confirm the public RPC is at the validator height.
6. Before the first secp256k1 transaction, read the SHA-256 of the
   installed `fluentumd` on all six validators (val-1, val-2, val-3,
   val-4, eu-west, and us-west), on the seed sentry, and on
   `fluentum-web`. Every host must show
   `aed75d99b6f412a45ac1ca3958c9069a8f11edfffed3a697686f1bea299022af`.
   Do not send a secp256k1 transaction if any host differs.
7. Only then submit a secp256k1 transaction. A hybrid transaction
   remains valid throughout, including during the mixed-binary window.

## Keys that already exist

`keys add` on this binary defaults to secp256k1 and coin type 118
(`m/44'/118'/0'/0/0`). A key already in a keyring is not re-derived.
`keys show` on that name returns the same address as before.

A mnemonic that was recovered or created at coin type 4400 must be
recovered with `--coin-type 4400`. Without that flag the new default
derives a different, empty address. Do not send the reserve or the
faucet balance to that new address.

Hybrid account keys stay valid. Create one with:

```bash
fluentumd keys add NAME --key-type hybrid_ed25519_ml_dsa_65 --coin-type 4400
```

`--coin-type 4400` is required for an existing 4400 mnemonic. Omit it
only when the new 118 address is intentional. `scripts/join-testnet.sh`
still passes `--key-type` of the consensus algorithm and `--coin-type
4400`, so a validator account created by that script stays a hybrid
4400 account. This binary accepts that account. Do not drop those flags
from an existing operator mnemonic.

## Rollback

Before secp256k1 transactions are enabled, a validator that fails to
start or stops signing can be stopped and put back on the previous
binary. Do not enable secp256k1 transactions while any validator is on
the previous binary.

Once secp256k1 transactions are enabled, no validator may roll back to
the old binary. The old binary fails a secp256k1 transaction that this
binary executes, and that splits the chain.

If a secp256k1 transaction was included while a validator was still on
the old binary, stop the chain and restore from the pre-rollout data
on every validator. Do not keep going on a subset of the nodes.

## Gzip of the release binary

Install the uncompressed `fluentumd`. Its SHA-256 is
`aed75d99b6f412a45ac1ca3958c9069a8f11edfffed3a697686f1bea299022af`
(181,065,507 bytes). The gzip file published with this note was made
with GNU gzip 1.12, and only these flags:

```bash
gzip -c -9 build/release/fluentumd-linux-amd64 > fluentumd-linux-amd64.gz
```

There is no `-n` and no `--no-name`. GNU gzip then stores the original
name `fluentumd-linux-amd64` and the source file's mtime `1797488722`
(2026-12-17 06:25:22 UTC) in the header. That archive is 74,056,155
bytes and its SHA-256 is
`3f73b6a30583ae817f6dab1867adc3e478e5a4ae82d65d26fea8ceeab1803261`.
`gzip -c -9 -n` drops the name and the mtime, so its digest is
different. The same `gzip -c -9` reproduces `3f73b6a3` when the source
mtime is `1797488722`. Hosts check the uncompressed digest above.

## Not in this rollout

The base denomination stays `uflumx`. A Keplr chain-registry entry is
not part of this change. When that entry is written it needs coin type
118, bech32 prefix `flu`, and the secp256k1 account key. It should not
describe the chain as mainnet or as fully post-quantum.
