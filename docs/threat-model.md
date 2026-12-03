# Threat model (draft)

Date: 2026-12-03. This is a one-page draft for the Phase 0 skeleton. There is
no running chain, no public testnet, and no audit.

## What exists today

A public Git repository and a `fluentumd` binary that builds from source.
The binary wires stock Cosmos SDK modules. `init` and `start` are present
as SDK commands and have not been acceptance-tested. No node is deployed.
No cloud server is part of this phase.

Git history from before this restart is still in the clone. Keys that were
committed in that history are compromised and must not be used. They are
not in the current tree.

## Assets

| Asset | State in Phase 0 |
| --- | --- |
| Validator and account keys | Not created by this branch. Old keys in git history are dead |
| Testnet tokens | None. No chain is running. Tokens have no value when a testnet exists later |
| Source and release binary | Public. The supply chain is the Go module proxy plus CI |
| Operator configuration | Not published. Defaults bind RPC, P2P, gRPC, pprof, and Prometheus to 127.0.0.1. REST is disabled |

## Adversaries considered

- A reader of the public repository, looking for keys or for a claim that is not true.
- A dependency that is retracted, vulnerable, or not the version the SDK was tested with.
- A process that loads code which was not in the reviewed binary.
- A node started from the default config and reachable on a public interface.

Not in scope yet: a public RPC, a faucet, a remote signer, an external
validator set, and any system that holds value. Those need a new draft of
this document before they exist.

## Controls in this phase

- The current tree is scanned by gitleaks in CI. History is not scanned,
  because it is retained on purpose and is already known to contain
  compromised keys. See `docs/secrets-policy.md`.
- `govulncheck` runs on source and on the release binary.
- `golangci-lint` runs with `gosec`.
- Listeners in the default config use `127.0.0.1`. REST is disabled.
- The process does not load plugins (ADR 0003).
- A test fails if a `Verify*` function returns a constant without doing work.
- Release builds use `-trimpath`, `-buildvcs=false`, and an empty build id,
  and the Makefile compares two builds before it writes checksums.

## Residual risk

The binary has not been run as a chain. A vulnerability in the SDK or
CometBFT is inherited. Private vulnerability reporting is not enabled on
the GitHub repository yet; see `SECURITY.md` and `docs/owner-steps.md`.
