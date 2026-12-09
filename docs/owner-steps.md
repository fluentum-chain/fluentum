# Owner steps

These are GitHub settings. This branch does not change them. Branch
protection is being applied by the owner, `fluentum-chain`.

`@fluentum-chain` in `.github/CODEOWNERS` is the code owner and the approver
for locked paths. Bots push as `kellyadamtan`. That login is not a code
owner. A locked-path change passes without a review only when
`fluentum-chain` authored a GitHub-verified head commit and is the sender
of the pull request event. Anything else, including an unverified owner
commit, fails unless `fluentum-chain` has approved the current head commit.

The workflow runs on a push to `main` and to `stage2/ci-guardrails`, and on
pull requests.

## Branch protection on main

Repository → Settings → Branches → Add branch protection rule (or edit the
rule) for `main`.

- Require a pull request before merging.
- Require at least one approval.
- Require review from Code Owners.
- Require status checks to pass before merging.
- Require branches to be up to date before merging.
- Do not allow force pushes.
- Do not allow deletions.
- Do not allow bypassing the settings above.

Required status checks, using these names exactly:

- Build
- Vet
- Lint
- Test
- Secrets
- Vulnerability scan
- Semgrep
- Workflow safety
- Signing guard
- Fuzz smoke
- Locked tests
- Outside contributor
- Crypto review flag
- Proto
- Licence
- Release

`Crypto review flag` and `Signing guard` pass while they are in flag or
report mode. They still belong on the required list so a script failure
blocks the merge. The human review itself is the code-owner requirement
above, not a failing job.

## Actions

Settings → Actions → General.

- Fork pull request workflows from outside collaborators: require approval
  for all outside collaborators.
- Workflow permissions: read repository contents.
- Do not add a `pull_request_target` or `workflow_run` workflow. The
  `Workflow safety` job fails the build if one appears.
- Do not add repository secrets or deploy keys to a workflow that runs on
  `pull_request`.

## Still open from the restart

- Tag `legacy/prototype-2026-12` on `1a926a7905fedb1dd568bdedbe7bf476ae0d125a`.
- Turn on private vulnerability reporting. Until then, `SECURITY.md` is the
  reporting route. Do not ask for a public issue that contains exploit detail.
- Do not rewrite history to remove old keys. They stay compromised.

Checks that were reviewed and not built yet are listed in
`docs/ci-followups.md`.

## Not an owner setting

Switching the signing guard from `report` to `enforce` is a code change in
`scripts/signing-guard-mode.txt`, after hybrid signing lands. See
`docs/signing-guard.md`.
