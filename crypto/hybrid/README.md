# Hybrid signatures

ML-DSA-65 (FIPS 204) and Ed25519. A signature verifies only when both
halves do. The first four bytes are a version, a scheme id, and flags
that must be zero, so a later scheme can use a new id.

Signing, verification, and parsing are forwarded to
`github.com/fluentum-chain/hybrid-pq/sig` v0.1.0. That module is the
extracted copy of this scheme. Other first-party packages still call
this package.

`scripts/signing-allowlist.txt` allows the Ed25519 API names under
`crypto/hybrid/` only. See `docs/signing-guard.md` and
`docs/adr/0004-hybrid-signing.md`.

Go 1.26.11 has no `crypto/mldsa` package. ML-DSA-65 comes from
`github.com/cloudflare/circl`, which is BSD-3-Clause, through the sig
module. The Ed25519 half uses the standard library.

Published vectors are in `testdata/pq-vectors/`. They do not contain
private keys.
