# Google Cloud validators

The live chain has six validators on chain id `fluentum-testnet-1`:
four team validators (val-1, val-2, val-3, and val-4) on Google Cloud,
plus two remote validators (eu-west and us-west). The seed sentry is
`fluentum-seed-sg`. The full node is `fluentum-web`.

The four team validators are Debian 12 VMs in one VPC, one validator
each. Three VMs are in Jakarta (`asia-southeast2`). One is in
Singapore (`asia-southeast1`). The steps below create those four team
VMs. They do not create the remote validators, the seed, or the web
full node. Consensus keys on this chain are the hybrid
ML-DSA-65 and Ed25519 scheme. The P2P node key stays Ed25519. Peer
encryption can be the hybrid ML-KEM-768 and X25519 handshake; that is
transport confidentiality, not a post-quantum node identity. See
`docs/adr/0004-hybrid-signing.md` and `docs/p2p-handshake-rollout.md`.

P2P is private between the validators. RPC, REST, and gRPC are not
public. The public way to watch the chain and request test tokens is
https://fluentum.tech (`network.html` and `faucet.html`), served by a
website full node and API, not by opening validator RPC.

Each VM creates its own validator key. The coordinator receives the node id,
the consensus public key, and the gentx. A gentx is a signed transaction.
It is not a private key. Do not copy `priv_validator_key.json`,
`node_key.json`, or `keyring-test/` off a VM, and do not paste them into a
shell. Do not commit genesis files, peer lists, or keys.

Replace `PROJECT` and `NETWORK` if the project or VPC is not the default
network. The four team VMs must share `NETWORK`.

```bash
export NETWORK=default
export PROJECT="$(gcloud config get-value project)"
export ZONE_JKT=asia-southeast2-a
export ZONE_SIN=asia-southeast1-a
```

## 1. Build the binary on each VM

The live testnet binary is version `phase1`, built from this repository
with Go 1.26.11. A reproducible linux/amd64 build has SHA-256
`982ce2ed40d2d4f34d7db3f0980b66736d3ddac50e1dfa8ba62c9cd81b83735f`.

On each validator VM, clone this repository and build there:

```bash
make release
sudo install -m 0755 build/release/fluentumd-linux-amd64 /usr/local/bin/fluentumd
fluentumd version
sha256sum /usr/local/bin/fluentumd
```

`fluentumd version` should print `phase1`. The SHA-256 should match the
value above. Copy `scripts/gcp/install-node.sh` and
`scripts/gcp/init-node.sh` onto the VM if they are not already in the
clone.

`bash scripts/gcp/build.sh` on a machine with this repository produces
the same linux/amd64 file. If you copy that file instead of building on
the VM, check it against `build/release/checksums.txt` before installing.

## 2. Create the VMs

SSH uses IAP, so the VMs do not need public IP addresses. Port 22 from
Google's IAP range is not the P2P rule.

```bash
gcloud compute firewall-rules create allow-iap-ssh \
  --project="$PROJECT" \
  --network="$NETWORK" \
  --direction=INGRESS \
  --action=ALLOW \
  --rules=tcp:22 \
  --source-ranges=35.235.240.0/20

gcloud compute firewall-rules create fluentum-p2p \
  --project="$PROJECT" \
  --network="$NETWORK" \
  --direction=INGRESS \
  --action=ALLOW \
  --rules=tcp:26656 \
  --source-tags=fluentum-validator \
  --target-tags=fluentum-validator

# Three validators in Jakarta, one in Singapore, all on the same VPC.
create_vm() {
  local name="$1" zone="$2"
  gcloud compute instances create "$name" \
    --project="$PROJECT" \
    --zone="$zone" \
    --machine-type=e2-medium \
    --image-family=debian-12 \
    --image-project=debian-cloud \
    --boot-disk-size=20GB \
    --network="$NETWORK" \
    --no-address \
    --tags=fluentum-validator
}

create_vm fluentum-validator-1 "$ZONE_JKT"
create_vm fluentum-validator-2 "$ZONE_JKT"
create_vm fluentum-validator-3 "$ZONE_JKT"
create_vm fluentum-validator-4 "$ZONE_SIN"
```

