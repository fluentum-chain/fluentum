# Later work

These are notes for later stages. Nothing here is implemented.

## Post-quantum connection handshake

CometBFT still authenticates the peer connection with X25519 and an
Ed25519 node key. A later stage can replace that handshake with a
post-quantum key agreement. Votes and transactions stay on the hybrid
scheme until that work has its own review.

## Pure post-quantum signatures

The account and consensus scheme is ML-DSA-65 together with Ed25519.
A later stage can move to a pure post-quantum signature, under a new
scheme id. The pure ML-DSA-65 and secp256k1 key types stay in the
linked libraries until that stage chooses what to do with them.
