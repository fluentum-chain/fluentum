# Phase 0 report

Branch: `restart/phase0`
Head: `f6cb8c7b44de0686ecbe2e71e81e4fa186058e10`
Base: `main` at `1a926a7905fedb1dd568bdedbe7bf476ae0d125a`
No pull request. `main` was not changed.

## Commits

| SHA | Subject |
| --- | --- |
| `96cf8b21b4c7b7bbfaa402e77d03f00e9c34ae0e` | Remove the legacy prototype tree. |
| `8760dc93d937496db35875c18d660883bba82dc4` | Add the Phase 0 application skeleton. |
| `f6cb8c7b44de0686ecbe2e71e81e4fa186058e10` | Record the Phase 0 CI evidence. |

## Pinned versions

Checked 3 December 2026. Recorded in `docs/adr/0001-stack-family.md`.

| Component | Pin | Checked at |
| --- | --- | --- |
| Cosmos SDK | v0.55.1 | `proxy.golang.org` `@latest`; `go.mod` retracts v0.55.0 and v0.54.0–v0.54.4; GitHub release 14 Nov 2026 |
| CometBFT | v0.40.0 | Required by that SDK `go.mod`. Only v0.40 tag on the proxy. v1.0.1 is the highest tag and is not used. Release-families page says v1.x is unsupported |
| Go | 1.26.11 | `go` line in the SDK `go.mod` |
| Cosmos EVM | not imported | v0.7.4 still requires SDK v0.54.3 (retracted) and CometBFT v0.39.3 |

`github.com/gorilla/websocket` is `v1.5.4-0.20240701034025-d67f41855da4` (no newer tag; v1.5.3 is GO-2026-6278). Tools: golangci-lint v2.15.0, govulncheck v1.10.0, buf v1.75.0, go-licenses v2.0.1, gitleaks v8.30.1 release binary.

## Done

- Old tree deleted on this branch in a normal commit. `LICENSE` and `flumx-logo.png` kept. History not rewritten.
- `fluentumd` builds (`make build`). Standard modules are wired. `make localnet` is a stub and exits non-zero.
- README, `SECURITY.md`, `CONTRIBUTING.md`, `CODEOWNERS`, ADRs (stack, naming, no plugins), threat model, secrets policy.
- CI workflow on push to this branch: build, test `-race`, golangci-lint with gosec, govulncheck source and release-binary mode, gitleaks plus an outside-the-tree fixture, `buf lint`, licence check, Dependabot. `buf breaking` is a no-op until a baseline exists (`docs/ci.md`).
- Working tree about 372 KB. Fresh clone including history about 203 MB. No tracked binaries. No `vendor/`.
- govulncheck: one reachable finding, `GO-2026-5932` (`golang.org/x/crypto/openpgp`, no fix), written up in `docs/vuln-exceptions.md` with review date 2027-03-03.

## Still missing from section 6.1

- Tag `legacy/prototype-2026-12` on `1a926a7905fedb1dd568bdedbe7bf476ae0d125a`. Owner step.
- Branch protection and required checks. Owner step. `CODEOWNERS` does not enforce review until then.
- GitHub private vulnerability reporting is not enabled. `SECURITY.md` says how to report until it is. Owner step.
- `init`, `start`, and gentx are not acceptance-tested. `make localnet` does not start a node. That is Phase 1.
- Actions policy for fork pull requests was not changed.

## CI status at pause

Skeleton commit `8760dc93d` run succeeded:
https://github.com/fluentum-chain/fluentum/actions/runs/47050071725

Evidence commit `f6cb8c7b4` run `47050873250` was still in progress when this note was written. It was not waited on.
https://github.com/fluentum-chain/fluentum/actions/runs/47050873250
