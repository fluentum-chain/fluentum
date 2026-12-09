# fluentum-testnet-1 genesis

This is a plan. It does not start a node, contact a running chain, or
move a key file. The chain id is `fluentum-testnet-1`.

The set is four validator VMs and one full-node VM. Each VM keeps its
own `priv_validator_key.json`, `node_key.json`, and keyring. Those files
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

## New keys, on each VM

4. On each validator VM, create a new directory for this chain and run
   `init` with `--home` set to that directory and
   `--chain-id fluentum-testnet-1`. Do not pass the old home. The
   consensus algorithm flag defaults to `hybrid_ed25519_ml_dsa_65`.
   Do not pass a classical algorithm. The new consensus key is written
   only in the new home on that VM.
5. On each validator VM, create the operator account with `keys add` and
   the hybrid key type. The keyring stays on that VM.
6. Each validator sends only its account address to the person assembling
   genesis. That address is public.
7. The faucet account is created on the machine that will send faucet
   transactions. Only its address is sent for the genesis balances. The
   faucet key is not a validator key and is not placed in a validator
   home. It is not copied to the other VMs.

## Genesis assembly

8. One working directory receives the four addresses and the faucet
   address. Add each address to genesis with its balance. The faucet
   balance is the new faucet funding. This directory must not contain
   a validator `priv_validator_key.json`, `node_key.json`, or keyring.
9. Set `consensus.params.validator.pub_key_types` to
   `hybrid_ed25519_ml_dsa_65` only. Distribute that `genesis.json` to
   each validator VM. The file has addresses and balances, not private
   keys.
10. On each validator VM, run `genesis gentx` against that genesis, using
    the local keyring and the local consensus key. Copy only the gentx
    JSON back. Do not copy the home directory.
11. Collect the gentxs into the working genesis. Check that the result
    has four validators and that each consensus public key type is
    `/fluentum.crypto.hybrid.v1.PubKey`.
12. Distribute the final `genesis.json` to the four validator VMs and
    the full node. Again, only that file.

## Start and checks

13. Start the four validators and the full node together.
14. Checks, all of which must pass before the restart is called done:
    - The full node reaches the same height as the validators.
    - A committed block's previous-commit signatures decode as hybrid
      signatures: version 1, scheme id 1, 3377 bytes.
    - A transaction signed by a secp256k1, Ed25519-only, or pure
      ML-DSA-65 key is rejected.
    - The faucet address balance in genesis matches the amount from
      step 8.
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
