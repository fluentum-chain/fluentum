# ADR 0005: Hybrid ML-KEM-768 and X25519 P2P handshake

- Status: proposed
- Date: 2026-12-16

## Context

The peer connection is still the CometBFT Station-to-Station handshake in
`build/forks/cometbft/p2p/conn/secret_connection.go`. Each side sends a
32-byte X25519 ephemeral public key, derives ChaCha20-Poly1305 record
keys from that Diffie-Hellman secret, and signs the Merlin transcript
with the Ed25519 node key. `p2p/transport.go` calls
`MakeSecretConnection`. `p2p/peer.go` reads the node id with a concrete
type assert on `*SecretConnection`. The privval socket uses the same
function (`privval/socket_listeners.go`, `privval/socket_dialers.go`).

ADR 0004 left this path classical on purpose. A recorded X25519
handshake can be decrypted later by someone who can break that curve.
Votes and transactions are already on the hybrid signature. The
transport is not.

`github.com/fluentum-chain/hybrid-pq` at `main` on 16 December 2026
contains `sig` and no `kem` package. Its README lists `kem` as planned.
This ADR does not change that repository. Go 1.26.12, the toolchain in
the Makefile, provides `crypto/mlkem` (FIPS 203). ML-KEM-768 is the
parameter set that package recommends. Its encapsulation key is 1184
bytes, its ciphertext is 1088 bytes, and its shared secret is 32 bytes.

The fork trees under `build/forks/` are checksum-locked.
`scripts/prepare-hybrid-fork.py` rebuilds them from CometBFT v0.40.0
and applies only the hybrid consensus-key patch. A handshake edit that
lives only in the fork tree would be deleted by a regenerate, and a
pull request that touches the fork fails the locked-path check unless
`fluentum-chain` authors it.

## Decision

### What this handshake is for

The handshake provides confidentiality of the P2P and privval byte
stream against an observer who records it and later breaks X25519, as
long as ML-KEM-768 still holds, and against an observer who breaks
ML-KEM-768, as long as X25519 still holds. The record keys are derived
from both.

It does not make the node identity post-quantum. The node key stays
Ed25519. That is the same identity the live handshake uses. A signature
that is valid under only one assumption is not the goal of this ADR.
Replacing the node key would change node ids and is a separate design.

### Threat model

Considered:

- A network observer who stores handshake and record bytes and attacks
  X25519 later.
- An active attacker who rewrites handshake messages, including
  dropping one of the two ML-KEM directions or splicing a ciphertext
  from another session.
- A peer that presents a consensus key, a secp256k1 key, or any other
  non-Ed25519 public key as its node identity.
- A downgrade in which a hybrid speaker is pushed into the classical
  32-byte ephemeral-key exchange.

Not claimed:

- Post-quantum authentication of the node id. An attacker who can forge
  Ed25519 can impersonate a node to a peer that accepts that node id.
  The transport's existing check, `PubKeyToID(RemotePubKey())` against
  the dialed id, stays the check that stops a stranger. This package
  does not know which id was dialed.
- A proof that the HKDF combiner is robust in the sense of a named
  reduction. The construction is the fixed-length concatenation used
  by hybrid key schedules: 32-byte X25519 secret, then 32-byte ML-KEM
  secret toward the upper peer, then 32-byte ML-KEM secret toward the
  lower peer.
- Constant-time behavior beyond what `crypto/ecdh`, `crypto/mlkem`, and
  ChaCha20-Poly1305 already implement. No timing measurement is reported.
- Protection of a node that accepts every authenticated peer. Inbound
  peers are authenticated as whoever's node key they sign with, as
  today.

### Key agreement

Both peers are equal. There is no client role.

1. Each side generates an X25519 ephemeral key (`crypto/ecdh`) and an
   ML-KEM-768 decapsulation key (`crypto/mlkem`).
2. They exchange a fixed-size offer: magic `FHS1`, the 32-byte X25519
   public key, and the 1184-byte encapsulation key. The length prefix
   is a 4-byte big-endian integer. The classical handshake's protobuf
   `BytesValue` is not this encoding.
3. X25519 is computed with `crypto/ecdh`. A public key the curve
   rejects, including a low-order point, aborts the handshake.
4. Each side encapsulates to the peer's ML-KEM encapsulation key and
   sends magic `FHC1` plus the 1088-byte ciphertext.
5. Each side decapsulates the ciphertext it received.

`crypto/mlkem` follows FIPS 203 implicit rejection: a ciphertext of the
right length that does not match returns a pseudorandom shared secret
and a nil error. That secret will not match the sender. The record
keys then differ. A wrong length is an error. Neither result selects
X25519-only keys.

