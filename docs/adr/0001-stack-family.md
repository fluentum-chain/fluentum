# ADR 0001: Stack family

- Status: accepted
- Date: 2026-12-03

## Context

Fluentum is restarting as a Cosmos SDK application on stock CometBFT. The
Cosmos project publishes release families of versions that are tested
together. Phase 0 has to pin one family before any application code is
written, and it has to avoid retracted tags.

## What was checked

Checked on 3 December 2026 (UTC), before this module was written.

| Source | What it said |
| --- | --- |
| `https://proxy.golang.org/github.com/cosmos/cosmos-sdk/@latest` | `v0.55.1`, published 2026-11-14, commit `bb3fb62963674e6c423e33fcec7029b79f182982` |
| `go.mod` of `github.com/cosmos/cosmos-sdk` `v0.55.1` | `go 1.26.11`. Requires `github.com/cometbft/cometbft v0.40.0`. Retracts `v0.55.0` and `[v0.54.0, v0.54.4]` |
| GitHub release `cosmos/cosmos-sdk` `v0.55.1` | Same retraction notice. First usable v0.55 patch. Go 1.26.11 |
| `https://docs.cosmos.network/sdk/latest/release-family` | Family 2026.1 is SDK 0.55.x, CometBFT 0.40.x, Cosmos EVM 0.7.x. States that CometBFT v1.x is not supported and was retracted |
| `https://docs.cosmos.network/sdk/latest/upgrade/v0.55` | v0.55 requires CometBFT v0.40.0. Repeats the retraction of v0.55.0 and v0.54.0 through v0.54.4 |
| `https://proxy.golang.org/github.com/cometbft/cometbft/@v/list` | The only 0.40 tag is `v0.40.0` (2026-07-27). The highest tag is `v1.0.1` |
| `go.mod` of CometBFT `v0.40.0` and `v1.0.1` | Neither file contains a `retract` directive for the v1 line. The release-families page is the statement that v1 is unsupported. This module does not use v1 |
| `https://proxy.golang.org/github.com/cosmos/evm/@latest` | `v0.7.4` (2026-11-02). Its `go.mod` requires `github.com/cosmos/cosmos-sdk v0.54.3` and `github.com/cometbft/cometbft v0.39.3`. `v0.54.3` is inside the retracted range |
| `https://go.dev/dl/go1.26.11.linux-amd64.tar.gz` | The archive exists (HTTP redirect to `dl.google.com`) |

No later v0.55 patch was present on the module proxy. `v0.55.1` is the latest non-retracted v0.55 release.

## Decision

- Release family 2026.1.
- Cosmos SDK `v0.55.1`.
- CometBFT `v0.40.0`, the version required by that SDK tag, and the only published v0.40 tag.
- Go `1.26.11`, the version in the SDK `go.mod`.
- Cosmos EVM is not a dependency. `v0.7.4` does not match this SDK line. It stays out until a release that requires SDK `v0.55.1` exists, and until that work is explicitly started.
- The application is wired by hand, following the SDK `simapp` keeper layout. A scaffold generator is not used.

Block-STM and optimistic execution are left at the SDK default of off. This ADR does not claim any performance property.

## Consequences

- `go.mod` requires `github.com/cosmos/cosmos-sdk v0.55.1` and `github.com/cometbft/cometbft v0.40.0`.
- Several `x/` packages live in that SDK tag, but older nested modules with the same paths are still on the module proxy. `go.mod` replaces those paths with `github.com/cosmos/cosmos-sdk v0.55.1` so the build does not select them. `store/v2` stays the separate module `v2.0.0` required by the SDK.
- The Makefile sets `GOTOOLCHAIN=go1.26.11`.
- A later patch in the v0.55 or v0.40 line replaces these pins only after the same sources are read again, including the retraction list.
- CometBFT v1.x is not a candidate, including if `go get` would otherwise select it as `@latest`.
