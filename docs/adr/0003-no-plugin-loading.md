# ADR 0003: No plugin loading

- Status: accepted
- Date: 2026-12-03

## Context

The previous tree loaded Go plugins (`.so` files) inside the validator
process and carried several unused signing-plugin copies. A plugin loaded
into the validator runs with the validator's privileges and is not part of
the reviewed binary.

## Decision

The validator process does not load plugins.

- Application code does not import the Go `plugin` package.
- Application code does not call `plugin.Open`.
- Configuration does not grow a plugin path or an `insecure_skip_verify` switch.
- Signature algorithms, if any are added later, come from the stock SDK and
  CometBFT key types. They are not loaded as plugins.

`internal/security/plugin` walks the module and fails the build if a
non-test Go file imports `plugin` or mentions `plugin.Open`.

## Consequences

A new consensus or account key type is a dependency upgrade and a reviewed
change, not a file dropped next to the binary.
