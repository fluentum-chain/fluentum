# Phase 0 report

Date: 3 December 2026.

Branch: `restart/phase0`
Head at the skeleton commit: `8760dc93d937496db35875c18d660883bba82dc4`
Base: `main` at `1a926a7905fedb1dd568bdedbe7bf476ae0d125a`
No pull request was opened. `main` was not updated.

## Commits

| SHA | Subject |
| --- | --- |
| `96cf8b21b4c7b7bbfaa402e77d03f00e9c34ae0e` | Remove the legacy prototype tree. |
| `8760dc93d937496db35875c18d660883bba82dc4` | Add the Phase 0 application skeleton. |

This file and `ci-evidence.txt` are a later commit on the same branch.

## What changed

The previous tree was deleted in a normal commit. History was not rewritten.
`LICENSE` (Apache-2.0) and `flumx-logo.png` were kept. The logo file is one
byte and is not a PNG.

Diff against `main`: 14,236 files changed, 4,674 insertions, 4,527,012 deletions.

Removed with the old tree: `vendor/`, committed binaries, the in-tree
consensus and networking packages, contracts, wallets, genesis files, and
the old deploy scripts. There is no `vendor/` directory on this branch.

Added: `fluentumd` (`cmd/fluentumd`, `app`), `docs/adr` (stack family,
naming, no plugin loading), threat model, secrets policy, `SECURITY.md`,
`CONTRIBUTING.md`, `CODEOWNERS`, Makefile targets, `tools/` module, buf
config, and `.github/workflows/ci.yml` plus Dependabot.

## Pinned versions

Checked on 3 December 2026 before the module was written. Detail is in
`docs/adr/0001-stack-family.md`.

| Component | Pin | Where it was checked |
| --- | --- | --- |
| Cosmos SDK | v0.55.1 | `proxy.golang.org` `@latest`; `go.mod` retracts v0.55.0 and v0.54.0–v0.54.4; GitHub release notes 14 Nov 2026 |
| CometBFT | v0.40.0 | Required by the SDK `go.mod`. Only v0.40 tag on the module proxy. v1.0.1 is the highest tag and is not used. The release-families page says v1.x is unsupported |
| Go | 1.26.11 | `go` line in the SDK `go.mod`. The linux/amd64 tarball is published |
| Cosmos EVM | not a dependency | Latest v0.7.4 still requires SDK v0.54.3 and CometBFT v0.39.3. v0.54.3 is retracted |

`github.com/gorilla/websocket` is required at
`v1.5.4-0.20240701034025-d67f41855da4` because v1.5.3 is `GO-2026-6278`
and there is no newer tag. See `docs/vuln-exceptions.md`.

Tools, from each module's latest release on 3 December 2026: golangci-lint
v2.15.0, govulncheck v1.10.0 (`golang.org/x/vuln`), buf v1.75.0,
go-licenses v2.0.1, gitleaks v8.30.1 (release binary; the module does not
compile with Go 1.26.11). SHA-256 of the gitleaks archive:
`551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb`.

## CI

Run on `8760dc93d937496db35875c18d660883bba82dc4`, conclusion success:

https://github.com/fluentum-chain/fluentum/actions/runs/47050071725

| Job | Result | URL |
| --- | --- | --- |
| build | success | https://github.com/fluentum-chain/fluentum/actions/runs/47050071725/job/144059495208 |
| test | success | https://github.com/fluentum-chain/fluentum/actions/runs/47050071725/job/144059495074 |
| lint | success | https://github.com/fluentum-chain/fluentum/actions/runs/47050071725/job/144059495171 |
| vuln | success | https://github.com/fluentum-chain/fluentum/actions/runs/47050071725/job/144059495141 |
| release | success | https://github.com/fluentum-chain/fluentum/actions/runs/47050071725/job/144059495098 |
| secrets | success | https://github.com/fluentum-chain/fluentum/actions/runs/47050071725/job/144059495154 |
| proto | success | https://github.com/fluentum-chain/fluentum/actions/runs/47050071725/job/144059494830 |
| licence | success | https://github.com/fluentum-chain/fluentum/actions/runs/47050071725/job/144059495411 |

`buf breaking` is a no-op. There is no protobuf baseline. The proto job
prints that and exits 0. See `docs/ci.md`.

## govulncheck

Source mode and binary mode each report one reachable finding:

`GO-2026-5932` in `golang.org/x/crypto/openpgp@v0.1.0-deprecated`.
No fixed version. It is reached through Cosmos SDK v0.55.1. Fluentum does
not call it. Review date: 2027-03-03. Recorded in
`docs/vuln-exceptions.md`.

`GO-2026-6278` (gorilla/websocket) was reachable at v1.5.3 and is not
reported after the pin above. Three other database entries are in required
modules and are not reachable.

## Sizes

Fresh clone of `restart/phase0` from GitHub, measured before `make build`:

| Tree | Bytes |
| --- | --- |
| Working tree, excluding `.git` and `build/` | 372,230 |
| `.git` | 212,107,255 |
| Clone total | 212,479,485 |

No binary is tracked. `build/` is gitignored. The working tree is under
20 MB. The clone is larger because git history still holds the old tree.

A fresh clone built with `make build` and no `vendor/` directory.
`./build/fluentumd version` printed `phase0`.

## What the README claims

The README says the binary builds, the listed make targets run, `init`
wrote one local home directory, and `start` was not run. It states no
throughput or latency figure. It does not say the chain is running.

## Owner steps

Not done here. Listed in `docs/owner-steps.md`.

1. Tag `legacy/prototype-2026-12` on `1a926a7905fedb1dd568bdedbe7bf476ae0d125a`.
2. Branch protection and required checks. `CODEOWNERS` names `@kellyadamtan` and does not enforce review until that setting exists.
3. Enable GitHub private vulnerability reporting. Until then, `SECURITY.md` tells reporters to contact that maintainer privately and not to file a public issue with exploit detail.
4. Confirm Actions is allowed to run on this branch and decide the policy for fork pull requests.
5. Do not treat this branch as a history rewrite. Old keys remain in history and are compromised.
