# Later work

## Post-quantum connection handshake

ADR 0005 specifies the hybrid ML-KEM-768 and X25519 handshake.
ADR 0006 adds `[p2p] handshake`. The default is `classical`, so an
upgraded binary does not change the live handshake until the config
says `hybrid-preferred` or `hybrid-required`. Preferred still connects
to a classical peer. Required refuses one. The node id stays the
Ed25519 node key. The rollout order is `docs/p2p-handshake-rollout.md`.

Votes and transactions stay on the hybrid signature scheme.

## Pure post-quantum signatures

The account and consensus scheme is ML-DSA-65 together with Ed25519.
A later stage can move to a pure post-quantum signature, under a new
scheme id. The pure ML-DSA-65 and secp256k1 key types stay in the
linked libraries until that stage chooses what to do with them.
