# Post-quantum test vectors

`hybrid-ed25519-ml-dsa-65.json` holds public keys and signatures for the
hybrid scheme. It does not hold private keys. Each vector is reproduced
from a public label, as `crypto/hybrid` checks.

The directory is locked. A pull request that edits or deletes files here
must come from a code owner and carry the `locked-tests-ok` label or a
code-owner approval. See `docs/CHECKS.md`.
