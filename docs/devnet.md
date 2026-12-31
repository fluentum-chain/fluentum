# Local devnet

Both local networks use hybrid Ed25519 and ML-DSA-65 consensus keys.
`fluentumd keys add` creates secp256k1 account keys. A hybrid account
key is `--key-type hybrid_ed25519_ml_dsa_65`. See
`docs/adr/0004-hybrid-signing.md` and `docs/adr/0007-secp256k1-accounts.md`.

| Network | Chain id | Validators | Command |
| --- | --- | --- | --- |
| Single node | `fluentum-local-1` | 1 | `bash scripts/devnet.sh single` |
| Local four-validator testnet | `fluentum-local-4` | 4 | `bash scripts/devnet.sh four` |

`fluentum-testnet-1` is the live four-VM chain in `docs/gcp-validators.md`.
The local four-validator proof uses `fluentum-local-4` so it does not
share that chain id. See `docs/adr/0002-naming.md`.

`make localnet` builds `fluentumd` and runs both proofs in order. The script
stops the single node before it starts the four-validator network, then
stops that network when it exits. Heights and transaction hashes are
appended to `build/devnet/result.txt`.

## What the script does

1. `fluentumd init` (single node) or `fluentumd testnet init-files` (four
   validators) writes a home directory, a genesis file, and a gentx.
2. `fluentumd start` runs the node or nodes. RPC and P2P listen on
   `127.0.0.1` only.
3. The script waits until block height is at least 1.
4. It submits one `tx bank send` of `1000uflumx` and waits until the
   transaction is included with code 0.

On the four-validator network each validator has equal stake, so a committed
block means at least three of the four signed. The script also reads
`n_peers` from node 0.

Ports on the four-validator network, all on `127.0.0.1`:

| Node | P2P | RPC | gRPC |
| --- | --- | --- | --- |
| node0 | 16656 | 26657 | 9090 |
| node1 | 16657 | 26658 | 9091 |
| node2 | 16658 | 26659 | 9092 |
| node3 | 16659 | 26660 | 9093 |

The single node uses P2P `26656`, RPC `26657`, and gRPC `9090`.

The application database and CometBFT's block store both use goleveldb
(`app-db-backend = "goleveldb"`, `db_backend = "goleveldb"`).

## Keys

Homes are under `build/devnet/`. That directory is gitignored, as are
`priv_validator_key.json`, `node_key.json`, and `keyring-test/`.

The script does not print mnemonics, key files, or keyring contents. Account
addresses and the transaction hash are not secrets. Do not copy a home
directory into the repository.

`fluentumd keys add` in this script uses the default BIP-44 coin type
118 (`m/44'/118'/0'/0/0`). A home created while the default was 4400
derived its accounts on `m/44'/4400'/0'/0/0`. Recreate that home. The
same mnemonic derives a different address under coin type 118. A stored
keyring is not rewritten. See the 17 December note in
`docs/adr/0002-naming.md`.

`bash scripts/devnet.sh stop` stops processes recorded in
`build/devnet/pids`.

Logs are `build/devnet/logs/*.log`. They are for local debugging. Do not
commit them.

## Requirements

Go 1.26.11, selected by the Makefile. Python 3, for reading JSON. Nothing
else is installed by the script.
