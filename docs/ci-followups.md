# CI follow-ups

These were called out in review and are not implemented on this branch.

1. The docs-only exemption still treats every file under `docs/` and every
   Markdown file as documentation. A `_test.go` change anywhere in the pull
   request satisfies the outside-contributor rule. It does not have to be in
   the same package, and an empty test file still counts.

2. Secret scanning looks at the current tree and at a temporary fixture
   outside the repository. It does not scan the pull request diff, the
   commits on the branch, or the full git history on a push.

3. Semgrep is installed at 1.188.0. The `p/golang` rules are downloaded when
   the job runs and are not pinned to a ruleset revision. The scan covers
   `app`, `cmd`, `internal`, `crypto`, and `consensus`, not every Go file
   in the repository.

4. A locked-test approval is the reviewer's latest state. It is not checked
   against the pull request head commit, so an approval of an older commit
   still counts. The pull request files API is not checked for the 3000-file
   cap. A truncated list would not fail the job.

5. The govulncheck trace for `GO-2026-5932` is not stored in this repository.
   The exception and the review date 2027-03-03 stay in
   `docs/vuln-exceptions.md`.

6. The fuzz scan reads every `.go` file under `crypto/` and `consensus/`,
   including files that are not tests, and it does not apply build tags.
   It should read only `*_test.go` and respect build tags.
