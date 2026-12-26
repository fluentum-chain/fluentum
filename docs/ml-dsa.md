# ML-DSA-65 later, not in Phase 1

This file describes the Phase 1 binary. The chain that runs now uses
hybrid Ed25519 and ML-DSA-65 consensus keys (ADR 0004). Account keys
default to secp256k1, with the hybrid account type as an opt-in
(ADR 0007). The notes below are not the current consensus or account
rule.

Phase 1 consensus keys are ed25519. This binary is Cosmos SDK v0.55.1 and
CometBFT v0.40.0, which already know NIST ML-DSA-65 (FIPS 204) as an opt-in
validator key type. Turning it on is a chain parameter change, not a code
change in this repository. Phase 1 does not do that.

The default genesis list is `validator.pub_key_types: ["ed25519"]`. A
validator whose key type is not in that list cannot join. Leaving the list
as it is means every local block is signed with ed25519.

## What is already in the binary

- The SDK registers `cosmos.crypto.mldsa65` and the Amino names
  `cometbft/PubKeyMlDsa65` and `cometbft/PrivKeyMlDsa65`.
- `fluentumd init` and `fluentumd testnet init-files` accept
  `--consensus-key-algo ml_dsa_65`.
- `x/staking` can rotate a validator's consensus key in place with
  `MsgRotateConsPubKey`. The operator address, delegations, and commission
  stay. The fee account `key_rotation_fee_pool` is already in the module
  account permissions. The SDK default fee is `1000000` of the bond
  denomination (`uflumx` on this chain), burned, and only one rotation per
  validator is allowed per unbonding period. The new key is applied at the
  end of the block in which the message is executed.
- CometBFT v0.40 sizes commit signatures for an ML-DSA-65 signature (3309
  bytes) and public key (1952 bytes). An ed25519 signature is 64 bytes and
  the public key is 32 bytes.

## New chain

Before the first block, put both types in genesis if existing ed25519
validators must still be allowed:

```json
"validator": {
  "pub_key_types": ["ed25519", "ml_dsa_65"]
}
```

A genesis validator that should start on ML-DSA is created with:

```bash
fluentumd init <moniker> --chain-id <chain-id> --consensus-key-algo ml_dsa_65 --home <home>
```

`--consensus-key-algo` replaces the genesis list with only the chosen
algorithm. A chain that should accept both types has to add `ed25519` back
before launch. The same flag exists on `fluentumd testnet init-files`.

Do not pass `ml_dsa_65` for the Phase 1 devnet.

## Chain that is already running

1. Confirm the binary is SDK 0.55 and CometBFT 0.40 or later
   (`fluentumd version`).
2. Read the current list: `fluentumd query consensus params`.
3. Add `ml_dsa_65` with a consensus-params governance proposal. The proposal
   replaces the whole params object, so it has to carry the current block,
   evidence, validator, and abci values and change only the key-type list.
   The SDK's procedure is "Enable ML-DSA keys"
   (https://docs.cosmos.network/sdk/latest/keys/enable-ml-dsa-keys).
4. After the proposal passes, an operator rotates with
   `MsgRotateConsPubKey`. The operator guide is "Migrate a validator to
   ML-DSA"
   (https://docs.cosmos.network/sdk/latest/keys/migrate-validator-ml-dsa)
   and "Rotate a consensus key"
   (https://docs.cosmos.network/sdk/latest/keys/rotate-validator-key).
   The new key is generated in a separate home with
   `--consensus-key-algo ml_dsa_65`. `fluentumd comet show-validator` on
   that home prints the public key only. The private key stays in that home.

This chain does not run IBC. The SDK's warning still applies to any later
IBC connection: a counterparty light client must be CometBFT v0.40 or later
before any validator that it tracks signs with ML-DSA-65. An older client
cannot verify those signatures.

Removing `ed25519` from the list while a validator still uses it is unsafe.
A later voting-power change for that validator fails, and a failed validator
update halts the chain.

## What Phase 1 does not include

- No genesis file in this repository sets `ml_dsa_65`.
- No validator key is generated with `--consensus-key-algo ml_dsa_65`.
- No rotation transaction is submitted.
- Account keys stay on the SDK default (secp256k1). ML-DSA account keys
  (`--algo ml_dsa_65`) are a separate opt-in and are not used here.