Do not add a firewall rule for 26657, 1317, or 9090. RPC and the API listen
on localhost only.

Internal IPs, after the instances exist:

```bash
gcloud compute instances list \
  --project="$PROJECT" \
  --filter='tags.items=fluentum-validator' \
  --format='table(name,zone,networkInterfaces[0].networkIP)'
```

Write down the four internal IPs. They are the `--ip` values below. This
document uses RFC 5737 documentation addresses in examples, not the
real ones.

## 3. Copy the scripts (if you did not clone on the VM)

From the build machine, for each validator, use that VM's zone:

```bash
gcloud compute scp --project="$PROJECT" --zone="$ZONE_JKT" --tunnel-through-iap \
  scripts/gcp/install-node.sh \
  scripts/gcp/init-node.sh \
  fluentum-validator-1:/tmp/
```

## 4. On each VM

Open a shell, using that VM's zone:

```bash
gcloud compute ssh --project="$PROJECT" --zone="$ZONE_JKT" --tunnel-through-iap \
  fluentum-validator-1
```

Paste the rest of this section on that VM. Use that VM's internal IP and a
distinct moniker (`validator-1` through `validator-4`). If the binary is
already installed from section 1, skip the `make release` lines.

```bash
sudo bash /tmp/install-node.sh install /usr/local/bin/fluentumd
sudo bash /tmp/init-node.sh --ip INTERNAL_IP --moniker validator-1
```

`init-node.sh` defaults to 10,000,000 FLUM of stake and account balance
per validator, matching the live genesis.

`init-node.sh` prints two lines and nothing else on stdout:

```text
node_id=0123456789abcdef0123456789abcdef01234567
consensus_pubkey={"@type":"/cosmos.crypto.ed25519.PubKey","key":"..."}
```

Save those two lines. Then copy only the public files back to the build
machine. From the build machine, not from a paste of the key files:

```bash
mkdir -p gcp-bundle/validator-1
gcloud compute scp --project="$PROJECT" --zone="$ZONE_JKT" --tunnel-through-iap \
  fluentum-validator-1:/var/lib/fluentum/public-identity.json \
  fluentum-validator-1:/var/lib/fluentum/config/gentx/gentx-*.json \
  gcp-bundle/validator-1/
```

Repeat for validators 2, 3, and 4. Do not scp `priv_validator_key.json`,
`node_key.json`, or `keyring-test/`.

## 5. Assemble genesis

On the build machine, write `gcp-bundle/validators.json`. `node_id` and
`consensus_pubkey` are the two lines from that VM. `ip` is its internal IP.
`gentx_file` is the gentx you copied. Exactly four entries. The addresses
below are documentation examples only.

```json
[
  {
    "ip": "192.0.2.11",
    "node_id": "0123456789abcdef0123456789abcdef01234567",
    "consensus_pubkey": {"@type": "/cosmos.crypto.ed25519.PubKey", "key": "BASE64"},
    "gentx_file": "gcp-bundle/validator-1/gentx-NODE.json"
  }
]
```

```bash
bash scripts/gcp/assemble-genesis.sh gcp-bundle/validators.json \
  --reserve-address RESERVE_ADDRESS \
  --out gcp-bundle/out
```

This writes `gcp-bundle/out/genesis.json` and
`gcp-bundle/out/persistent_peers.txt`. The same genesis file goes to every
VM. The peers file is one line, `node_id@ip:26656` for all four.

The script now applies the live genesis parameters: 10,000,000 FLUM per
validator, a 960,000,000 FLUM reserve account (the address is passed
in, not stored in this repository), inflation 0, and mint `max_supply`
equal to the 1,000,000,000 FLUM total. Do not commit the resulting files.

## 6. Install genesis on each VM

From the build machine, using that VM's zone:

```bash
gcloud compute scp --project="$PROJECT" --zone="$ZONE_JKT" --tunnel-through-iap \
  gcp-bundle/out/genesis.json \
  gcp-bundle/out/persistent_peers.txt \
  scripts/gcp/install-node.sh \
  fluentum-validator-1:/tmp/
```

On that VM, with its own internal IP:

```bash
sudo bash /tmp/install-node.sh apply \
  --genesis /tmp/genesis.json \
  --peers-file /tmp/persistent_peers.txt \
  --ip INTERNAL_IP
```

