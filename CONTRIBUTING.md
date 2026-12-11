# Contributing

This branch is the Phase 1 binary and local devnet, plus the docs for the
live `fluentum-testnet-1` validators. Changes should keep the repository
buildable, the documentation accurate, and secrets out of git.

## Build and test

Go 1.26.12 is selected by the Makefile.

```bash
make build
make test
make lint
make vuln
make proto
make secrets
make licence
```

`make localnet` builds the binary and runs `scripts/devnet.sh prove`. It
creates homes under `build/devnet/`, which is gitignored. Do not commit
those homes, and do not print mnemonics or `priv_validator_key.json`.

`make release` writes `build/release/fluentumd-linux-amd64` and
`build/release/checksums.txt`. Those files are gitignored.

## Review

`.github/CODEOWNERS` names `@fluentum-chain` as the code owner and approver.
Bots push as `kellyadamtan`. Branch protection is being applied by the
owner. See `docs/owner-steps.md`.

Before a change is described as working in `README.md`, the matching check
has to pass on this branch. The README does not carry a throughput or
latency figure.

## Code

- Prefer a stock SDK module over new code.
- Do not import `plugin` or call `plugin.Open`. See `docs/adr/0003-no-plugin-loading.md`.
- Do not add a `Verify*` function that returns a constant. The test in
  `internal/security/verifyconst` fails when one appears.
- State transitions must not depend on map iteration order, floating-point
  arithmetic, the wall clock, or a network call. The store list in
  `app/app.go` is sorted for that reason.
- Default listeners stay on `127.0.0.1`.

## Secrets

Read `docs/secrets-policy.md`. Do not commit keys, mnemonics, or tokens.
`make install-hooks` installs the optional gitleaks pre-commit hook.

## Protobuf

`buf lint` runs in CI. `buf breaking` does not, until a baseline exists.
The reason is in `docs/ci.md`.
