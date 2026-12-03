# Continuous integration

Workflow: `.github/workflows/ci.yml`. It runs on a push to `restart/phase0`
and on pull requests. Branch protection is not configured in this
repository; see `docs/owner-steps.md`.

| Job | Command | Pass condition |
| --- | --- | --- |
| build | `make build`, then `fluentumd version` | The binary is produced |
| test | `make test` | `go test -race -count=1 ./...` passes |
| lint | `make lint` | `golangci-lint` v2.15.0, with `gosec`, reports nothing |
| vuln | `make vuln` | `govulncheck` source mode reports no reachable vulnerability outside `docs/vuln-exceptions.md` |
| release | `make release`, then `make vuln-binary` | Two release builds are byte-identical, checksums are written, and the binary scan matches the same exception list |
| secrets | `make secrets` | The working tree is clean and a planted fixture outside the tree is detected |
| proto | `make proto` | `buf` v1.75.0 `buf lint` passes |
| licence | `make licence` | `LICENSE` is Apache-2.0 and `go-licenses` accepts the `fluentumd` dependency set |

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

gitleaks v8.30.1 is the latest release as of 3 December 2026. Its Go module
does not compile with Go 1.26.11 (a dependency API mismatch). The Makefile
downloads the published linux/amd64 archive and checks the SHA-256 above.
The other tools are compiled from the `tools` module.

Dependabot (`.github/dependabot.yml`) opens weekly update requests for the
root module, the tools module, and GitHub Actions. Those requests are not
merged by this branch.
