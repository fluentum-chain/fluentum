# fluentum-testnet-1 genesis

This is a plan. It does not start a node, contact a running chain, or
move a key file. The chain id is `fluentum-testnet-1`.

The genesis accounts created by this plan are hybrid. They stay valid.
A later binary also accepts secp256k1 account signatures. That change
does not regenerate this genesis. See
`docs/adr/0007-secp256k1-accounts.md` and
`docs/secp256k1-account-rollout.md`. Step 14's classical-transaction
check applied to the hybrid-only binary, which rejected secp256k1.

The live set is six validators: four team validators (val-1, val-2,
val-3, and val-4) and two remote validators (eu-west and us-west).
The seed sentry is `fluentum-seed-sg`. The full node is
`fluentum-web`. The original genesis assembly below was written for
the four team validator VMs. The two remote validators, the seed, and
the web full node are part of the running chain. Each validator VM
keeps its own `priv_validator_key.json`, `node_key.json`, and keyring.
Those files
are never copied off the VM, before this restart or after it. A backup
is an in-VM snapshot of that VM's state and config. The keys stay on
that host.

Only a public address, a public key, or a gentx leaves a validator VM.
The gentx is a signed transaction. It is not a copy of the key files.

## Before the halt

1. Agree a halt height. Every validator and the full node stop at that
   height. Do not start the new chain until every operator has stopped.
2. On each VM, stop the process. Snapshot the node home on that VM:
   data, config, and the key files. The snapshot stays on the VM. Do
   not copy it to another machine, and do not pull `priv_validator_key.json`,
   `node_key.json`, or the keyring into the genesis working directory.
3. Build `fluentumd` from the hybrid signing commit that the operators
   agreed. The same commit is used on every VM. On each VM, rename the
   binary that is running now to `fluentumd.previous` and leave it on
   that VM. The new binary is installed beside it as `fluentumd`.

## Defaults

The base denomination is `uflumx`. The display denomination string is `flumx`.
The display ticker is FLUM. SLIP-44 coin type 4400 is registered as FLUM.
There are 6 decimal places between the display unit and the base unit, so
1 FLUM is 1000000 uflumx.

Genesis balances, in uflumx:

- Faucet account: `1000000000000uflumx`
- Each validator account: `2000000000000uflumx`
- Each validator self-stake, in its gentx: `1000000000000uflumx`

The keyring backend is `test`. Its files live in `keyring-test/` inside
that VM's home. Set those files to mode `0600`. They stay on the VM.

A node home looks like this:

- `config/genesis.json`, `config/app.toml`, `config/config.toml`
- `config/node_key.json`, `config/priv_validator_key.json`
- `data/`
- `keyring-test/`

The node process unit is `fluentumd.service`. The faucet API unit is
`fluentum-faucet.service`. The faucet unit depends on the node unit.
Put that in a drop-in, `fluentum-faucet.service.d/node.conf`, with
`After=fluentumd.service` and `Requires=fluentumd.service`, so the API
starts only when the new node unit is up.

## New keys, on each VM

4. On each validator VM, create a new directory for this chain and run
   `init` with `--home` set to that directory and
   `--chain-id fluentum-testnet-1`. Do not pass the old home. The
   consensus algorithm flag defaults to `hybrid_ed25519_ml_dsa_65`.
   Do not pass a classical algorithm. The new consensus key is written
   only in the new home on that VM.
5. On each validator VM, create the operator account with `keys add`,
   `--keyring-backend test`, and the hybrid key type. Then set the new
   keyring files to mode `0600`. The keyring stays on that VM.
6. Each validator sends only its account address to the person assembling
   genesis. That address is public.
7. On the VM that will send faucet transactions, create a new hybrid
   faucet account with `keys add`. Move the old classical faucet keyring
   aside on that same VM, for example to `keyring-test.classical`, and
   leave it there. Do not copy either keyring off the VM. Only the new
   faucet address is sent for the genesis balances. The faucet key is
   not a validator key and is not placed in a validator home.

## Genesis assembly

8. One working directory, with no keyring and no node keys, receives the
   six validator addresses and the faucet address. The six are val-1
   through val-4, eu-west, and us-west. Run
   `genesis add-genesis-account` in that directory only. The faucet
   balance is `1000000000000uflumx`. Each validator balance is
   `2000000000000uflumx`. This directory must not contain a
   `priv_validator_key.json`, `node_key.json`, or keyring.
9. Set `consensus.params.validator.pub_key_types` to
   `hybrid_ed25519_ml_dsa_65` only. Copy that `genesis.json` to each
   validator VM. The file has addresses and balances, not private keys.
10. On each validator VM, run `genesis gentx` in that VM's new home,
    with self-stake `1000000000000uflumx`, using the local keyring and
    the local consensus key. Copy only the gentx JSON back. Do not copy
    the home directory.
11. Run `genesis collect-gentxs` in validator 1's new home, not in the
    keyless working directory. `collect-gentxs` writes
    `priv_validator_key.json` and `node_key.json` into the home it is
    given, so that home must already be validator 1's home from step 4.
    Copy the gentx files into that home, collect them, and copy only the
    resulting `genesis.json` back out. The live chain has six
    validators: val-1 through val-4, eu-west, and us-west. Check that
    the file has those six and that each consensus public key type is
    `/fluentum.crypto.hybrid.v1.PubKey`.
12. Distribute that final `genesis.json` to the six validator hosts,
    the seed sentry `fluentum-seed-sg`, and the full node
    `fluentum-web`. Again, only that file.

## Start and checks

13. Start `fluentumd.service` on the six validators, the seed sentry,
    and `fluentum-web` together. Start `fluentum-faucet.service` after
    the node unit it depends on is up.
14. Checks, all of which must pass before the restart is called done:
    - The full node reaches the same height as the validators.
    - A committed block's previous-commit signatures decode as hybrid
      signatures: version 1, scheme id 1, 3377 bytes.
    - A balance query for the faucet address returns
      `1000000000000uflumx`.
    - A classical transaction is rejected. From a checkout of the
      agreed commit, run:
      `go test ./app -count=1 -run TestAnteRejectsClassicalPublicKeys`
      The test signs with secp256k1, Ed25519-only, and pure ML-DSA-65
      keys and requires each one to be rejected.
    - On each VM, `priv_validator_key.json`, `node_key.json`, and the
      keyring exist only in that VM's home and in that VM's in-VM
      snapshot. They are not in the genesis working directory.

## Rollback

If the new process does not pass the checks, stop it on every VM.
Restore that VM's in-VM snapshot over the old node home on the same VM.
Start `fluentumd.previous` with that old home. Leave the new home
unused. Do not import a key from another machine to repair a validator.
Do not reuse the new hybrid keys on the old data, and do not reuse the
old keys on the new genesis. The old snapshot, `fluentumd.previous`,
and the new home stay on the VM until the operator deletes one of them
on that VM.

A failed gentx is discarded. The VM generates a new consensus key only
by deleting the new home on that VM and repeating step 4. The old
snapshot is left untouched.

## Not in this plan

No peer address, host address, or provider name is assigned here.
Operators fill those in outside this repository. The local four-node
rehearsal is `make localnet`, which keeps every home under `build/` on
one machine and copies only genesis and gentx files between those homes.
