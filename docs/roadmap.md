# Later work

## Post-quantum connection handshake

ADR 0005 specifies the hybrid ML-KEM-768 and X25519 handshake.
ADR 0006 adds `[p2p] handshake`. The default is `classical`, so an
upgraded binary does not change the live handshake until the config
says `hybrid-preferred` or `hybrid-required`. Preferred still connects
to a classical peer. Required refuses one. The node id stays the
Ed25519 node key. The rollout order is `docs/p2p-handshake-rollout.md`.

Votes stay on the hybrid signature scheme. Account transactions
accept secp256k1 by default and the hybrid scheme as an opt-in. See
`docs/adr/0007-secp256k1-accounts.md`.

## Pure post-quantum signatures

Consensus signatures are ML-DSA-65 together with Ed25519. Account
signatures are secp256k1 unless the account key was created as hybrid.
A later stage can move to a pure post-quantum signature, under a new
scheme id. That stage is not this one. The node identity is still
Ed25519, and the P2P hybrid handshake is encrypted transport only.
The two-release Step 2 upgrade sequence is in `docs/pq-step2-upgrades.md`.