The two peers are ordered by their X25519 ephemeral public keys, the
same byte order the classical handshake uses to decide send and recv.
The encapsulation toward the lexicographically upper key is one secret.
The encapsulation toward the lower key is the other. Both directions
are required so that one side cannot skip its post-quantum contribution.

X-Wing is not the handshake. X-Wing is an unauthenticated KEM: one
encapsulation key, one ciphertext, no node identity. Dropping the
Ed25519 node signature in order to use that KEM would weaken
authentication. The two shared secrets are combined inside the
authenticated handshake instead.

### Transcript binding

The transcript is SHA-256 with a length-prefixed label on every field.
The domain separator is the string
`fluentum-hybrid-secret-connection-v1`. It is not the Merlin label
`TENDERMINT_SECRET_CONNECTION_TRANSCRIPT_HASH`, so a classical
transcript is not a challenge for this handshake.

Public fields, in order, after the peers have been sorted by X25519
public key:

- `lower-x25519`, `upper-x25519`
- `lower-mlkem-ek`, `upper-mlkem-ek`
- `ciphertext-to-upper`, `ciphertext-to-lower`

The running hash of those fields is the HKDF salt. The HKDF input is
`x25519-secret || mlkem-secret-to-upper || mlkem-secret-to-lower`.
The info string is `fluentum-hybrid-secret-connection-v1/keys`. The
first 32 bytes of HKDF-SHA-256 output are the key on which the lower
peer receives. The next 32 bytes are the key on which the lower peer
sends. ChaCha20-Poly1305 record framing matches SecretConnection
(1024-byte chunks, 4-byte little-endian length, 12-byte nonce with the
counter in the last 8 bytes) so a later wiring can leave MConnection
alone.

The signed challenge continues the same transcript with `x25519-dh`,
`mlkem-ss-to-upper`, and `mlkem-ss-to-lower`. The Ed25519 node key
signs those 32 bytes. The signature and the public key travel inside
the encrypted records, as `tendermint.p2p.AuthSigMessage`. The peer's
signature is checked against the local challenge. A changed public
message changes the salt, the record keys, and the challenge.

### Node identity

The local key is accepted only when `Type()` is `ed25519` and the
public key is 32 bytes. That is the CometBFT node key. The hybrid
consensus key (`hybrid_ed25519_ml_dsa_65`) is rejected before any
handshake byte is sent. secp256k1 is rejected the same way.

The remote key is decoded with `PubKeyFromProto` and accepted only when
its type is `ed25519`, the public key is 32 bytes, the signature is 64
bytes, and `VerifySignature` accepts the challenge. Every other failure
of that check is `ErrPeerIdentity`. The handshake does not try another
key type.

`RemotePubKey` returns that key. Comparing it to the dialed node id
remains the caller's job, as the comment on `SecretConnection` already
says.

### Where the code lives

`p2p/hybridconn` implements the handshake and the record layer. Tests
cover a completed exchange, rejection of the hybrid consensus key and
of secp256k1, a corrupted node signature, a remote secp256k1
authentication message, a 32-byte classical offer, a low-order X25519
public key, an encapsulation key `crypto/mlkem` rejects, a flipped
ciphertext byte, and the transcript vector. A test fails if the live
transport, peer type assert, or privval socket starts importing this
package.

Nothing under `cmd/`, `app/`, or `build/forks/` calls `Handshake`.

### Why a live rollout is a later change

A hybrid process and a classical process do not complete a handshake.
The offer sizes differ, and this code has no fallback. Turning it on
for one validator, one sentry, or the privval signer alone partitions
that process from the peers that are still on `MakeSecretConnection`.

Wiring it in also edits the checksum-locked fork:

- `upgradeSecretConn` in `p2p/transport.go`
- `peerConn.ID` in `p2p/peer.go`, which panics unless the connection is
  `*SecretConnection`
- both privval socket call sites, which must move with the node or the
  signer stops speaking to it

Those edits are one patch, deployed when every node and every signer
that dials those nodes is on that patch. A mixed fleet is not an
upgrade path. Negotiation that falls back to X25519 would give the
downgrade attacker the classical handshake this design refuses.

This pull request does not deploy, restart a validator, or change the
running testnet. The classical handshake stays the one the binary runs.

## Consequences

- Review of the handshake can proceed without a network flag day.
- A later wiring patch is a coordinated release. It updates the fork,
  the prepare script's patch list or a reviewed exception, and the
  privval callers together. It does not add a classical fallback.
- `hybrid-pq/kem` is still absent. If that package is added later, it
  can wrap this construction. The node does not wait on it, and it does
  not import a second ML-KEM.
- Node ids stay the hash of the Ed25519 node key. Post-quantum node
  identity is not this ADR.
- The transcript vector in `p2p/hybridconn` is the frozen encoding.
  Changing a label or the secret order is a new protocol string, not a
  silent edit.
