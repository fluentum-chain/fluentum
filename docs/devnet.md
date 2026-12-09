# Local devnet

Phase 1 runs two networks on one machine. Both use ed25519 consensus keys.
ML-DSA-65 is not enabled. See `docs/ml-dsa.md` for how to turn it on later.

| Network | Chain id | Validators | Command |
| --- | --- | --- | --- |
| Single node | `fluentum-local-1` | 1 | `bash scripts/devnet.sh single` |
| Local four-validator testnet | `fluentum-local-4` | 4 | `bash scripts/devnet.sh four` |

`fluentum-testnet-1` is the live four-VM chain in `docs/gcp-validators.md`.
The local four-validator proof uses `fluentum-local-4` so it does not
share that chain id. See `docs/adr/0002-naming.md`.

`make localnet` builds `fluentumd` and runs `scripts/localnet.sh`, which runs
both proofs in order. The script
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

The application database is Pebble (`app-db-backend = "pebbledb"`). On this
SDK line, goleveldb makes IAVL report that a committed version does not
exist, so queries fail and a restarted node cannot load state. CometBFT's
own block store stays on goleveldb.

## Keys

`scripts/localnet.sh` and `scripts/devnet.sh` derive account keys at
`FLUENTUM_COIN_TYPE`, which is `app.CoinType` (4400,
`m/44'/4400'/0'/0/0`). `fluentumd testnet init-files` uses that same sealed
default. A key created earlier at coin type 118 has a different address.
Recover that key with `fluentumd keys add --coin-type 118 --recover`.
Local genesis accounts are created by these scripts, so a new run derives
them at 4400. Do not reuse an address that was computed at 118.

Homes are under `build/devnet/`. That directory is gitignored, as are
`priv_validator_key.json`, `node_key.json`, and `keyring-test/`.

The script does not print mnemonics, key files, or keyring contents. Account
addresses and the transaction hash are not secrets. Do not copy a home
directory into the repository.

`bash scripts/devnet.sh stop` stops processes recorded in
`build/devnet/pids`.

Logs are `build/devnet/logs/*.log`. They are for local debugging. Do not
commit them.

## Requirements

Go 1.26.11, selected by the Makefile. Python 3, for reading JSON. Nothing
else is installed by the script.
