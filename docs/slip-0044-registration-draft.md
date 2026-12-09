# SLIP-0044 registration draft

This file is a draft. It does not register a coin type. Index 4400 stays
unregistered until Adam approves a submission and that submission is
accepted in [SLIP-0044](https://github.com/satoshilabs/slips/blob/master/slip-0044.md).

The table on the master branch was checked on 9 December 2026. Index 4400
was not present. The symbol `FLUMX` was not present. The coin name
Fluentum was not present. Indices 4400 through 4429 were all absent, so
4400 is not a neighbour of a registered row. It is also not one of the
Cosmos-family indexes built from 118.

## Proposed row

| Coin type | Hex | Symbol | Coin name | Link |
| --- | --- | --- | --- | --- |
| 4400 | 0x1130 | FLUMX | Fluentum | https://github.com/fluentum-chain/fluentum |

The path for account 0, index 0 is `m/44'/4400'/0'/0/0`. The constant in
this repository is `app.CoinType`.

`FLUMX` is five characters. SLIP-0044 says a symbol should be three or four
characters and must be between two and six. `FLUMX` is the symbol already
used for the token. The pull request text below says that.

## Pull request text

Title: `slip-0044: add Fluentum (FLUMX)`

```
Add coin type 4400 for Fluentum (FLUMX).

The BIP-44 path is implemented by fluentumd keys add, which derives
m/44'/4400'/0'/0/0 by default:

https://github.com/fluentum-chain/fluentum

The symbol FLUMX is five characters. SLIP-0044 prefers three or four and
allows two to six. FLUMX is the symbol already used for this token, and a
shorter unused abbreviation would not match it.

This pull request only adds a row. It does not change any existing row.
```

Commit subject: `slip-0044: add Fluentum (FLUMX)`

## Checklist

- Adam approves the index 4400, the symbol FLUMX, and the coin name Fluentum.
- Confirm the default `fluentumd keys add` path is still `m/44'/4400'/0'/0/0`.
- Open the pull request on `satoshilabs/slips` only after that approval.
- Add the row in decimal order. Do not edit any other row.
- Use the commit subject `slip-0044: add Fluentum (FLUMX)`.
- In the pull request body, link the `fluentumd` implementation and explain the five-character symbol.
- After the row is merged, note the registration in `docs/adr/0002-naming.md`.
