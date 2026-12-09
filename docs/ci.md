# Continuous integration

Workflow: `.github/workflows/ci.yml`. It runs on a push to
`stage2/ci-guardrails`, `stage2/hybrid-signing`, or `main`, and on a pull
request into `main`. The pull request types are `opened`, `synchronize`,
`reopened`, and `ready_for_review`. The trigger is `pull_request`, not
`pull_request_target`. Branch protection is being applied by the owner;
see `docs/owner-steps.md`. What each job means is in `docs/CHECKS.md`.

| Job name | Command | Pass condition |
| --- | --- | --- |
| Build | `make build`, then `fluentumd version`, then `scripts/ci/restart_query.sh` | The binary is produced, a balance query succeeds, and the same query succeeds after the node is stopped and started again |
| Vet | `make vet` | `go vet ./...` passes |
| Test | `make test` | `go test -race -count=1 ./...` passes |
| Lint | `make lint` | `golangci-lint` v2.15.0, with `gosec`, reports nothing |
| Vulnerability scan | `make vuln` | `govulncheck` source mode reports no reachable vulnerability outside `docs/vuln-exceptions.md`. `GO-2026-5932` is printed; it is not hidden |
| Release | `make release`, then `make vuln-binary` | Two release builds are byte-identical, checksums are written, and the binary scan matches the same exception list |
| Secrets | `make secrets` | The working tree is clean and a planted fixture outside the tree is detected |
| Semgrep | Semgrep 1.188.0 | `p/golang` and `semgrep/fluentum.yml` report no errors |
| Workflow safety | `make workflow-safety` and `make guards` | No `pull_request_target` or `workflow_run`, no secrets context or job `secrets` key on untrusted pull-request events, and the guard unit tests pass |
| Signing guard | `make signing-guard` | Mode is `enforce`. A classical-only match outside `crypto/hybrid/` fails the job |
| Fuzz smoke | `make fuzz-smoke` | Each `Fuzz*` target under `crypto/` or `consensus/` runs for 10 seconds |
| Locked tests | `scripts/ci/locked_tests.py` | On a push, the job passes. On a pull request, a locked path change passes without a review only when `fluentum-chain` authored a GitHub-verified head commit and sent the event. Otherwise that account must approve the current head SHA |
| Outside contributor | `scripts/ci/outside_contributor.py` | Outside pull requests that change production Go also change a test. Docs-only pull requests pass |
| Crypto review flag | `scripts/ci/crypto_review.py` | Prints whether a human review is indicated. Does not fail the build |
| Proto | `make proto` | `buf` v1.75.0 `buf lint` passes |
| Licence | `make licence` | `LICENSE` is Apache-2.0 and `go-licenses` accepts the `fluentumd` dependency set |

## buf breaking

`buf breaking` compares protobuf files with a previous baseline. This branch
has no release tag and no published protobuf image, so there is nothing to
compare. The proto job prints that fact and exits successfully. It does not
pretend to have run a comparison.

When a baseline exists, the job should run:

```bash
buf breaking --against <baseline>
```

The baseline should be the previous release tag, or a `buf` image committed
for that purpose. Until then, `buf lint` is the protobuf check.

## Tool versions

Pinned in `tools/go.mod` on 3 December 2026, from each module's `@latest`
and the matching GitHub release:

| Tool | Version |
| --- | --- |
| golangci-lint | v2.15.0 |
| govulncheck (`golang.org/x/vuln`) | v1.10.0 |
| buf | v1.75.0 |
| gitleaks | v8.30.1 release binary, SHA-256 `551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb` |
| go-licenses | v2.0.1 |
| Semgrep | 1.188.0, installed with `pip install semgrep==1.188.0`. Released 2 December 2026 |

gitleaks v8.30.1 is the latest release as of 3 December 2026. Its Go module
does not compile with Go 1.26.11 (a dependency API mismatch). The Makefile
downloads the published linux/amd64 archive and checks the SHA-256 above.
The other tools are compiled from the `tools` module.

Dependabot (`.github/dependabot.yml`) opens weekly update requests for the
root module, the tools module, and GitHub Actions. Those requests are not
merged by this branch.
