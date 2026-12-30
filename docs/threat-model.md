# Threat model (draft)

Date: 2026-12-03. This is a one-page draft written for the Phase 0
skeleton, before `fluentum-testnet-1` went live. It is outdated on
deployment scope: a private four-validator testnet, a website full node,
and a faucet now exist. A new draft is needed for those. There is still
no public validator RPC, no mainnet, and no audit.

## What exists today

A public Git repository and a `fluentumd` binary that builds from source.
The binary wires stock Cosmos SDK modules. A private four-validator
testnet (`fluentum-testnet-1`) and a website full node now run on Google
Cloud. Validator RPC, REST, and gRPC are not public. See `README.md` and
`docs/gcp-validators.md`. This draft does not yet model the faucet or
the website API.

Git history from before this restart is still in the clone. Keys that were
committed in that history are compromised and must not be used. They are
not in the current tree.

## Assets

| Asset | State |
| --- | --- |
| Validator and account keys | Created on the validator VMs. They stay on those VMs. Old keys in git history are dead and must not be reused |
| Testnet tokens | Exist on `fluentum-testnet-1`. They have no value |
| Source and release binary | Public. The supply chain is the Go module proxy plus CI |
| Operator configuration | Not published. Defaults bind RPC, P2P, gRPC, pprof, and Prometheus to 127.0.0.1. REST is disabled |

## Adversaries considered

- A reader of the public repository, looking for keys or for a claim that is not true.
- A dependency that is retracted, vulnerable, or not the version the SDK was tested with.
- A process that loads code which was not in the reviewed binary.
- A node started from the default config and reachable on a public interface.

Not fully modeled in this draft: the website full node and API, the
faucet, a remote signer, and any system that holds value. Those need a
new draft. Validator RPC remains private. Testnet tokens have no value.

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

The P2P handshake modes are ADR 0006. The default is classical. A
preferred node can be pushed onto X25519 by an on-path attacker who
strips both ML-KEM offers. Required mode refuses that. The node id
stays Ed25519.

The live testnet inherits vulnerabilities in the SDK or CometBFT.
Private vulnerability reporting is not enabled on the GitHub repository
yet; see `SECURITY.md` and `docs/owner-steps.md`.
