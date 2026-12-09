# Post-quantum test vectors

`hybrid-ed25519-ml-dsa-65.json` holds public keys and signatures for the
hybrid scheme. It does not hold private keys. Each vector is reproduced
from a public label, as `crypto/hybrid` checks.

`ml-dsa-65-acvp-keygen.json` holds three NIST ACVP ML-DSA-65 key
generation cases from the FIPS 204 sample set. `crypto/hybrid` derives
each seed and compares the public and private encodings.

The directory is locked. A pull request that edits or deletes files here
passes when `fluentum-chain` authored the change. Anyone else needs an
approving review from `fluentum-chain` on the current head commit. See
`docs/CHECKS.md`.