Repeat for the other three VMs. Do not start the services yet.

## 7. Start all four validators at the same time

Start the four services together. A staggered start produced an AppHash
mismatch and conflicting votes, and the chain had to be reset.

```bash
# on each VM, as close together as practical:
sudo systemctl enable --now fluentum-validator
sudo systemctl status fluentum-validator --no-pager
```

At the original four-validator start, a committed block required three
of the four signatures, because each of those validators had equal
stake. The live set is now the four team validators plus eu-west and
us-west. A commit needs more than two thirds of the current voting
power.

RPC is `127.0.0.1:26657` on the VM. From the build machine, use SSH rather
than opening 26657:

```bash
gcloud compute ssh --project="$PROJECT" --zone="$ZONE_JKT" --tunnel-through-iap \
  fluentum-validator-1 -- curl -sS http://127.0.0.1:26657/status
```

### If a staggered start already happened

Stop all four, reset CometBFT state on each VM (this deletes block and
application data, not the validator keys or genesis), fix ownership, then
start all four together:

```bash
sudo systemctl stop fluentum-validator
sudo -u fluentum fluentumd comet unsafe-reset-all --home /var/lib/fluentum
sudo chown -R fluentum /var/lib/fluentum
```

Run `unsafe-reset-all` as the `fluentum` user when you can. If it was run
as root, the `chown` is required before the service will start. Then
`sudo systemctl start fluentum-validator` on all four at the same time.

## Genesis parameters

The live `fluentum-testnet-1` genesis uses these figures:

| Item | Value |
| --- | --- |
| Total supply | 1,000,000,000 FLUM (`1000000000000000uflumx`) |
| Base denomination | `uflumx` (6 decimals, display ticker FLUM, display denomination `flumx`) |
| Inflation | 0 |
| Mint `max_supply` | equal to total supply |
| Each validator | 10,000,000 FLUM |
| Testnet reserve | 960,000,000 FLUM |
| Genesis SHA-256 | `1350f8dcfa65a293a1c4d4e0b46900f110d55b78f19a6a1f0e6104ae7292f71d` |

These tokenomics are a draft for the testnet. There is no mainnet, and
FLUM has never been deployed as a real token. Testnet tokens have no
value. SLIP-44 coin type 4400 is registered as FLUM. New account keys
from `fluentumd keys add` use coin type 118. A key already stored on a
validator, including one derived with `--coin-type 4400`, is not
re-derived. See `docs/secp256k1-account-rollout.md`.

## Faucet funding

The faucet is not in genesis. After the chain is producing blocks, send
100,000,000 FLUM (`100000000000000uflumx`) from the reserve account to
the faucet address:

```bash
sudo -u fluentum fluentumd tx bank send RESERVE_ACCOUNT FAUCET_ADDRESS \
  100000000000000uflumx \
  --chain-id fluentum-testnet-1 \
  --keyring-backend test \
  --home /var/lib/fluentum
```

Do not publish the reserve or faucet account addresses in this
repository. The faucet then gives 10 FLUM per request, limited to one
per address and three per IP per 24 hours. Requests go through
https://fluentum.tech/faucet.html.

## Firewall

| Rule | Ports | Source | Target |
| --- | --- | --- | --- |
| `fluentum-p2p` | TCP 26656 | tag `fluentum-validator` | tag `fluentum-validator` |
| `allow-iap-ssh` | TCP 22 | `35.235.240.0/20` | the VPC |

There is no ingress rule for 26657, 1317, or 9090. P2P listens on
`0.0.0.0:26656` so the other validators can connect. The firewall, not the
process bind, is what keeps 26656 inside the tag. RPC, gRPC, and the API
process binds are localhost.

## What stays on the VM

| Path | Copy off the VM? |
| --- | --- |
| `/var/lib/fluentum/config/priv_validator_key.json` | No |
| `/var/lib/fluentum/config/node_key.json` | No |
| `/var/lib/fluentum/keyring-test/` | No |
| `/var/lib/fluentum/public-identity.json` | Yes |
| `/var/lib/fluentum/config/gentx/gentx-*.json` | Yes |
