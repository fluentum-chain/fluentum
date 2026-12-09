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

- BIP-44 coin type. The original text left the SDK default, 118. The later
  note below replaces that with `app.CoinType`.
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

## Later note (9 December 2026)

New account keys use BIP-44 coin type 4400 (`0x1130`), the constant
`app.CoinType`. The default path is `m/44'/4400'/0'/0/0`. Index 4400 is not
in the SLIP-0044 table, and this repository does not register it. The draft
row is `docs/slip-0044-registration-draft.md`. Until that registration is
accepted, 4400 is an unregistered index.

`fluentumd keys add --coin-type 118` still derives the previous Cosmos path.
A key derived at 118 and a key derived at 4400 from the same mnemonic are
different addresses. Faucet and genesis accounts that were created at 118
must be derived again before they are used with this coin type. See
`docs/gcp-validators.md` and `docs/devnet.md`.
