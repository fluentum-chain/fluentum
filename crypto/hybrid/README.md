# Hybrid signatures

This package path is the allowlisted place for hybrid ML-DSA and Ed25519
signing. The implementation is not in this branch.

`scripts/signing-allowlist.txt` allows classical signature API names under
`crypto/hybrid/` only. Other first-party packages must not wire consensus
or transaction signing to a classical-only scheme. See
`docs/signing-guard.md`.
