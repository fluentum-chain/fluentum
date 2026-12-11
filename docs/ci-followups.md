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
   the job runs and are not hash-pinned to a ruleset revision. The scan
   covers `app`, `cmd`, `internal`, `crypto`, and `consensus`, not every Go
   file in the repository.

4. The pull request files API is not checked for the 3000-file cap. A
   truncated list would not fail the job.

5. The govulncheck trace for `GO-2026-5932` is not stored in this repository.
   The exception and the review date 2027-03-03 stay in
   `docs/vuln-exceptions.md`.

6. The fuzz scan reads every `.go` file under `crypto/` and `consensus/`,
   including files that are not tests, and it does not apply build tags.
   It should read only `*_test.go` and respect build tags.

7. `DefaultVerifier` can be replaced for the process, and the private-key
   cache keeps every distinct encoded key it has expanded.

8. The signing guard does not read `tools/`, `build/`, or `testdata/` at
   any depth. The patched CometBFT and SDK trees are committed under
   `build/forks/` and are outside that scan.

9. `validator.pub_key_types` is set in the genesis runbook. Fluentum does
   not add its own check of that list. The SDK message handlers still
   apply the list they are given.

10. Signature gas is the configured Ed25519 verify cost plus the
    configured ML-DSA-65 verify cost. It is not a measured execution cost.
