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
  files, not the module cache.

## Mode

`scripts/signing-guard-mode.txt` holds one word: `report` or `enforce`.

The file is `report` until the hybrid implementation lands. In report mode
the script prints every finding and exits 0. In enforce mode any finding
outside the allowlist fails the build.

TODO(hybrid): switch the mode file to `enforce` when `crypto/hybrid`
exists as code and classical-only signers must fail CI.
