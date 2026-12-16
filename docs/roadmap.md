# Later work

## Post-quantum connection handshake

ADR 0005 specifies a hybrid ML-KEM-768 and X25519 handshake. The
implementation is `p2p/hybridconn`. It is not called by the live
transport. CometBFT still authenticates the peer connection with
X25519 and an Ed25519 node key (`p2p/conn/secret_connection.go`).
Wiring the new handshake into that path is a later coordinated change:
the fork is checksum-locked, `peer.go` type-asserts `*SecretConnection`,
and a hybrid node does not complete a handshake with a classical node.
There is no downgrade to the classical exchange.

Votes and transactions stay on the hybrid signature scheme.

## Pure post-quantum signatures

The account and consensus scheme is ML-DSA-65 together with Ed25519.
A later stage can move to a pure post-quantum signature, under a new
scheme id. The pure ML-DSA-65 and secp256k1 key types stay in the
linked libraries until that stage chooses what to do with them.
