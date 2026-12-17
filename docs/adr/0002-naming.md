# ADR 0002: Naming

- Status: accepted
- Date: 2026-12-03

## Context

Token names, the account prefix, and chain ids are state-breaking choices.
They are fixed before a node is started.

## Decision

| Item | Value |
| --- | --- |
| Token display name | FLUM |
| Display denomination | `flum` |
| Base denomination | `uflumx` |
| Decimals | 6 (`1 FLUM = 1_000_000 uflumx`) |
| Bech32 account prefix | `flu` |
| Bech32 account public key | `flupub` |
| Bech32 validator operator | `fluvaloper` |
| Bech32 validator operator public key | `fluvaloperpub` |
| Bech32 consensus | `fluvalcons` |
| Bech32 consensus public key | `fluvalconspub` |
| Local chain id | `fluentum-local-1` |
| Testnet chain id | `fluentum-testnet-1` |
| BIP-44 coin type | 4400 |
| Default account path | `m/44'/4400'/0'/0/0` |

The operator and consensus prefixes are the account prefix plus the SDK parts
`val` + `oper` and `val` + `cons`. Public-key prefixes append `pub`.

The native token is the bank module's base denomination. There is no custom
token module.

Constants live in `app/config.go`. `sdk.DefaultBondDenom` is set to `uflumx`
so module default genesis uses that denomination.

`app/config.go` calls `SetCoinType(4400)` before the SDK config is sealed.
`fluentumd keys add` takes its `--coin-type` default from that value.
Local testnet account generation uses `GetFullBIP44Path`, which is
`m/44'/4400'/0'/0/0`. Purpose stays 44. Fluentum does not call
`GetFullFundraiserPath`.

SLIP-44 coin type 4400 is registered as FLUM. The display ticker is FLUM.
The display denomination string stays `flumx`. The base denomination stays
`uflumx` (1 FLUM = 1_000_000 uflumx). satoshilabs/slips pull request 2119,
"slip-0044: Add Fluentum (FLUM)", was merged on 16 December 2026. The
slip-0044 row is `4400 | FLUM | Fluentum`.

The forked SDK constants `CoinType` (118) and `FullFundraiserPath`
(`m/44'/118'/0'/0/0`) stay as the Cosmos ATOM values. SDK tests assert
those constants. Fluentum does not change them.

## Not decided here

- Supply, inflation, fees, and governance parameters. Mint is wired at the
  SDK default so the binary links. That default is not a tokenomics decision.
- A mainnet chain id. None is reserved by this ADR.

## Consequences

Changing the prefix, the base denomination, or a chain id after a genesis
file exists is a new chain. Phase 0 did not create a genesis file.

## Later note (3 December 2026)

A genesis file now exists for `fluentum-testnet-1`. It is not committed
to this repository. That genesis sets a 1,000,000,000 FLUM total supply,
inflation 0, mint `max_supply` equal to total supply, 10,000,000 FLUM
per validator, and a 960,000,000 FLUM testnet reserve. Those figures are
a testnet draft, not a mainnet or tokenomics decision in this ADR. See
`docs/gcp-validators.md`. No mainnet chain id is reserved.

## Later note (16 December 2026)

The 3 December text left the BIP-44 coin type at the SDK default, 118.
The default is now 4400, as recorded in the decision table above.

### Migration from coin type 118

Testnet account keys created with `fluentumd keys` before this change,
and without `--coin-type`, were derived on coin type 118. The path was
`m/44'/118'/0'/0/0` for the first account. The same mnemonic, derived
again on the new default, uses `m/44'/4400'/0'/0/0` and produces a
different account address. Balances, delegations, and vesting stay on
the address that was derived with 118. The new address starts empty.

A key already stored in a keyring is unchanged. This change does not
rewrite keyring files. Consensus keys (`priv_validator_key.json` and
`node_key.json`) are not BIP-44 account keys, and this change does not
alter them.

Operators:

- Leave a stored key in place when that key must keep signing for its
  current address.
- Recover a mnemonic that was derived on coin type 118 with
  `--coin-type 118` when the old address is required.
- Create or recover a key on the new default with `fluentumd keys add`
  and no coin-type flag, or with `--coin-type 4400`. Fund that address
  separately. Testnet tokens have no value.
- Genesis validator account keys that were created with `--coin-type 4400`
  already use this path. Recover those with the new default.
- Recreate local devnet homes under `build/devnet/`. A mnemonic from an
  older home derives a different address under coin type 4400.

Do not publish mnemonics, keyring files, or consensus key files.

## Later note (16 December 2026, display ticker)

satoshilabs/slips pull request 2119 registered SLIP-44 coin type 4400 as
FLUM. The display ticker is FLUM. The base denomination stays `uflumx`
and the display denomination string stays `flumx` (1 FLUM = 1_000_000
uflumx). Genesis, chain parameters, and signing stay as they are.
There is no mainnet, and test tokens have no value.

## Later note (17 December 2026, display denomination)

The display denomination string is `flum`, matching the display ticker
FLUM. Earlier notes on this page say the display denomination string stays
`flumx`; that was the value before this change. The base denomination stays
`uflumx` (1 FLUM = 1_000_000 uflumx). Genesis, chain parameters, and
signing stay as they are. There is no mainnet, and test tokens have no
value.
