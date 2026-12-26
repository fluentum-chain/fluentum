# ADR 0006: P2P handshake modes

- Status: proposed
- Date: 2026-12-17

## Context

ADR 0005 implemented `p2p/hybridconn` and left the live transport on
`MakeSecretConnection`. The network is four team validators (val-1,
val-2, val-3, and val-4), two remote validators (eu-west and us-west),
and a seed sentry. It cannot switch every node in one step. An upgraded
binary has to keep speaking to a node that has not been restarted with
the new mode.

The node id is the hash of the Ed25519 node key. `persistent_peers` and
`seeds` stay `id@host:port`. This ADR does not change consensus
timeouts, the privval socket, or genesis.

## Decision

`[p2p] handshake` is one of:

| Value | Behaviour |
| --- | --- |
| `classical`, or absent | The existing X25519 Station-to-Station handshake. This is the default |
| `hybrid-preferred` | ML-KEM-768 with X25519 when the peer offers an encapsulation key. Otherwise the classical handshake, on the same connection |
| `hybrid-required` | ML-KEM-768 with X25519. A peer that does not offer an encapsulation key is refused |

`hybrid-preferred` and `hybrid-required` send the 32-byte X25519
ephemeral public key in protobuf field 1 of the same delimited
`BytesValue` the classical handshake reads. The ML-KEM-768
encapsulation key is protobuf field 2. A classical peer stores field 1
and skips field 2. It does not need a new binary to accept the extra
field.

If field 2 is present on both sides, each side encapsulates to the
other key. Record keys are HKDF-SHA-256 over the X25519 secret and both
ML-KEM secrets. The Ed25519 node key signs that transcript. The
connection reports `hybrid`.

If field 2 is absent, `hybrid-preferred` calls `FinishSecretConnection`
with the ephemeral keys already exchanged. The connection reports
`classical`. `hybrid-required` returns an error and closes.

The privval socket still calls `MakeSecretConnection` directly.

A connected peer logs `peer connected` with `handshake=classical` or
`handshake=hybrid`. `/net_info` includes the same string on each peer.

### Downgrade

In `hybrid-preferred`, an on-path attacker who deletes field 2 in both
directions makes both peers fall back to classical. Traffic is then
protected by X25519 only. The attacker does not learn the X25519 secret
by deleting the field, and still cannot forge the Ed25519 node
signature, so the dialed node id check still holds. The loss is
post-quantum confidentiality of that connection, not authentication.

Deleting field 2 in only one direction does not produce a classical
session. The side that still sees an encapsulation key continues with
ML-KEM and then reads the other side's classical authentication record.
That record is not a hybrid ciphertext, so the handshake returns
`ErrModeMismatch` and closes. The side that lost field 2 does not
complete the classical handshake either.

`hybrid-required` does not have this fallback. A missing encapsulation
key is a failed handshake. A downgrade attacker cannot force that node
onto X25519.

`classical` never offers field 2. It is what an upgraded binary does
until the config changes, so a rollout does not alter existing links
until an operator sets the mode.

Node identity stays Ed25519. This is not a post-quantum authentication
of the peer.

## Consequences

- Operators add one line to `config.toml`. Nodes already running keep
  classical behaviour until that line is set and the process is restarted.
- `hybrid-required` is the mode that refuses a downgrade. It partitions
  a node from any peer still on `classical`. Once every node is on
  `hybrid-required`, a new classical node, including a new sentry, is
  cut off until it offers the hybrid handshake.
- `FLUENTUM_REGENERATE_FORKS=1` copies CometBFT v0.40.0 and applies the
  consensus-key patch only. It does not replay the handshake wiring in
  the committed fork. Do not regenerate until the script applies that
  wiring, or `build/forks/SHA256SUMS` will not match.
- The rollout order is `docs/p2p-handshake-rollout.md`.
