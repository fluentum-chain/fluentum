# Hybrid signatures

ML-DSA-65 (FIPS 204) and Ed25519. A signature verifies only when both
halves do. The first four bytes are a version, a scheme id, and flags
that must be zero, so a later scheme can use a new id.

`scripts/signing-allowlist.txt` allows the Ed25519 API names under
`crypto/hybrid/` only. Other first-party packages call this package.
See `docs/signing-guard.md` and `docs/adr/0004-hybrid-signing.md`.

Go 1.26.11 has no `crypto/mldsa` package. ML-DSA-65 comes from
`github.com/cloudflare/circl`, which is BSD-3-Clause. The Ed25519 half
uses the standard library.

Published vectors are in `testdata/pq-vectors/`. They do not contain
private keys.
