# ADR 0002: Naming

- Status: accepted
- Date: 2026-12-03

## Context

Token names, the account prefix, and chain ids are state-breaking choices.
They are fixed before a node is started.

## Decision

| Item | Value |
| --- | --- |
| Token display name | FLUMX |
| Display denomination | `flumx` |
| Base denomination | `uflumx` |
| Decimals | 6 (`1 flumx = 1_000_000 uflumx`) |
| Bech32 account prefix | `flu` |
| Bech32 account public key | `flupub` |
| Bech32 validator operator | `fluvaloper` |
| Bech32 validator operator public key | `fluvaloperpub` |
| Bech32 consensus | `fluvalcons` |
| Bech32 consensus public key | `fluvalconspub` |
| Local chain id | `fluentum-local-1` |
| Testnet chain id | `fluentum-testnet-1` |

The operator and consensus prefixes are the account prefix plus the SDK parts
`val` + `oper` and `val` + `cons`. Public-key prefixes append `pub`.

The native token is the bank module's base denomination. There is no custom
token module.

Constants live in `app/config.go`. `sdk.DefaultBondDenom` is set to `uflumx`
so module default genesis uses that denomination.

## Not decided here

- BIP-44 coin type. The SDK default, 118, is left unchanged. This ADR does
  not register a coin type. A later decision is required before wallet
  derivation is documented as a Fluentum path.
- Supply, inflation, fees, and governance parameters. Mint is wired at the
  SDK default so the binary links. That default is not a tokenomics decision.
- A mainnet chain id. None is reserved by this ADR.

## Consequences

Changing the prefix, the base denomination, or a chain id after a genesis
file exists is a new chain. Phase 0 did not create a genesis file.

## Later note (3 December 2026)

A genesis file now exists for `fluentum-testnet-1`. It is not committed
to this repository. That genesis sets a 1,000,000,000 FLUMX total supply,
inflation 0, mint `max_supply` equal to total supply, 10,000,000 FLUMX
per validator, and a 960,000,000 FLUMX testnet reserve. Those figures are
a testnet draft, not a mainnet or tokenomics decision in this ADR. See
`docs/gcp-validators.md`. No mainnet chain id is reserved.
