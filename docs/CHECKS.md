# How we'll know it works

These are the checks for this branch. A green run means the script passed.
It does not mean a chain is producing blocks.

## Build, types, and tests

- `Build` compiles `fluentumd`.
- `Vet` runs `go vet` on every package.
- `Lint` runs golangci-lint v2.15.0, including gosec.
- `Test` runs `go test -race`.
- `Guard tests` are the Python unit tests in `scripts/ci/guards_test.py`,
  run inside `Workflow safety`.

## Supply chain

- `Secrets` runs gitleaks v8.30.1 on the working tree and checks that a
  temporary fixture outside the tree is detected.
- `Vulnerability scan` runs govulncheck. `GO-2026-5932` is a documented
  exception in `docs/vuln-exceptions.md`. The job prints that id. It is not
  a silent ignore. A reviewer must sign off before the review date moves.
- `Semgrep` runs Semgrep 1.188.0 with the `p/golang` rules and
  `semgrep/fluentum.yml`.
- `Licence` checks the Apache-2.0 `LICENSE` and dependency licences.
- `Release` builds the linux binary twice, compares the bytes, and runs
  govulncheck on the binary with the same exception list.

## Workflow safety

`Workflow safety` parses each workflow file. It fails if `on` includes
`pull_request_target` or `workflow_run`, in a string, a list, or a mapping,
or if the secrets context is used in a workflow that triggers on
`pull_request`, `pull_request_review`, `pull_request_review_comment`, or
`issue_comment`. Inside `${{ }}`, the token `secrets` counts, including
`secrets.NAME`, `secrets['NAME']`, `secrets["NAME"]`, `toJSON(secrets)`,
`join(secrets.*, ...)`, `format('{0}', secrets.X)`, and `!secrets`. A
job-level `secrets` key, including `secrets: inherit`, fails on those
events too. The job token is read-only. No deploy key is configured.

## Signing

`Signing guard` looks for classical signature APIs in first-party Go, outside
`crypto/hybrid/`. The patterns and the allowlist are files under `scripts/`.
The mode file is `report` until hybrid signing code lands, so findings are
printed and the job still passes. `docs/signing-guard.md` says how to switch
it to `enforce`.

`Fuzz smoke` runs each `Fuzz*` function under `crypto/` or `consensus/`
in its own `go test -fuzz=<Name> -fuzztime=10s` process. There are none yet,
so the job reports that and passes.

## Review gates

`Locked tests` fails a pull request that edits `tests/locked/`,
`testdata/pq-vectors/`, a `*_test.go` file under `consensus/` or `crypto/`,
or anything under `crypto/**/testdata` or `consensus/**/testdata`. A rename
or deletion counts: both the new path and `previous_filename` are checked.
`fluentum-chain` is the trusted owner. The check runs on `opened`,
`reopened`, `synchronize`, and `ready_for_review`. A change passes without
a second approval when `fluentum-chain` is the pull-request author, the
event sender, and the head commit author, the committer is `fluentum-chain`
or GitHub's web-flow account, and `commit.verification.verified` is true.
Anyone else, including `kellyadamtan` (the login bots push as), and any
owner commit that is not verified, fails unless `fluentum-chain` has an
`APPROVED` review on the current head SHA. An approval of an older commit
does not count. A later `DISMISSED` or `CHANGES_REQUESTED` review replaces
an approval. A `COMMENTED` review does not. An empty author or sender
fails. The `locked-tests-ok` label is not a bypass, and the workflow does
not run on `labeled` or `unlabeled`. If the review list cannot be read,
the job fails. If the head commit cannot be read, the change is not treated
as owner-authored. The script reads that through the GitHub API with the
job token. On a branch push there is no pull request, so the job says so
and passes.

`Outside contributor` fails a pull request from a fork, or from someone who
is not an owner, member, or collaborator, when it changes non-test Go and
does not add or modify a `*_test.go` file. A docs-only pull request is exempt.

`Crypto review flag` prints `CRYPTO_REVIEW=required` when a pull request
touches `consensus/`, `crypto/`, `testdata/pq-vectors/`, or a path whose name
contains signing or key material. The job does not fail. Branch protection,
which the owner is applying, is what requires the human review. See
`docs/owner-steps.md`.

`@fluentum-chain` is the code owner and the approver for locked paths. Bots
push as `kellyadamtan`. Branch protection is being applied by the owner.
