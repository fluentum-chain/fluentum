# Classical-only signing guard

`scripts/ci/signing_guard.py` scans first-party Go source for consensus or
transaction signing that is wired to a classical-only scheme outside the
hybrid package.

## What it analyses

- Files ending in `.go`, except `*_test.go`.
- Skipped trees: `.git`, `vendor`, `tools`, `build`, `testdata`.
- Each non-comment line in `scripts/classical-signing-patterns.txt` is a
  Python regular expression, matched against each source line.
- A match whose path is under a prefix in `scripts/signing-allowlist.txt`
  is allowed. The only prefix today is `crypto/hybrid/`.
- Dependencies are not scanned. The check looks at this repository's Go
  files, not the module cache. The Ed25519 and ML-DSA calls for this
  scheme live in `github.com/fluentum-chain/hybrid-pq/sig`. That module
  is outside this scan. `crypto/hybrid/` remains the only allowlisted
  prefix.

## Mode

`scripts/signing-guard-mode.txt` holds one word: `report` or `enforce`.

The mode on this branch is `enforce`. A finding outside
`scripts/signing-allowlist.txt` fails the build. `report` still prints
findings and exits 0; it is not the mode in use.
