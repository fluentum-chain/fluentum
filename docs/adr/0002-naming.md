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
| Display denomination | `flumx` |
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
| BIP-44 coin type | 118 for new keys (`m/44'/118'/0'/0/0`). Coin type 4400 remains the SLIP-44 registration and the recovery path for keys derived on 4400. See the 17 December 2026 note |

The operator and consensus prefixes are the account prefix plus the SDK parts
`val` + `oper` and `val` + `cons`. Public-key prefixes append `pub`.

The native token is the bank module's base denomination. There is no custom
token module.

Constants live in `app/config.go`. `sdk.DefaultBondDenom` is set to `uflumx`
so module default genesis uses that denomination.

`app/config.go` calls `SetCoinType` before the SDK config is sealed.
`fluentumd keys add` takes its `--coin-type` default from that value.
As of 17 December 2026 that value is 118. Local testnet account
generation uses `GetFullBIP44Path`, which follows the sealed coin type.
Purpose stays 44. Fluentum does not call `GetFullFundraiserPath`.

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
On this date the default became 4400. The 17 December note below is
the current rule: new derivations use 118 again, and 4400 is the
recovery path for keys derived here. The decision table records the
current default.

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
- On this date, create or recover a key on coin type 4400 with
  `fluentumd keys add` and no coin-type flag, or with `--coin-type 4400`.
  Fund that address separately. Testnet tokens have no value. The 17
  December note reverses the no-flag default to 118.
- Genesis validator account keys that were created with `--coin-type 4400`
  use that path. Recover those with `--coin-type 4400`.
- Recreate local devnet homes under `build/devnet/`. A mnemonic from an
  older home derives a different address under coin type 4400.

Do not publish mnemonics, keyring files, or consensus key files.

## Later note (17 December 2026, coin type 118)

New `fluentumd keys add` derivations use coin type 118 again, path
`m/44'/118'/0'/0/0` for the first account. 118 is what Keplr and Leap
use when a chain-registry `coinType` is absent. SLIP-44 coin type 4400
stays registered as FLUM. A later chain-registry entry should set
`coinType` to 118. Setting it to 4400 would not match this CLI default.

This change does not rewrite keyring files and does not re-derive a
key that is already stored. `keys show` and `tx` keep using the stored
private key. Consensus keys are not BIP-44 keys.

A mnemonic derived on coin type 4400, including genesis validator
account keys created with `--coin-type 4400`, recovers to the same
address only with `--coin-type 4400`. The new default derives a
different address from that mnemonic. The new address has no balance
until something sends to it. Do not treat it as the old account.

Operators:

- Leave a stored key in place when that key must keep signing for its
  current address.
- Recover a 4400 mnemonic with `--coin-type 4400`.
- Create a Keplr-compatible key with `fluentumd keys add` and no
  coin-type flag, or with `--coin-type 118`.
- Recreate local devnet homes under `build/devnet/`. They are not
  migrated.

## Later note (16 December 2026, display ticker)

satoshilabs/slips pull request 2119 registered SLIP-44 coin type 4400 as
FLUM. The display ticker is FLUM. The base denomination stays `uflumx`
and the display denomination string stays `flumx` (1 FLUM = 1_000_000
uflumx). Genesis, chain parameters, and signing stay as they are.
There is no mainnet, and test tokens have no value.
