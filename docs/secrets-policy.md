# Repository secrets policy

## Rules

1. No key, mnemonic, node key, token, password, or API secret is committed.
   This includes test fixtures. A scan fixture is created in a temporary
   directory at run time and deleted before the job exits.
2. Local, testnet, and any later network use different keys. Local test
   keys, when a later phase generates them, are created by the script that
   needs them and are not stored in git.
3. CI does not receive a secret in Phase 0. The workflows only read the
   repository. A future job that needs a credential uses the CI provider's
   secret store, scoped to that job, and does not print it.
4. Keys found in git history from before this restart are compromised. Do
   not reuse them. Do not copy them into a new file to "clean them up" in a
   commit; that writes them into a new commit as well.

## Scanning

CI runs gitleaks v8.30.1 with `--no-git`. That release is the latest on
GitHub and on the module proxy on 3 December 2026. The module does not
compile with Go 1.26.11, so the Makefile uses the published linux/amd64
binary and checks its SHA-256. The checksum is in the Makefile and in
`docs/ci.md`.

`--no-git` scans the current tree. It does not scan history. A full-history
scan fails on the retained history, which still holds the compromised keys
described in `SECURITY.md`. Rewriting that history is out of scope for this
branch. The current tree must be clean.

The job then writes a dummy Slack bot-token pattern into a temporary
directory outside the repository, asserts that gitleaks reports it, and
deletes the directory. The dummy value is assembled at run time so the
script itself does not contain the contiguous pattern. The script is
`scripts/gitleaks-fixture.sh`. The documented AWS example key is not used:
gitleaks v8.30.1 does not report it.

`make install-hooks` points this clone at `scripts/hooks/pre-commit`, which
runs the same working-tree scan when gitleaks is installed. The hook is
optional. CI is the check that runs on every push to this branch.

## On a finding

Do not push a commit that gitleaks reports. If a secret reaches the public
repository, treat it as compromised, rotate it, and remove it from the
current tree in a new commit. Do not force-push or rewrite published history
as part of that cleanup unless the repository owner decides to do so.
