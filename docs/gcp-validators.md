# Four Google Cloud validators

Four Debian 12 VMs in one VPC, one validator each. Chain id
`fluentum-testnet-1`. Consensus keys stay ed25519. ML-DSA-65 is not enabled
on this chain; see `docs/ml-dsa.md`.

Each VM creates its own validator key. The coordinator receives the node id,
the consensus public key, and the gentx. A gentx is a signed transaction.
It is not a private key. Do not copy `priv_validator_key.json`,
`node_key.json`, or `keyring-test/` off a VM, and do not paste them into a
shell.

The VMs do not compile Go. Build the linux/amd64 binary once, then install
that file.

Replace `PROJECT` and `NETWORK` if the project or VPC is not the default
network. The four VMs must share `NETWORK`.

```bash
export ZONE=asia-southeast2-a
export NETWORK=default
export PROJECT="$(gcloud config get-value project)"
```

## 1. Build the binary

On a machine with this repository and Go 1.26.11 (the Makefile downloads
that toolchain):

```bash
bash scripts/gcp/build.sh
```

That writes `build/release/fluentumd-linux-amd64` and
`build/release/checksums.txt`. Copy both files to your laptop if you built
them somewhere else. The VMs install with one command after the file is
copied over:

```bash
sudo install -m 0755 fluentumd-linux-amd64 /usr/local/bin/fluentumd && fluentumd version
```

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

for n in 1 2 3 4; do
  gcloud compute instances create "fluentum-validator-${n}" \
    --project="$PROJECT" \
    --zone="$ZONE" \
    --machine-type=e2-medium \
    --image-family=debian-12 \
    --image-project=debian-cloud \
    --boot-disk-size=20GB \
    --network="$NETWORK" \
    --no-address \
    --tags=fluentum-validator
done
```

Do not add a firewall rule for 26657, 1317, or 9090. RPC and the API listen
on localhost only.

Internal IPs, after the instances exist:

```bash
gcloud compute instances list \
  --project="$PROJECT" \
  --filter='tags.items=fluentum-validator' \
  --format='table(name,networkInterfaces[0].networkIP,zone)'
```

Write down the four internal IPs. They are the `--ip` values below.

## 3. Copy the binary and the scripts

From the build machine, for each `n` in 1 2 3 4:

```bash
gcloud compute scp --project="$PROJECT" --zone="$ZONE" --tunnel-through-iap \
  build/release/fluentumd-linux-amd64 \
  build/release/checksums.txt \
  scripts/gcp/install-node.sh \
  scripts/gcp/init-node.sh \
  "fluentum-validator-${n}:/tmp/"
```

## 4. On each VM

Open a shell:

```bash
gcloud compute ssh --project="$PROJECT" --zone="$ZONE" --tunnel-through-iap \
  fluentum-validator-1
```

Paste the rest of this section on that VM. Use that VM's internal IP and a
distinct moniker (`validator-1` through `validator-4`).

```bash
cd /tmp
sha256sum -c checksums.txt
sudo install -m 0755 fluentumd-linux-amd64 /usr/local/bin/fluentumd && fluentumd version
sudo bash install-node.sh install /usr/local/bin/fluentumd
sudo bash init-node.sh --ip INTERNAL_IP --moniker validator-1
```

`init-node.sh` prints two lines and nothing else on stdout:

```text
node_id=0123456789abcdef0123456789abcdef01234567
consensus_pubkey={"@type":"/cosmos.crypto.ed25519.PubKey","key":"..."}
```

Save those two lines. Then copy only the public files back to the build
machine. From the build machine, not from a paste of the key files:

```bash
mkdir -p gcp-bundle/validator-1
gcloud compute scp --project="$PROJECT" --zone="$ZONE" --tunnel-through-iap \
  fluentum-validator-1:/var/lib/fluentum/public-identity.json \
  fluentum-validator-1:/var/lib/fluentum/config/gentx/gentx-*.json \
  gcp-bundle/validator-1/
```

Repeat for validators 2, 3, and 4. Do not scp `priv_validator_key.json`,
`node_key.json`, or `keyring-test/`.

## 5. Assemble genesis

On the build machine, write `gcp-bundle/validators.json`. `node_id` and
`consensus_pubkey` are the two lines from that VM. `ip` is its internal IP.
`gentx_file` is the gentx you copied. Exactly four entries.

```json
[
  {
    "ip": "10.148.0.2",
    "node_id": "0123456789abcdef0123456789abcdef01234567",
    "consensus_pubkey": {"@type": "/cosmos.crypto.ed25519.PubKey", "key": "BASE64"},
    "gentx_file": "gcp-bundle/validator-1/gentx-NODE.json"
  }
]
```

```bash
bash scripts/gcp/assemble-genesis.sh gcp-bundle/validators.json --out gcp-bundle/out
```

This writes `gcp-bundle/out/genesis.json` and
`gcp-bundle/out/persistent_peers.txt`. The same genesis file goes to every
VM. The peers file is one line, `node_id@ip:26656` for all four.

## 6. Install genesis on each VM

From the build machine:

```bash
gcloud compute scp --project="$PROJECT" --zone="$ZONE" --tunnel-through-iap \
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
sudo systemctl enable --now fluentum-validator
sudo systemctl status fluentum-validator --no-pager
curl -sS http://127.0.0.1:26657/status | head
```

Repeat for the other three VMs. A block appears after three of the four
are up, because each validator has equal stake.

RPC is `127.0.0.1:26657` on the VM. From the build machine, use SSH rather
than opening 26657:

```bash
gcloud compute ssh --project="$PROJECT" --zone="$ZONE" --tunnel-through-iap \
  fluentum-validator-1 -- curl -sS http://127.0.0.1:26657/status
```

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
