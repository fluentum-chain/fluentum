# PQ Step 2 software upgrades

Step 2 moves consensus keys from `hybrid_ed25519_ml_dsa_65` to
`pure_ml_dsa_65`. It is two binding software-upgrade proposals, shipped as
two binary versions. A single binary that registers both upgrade handlers
cannot run this sequence: `x/upgrade` halts the node when a pending plan's
handler is already present (`BINARY UPDATED BEFORE TRIGGER`).

This note is the operator sequence for those two proposals. It does not
schedule a live upgrade.

## Upgrade names

| Step | Plan name | What the handler does |
| --- | --- | --- |
| 2a | `pq-step2-enable-pure` | Adds `pure_ml_dsa_65` to consensus `validator.pub_key_types`. Hybrid keys stay allowed. |
| 2b | `pq-step2-deprecate-hybrid` | Removes `hybrid_ed25519_ml_dsa_65` from that list after every validator has rotated off hybrid. |

Step 2b still refuses to strip the hybrid key type while any validator
(bonded, unbonding, jailed, or unbonded) still carries a hybrid consensus
key, and while any pending consensus-key rotation still targets
`hybrid_ed25519_ml_dsa_65`.

## Binary versions

Handler registration is selected at link time by
`github.com/fluentum-chain/fluentum/app.UpgradeRelease`.

| `UpgradeRelease` | Handlers registered | When to run it |
| --- | --- | --- |
| `pre-pq-step2` | none | While `pq-step2-enable-pure` is scheduled and pending, and at every height before that plan. |
| `pq-step2a` (default `make build`) | `pq-step2-enable-pure` | Install at the Step 2a height. Keep running after 2a, including while `pq-step2-deprecate-hybrid` is scheduled and pending. |
| `pq-step2b` | `pq-step2-enable-pure` and `pq-step2-deprecate-hybrid` | Install at the Step 2b height. The 2a handler stays registered so the last-applied downgrade check still passes until 2b is applied. |

```bash
# Step 2a binary (Makefile default)
make build

# Step 2b binary
make build UPGRADE_RELEASE=pq-step2b

# Pre-upgrade binary, with neither Step 2 handler
make build UPGRADE_RELEASE=pre-pq-step2
```

`go build` without those ldflags uses the same default as `make build`:
`pq-step2a`.

Do not install the next binary before its upgrade height. `x/upgrade`
treats a handler that is present before the plan is due as a premature
upgrade and halts.

## Sequence

1. Nodes run a binary that does **not** register `pq-step2-enable-pure`.
   Current `main` before this change registered both Step 2 handlers, so
   that binary cannot be the one running when the Step 2a proposal is
   submitted.
2. Governance passes the first software-upgrade proposal,
   `pq-step2-enable-pure`, at height H2a.
3. At H2a, operators switch to the `pq-step2a` binary. The handler adds
   `pure_ml_dsa_65` beside `hybrid_ed25519_ml_dsa_65`.
4. Validators rotate consensus keys to `pure_ml_dsa_65` with
   `MsgRotateConsPubKey`. Step 2b must not be applied until 100% of
   validators have completed that rotation and no pending rotation still
   targets hybrid.
5. Governance passes the second software-upgrade proposal,
   `pq-step2-deprecate-hybrid`, at height H2b. The `pq-step2a` binary can
   keep producing blocks while this plan is pending, because it does not
   register the 2b handler.
6. At H2b, operators switch to the `pq-step2b` binary. The handler runs
   the 100% rotation pre-check and the pending-rotation check, then
   removes `hybrid_ed25519_ml_dsa_65` from consensus `pub_key_types`.

The public notice pack describes these as two binding software-upgrade
proposals. Each proposal names one plan, one height, and one binary.

## What this sequence does not include

- `fluentumd init --consensus-key-algo pure_ml_dsa_65` is a separate
  change.
- Account-key migration is a separate change.
- This document does not set H2a or H2b.
