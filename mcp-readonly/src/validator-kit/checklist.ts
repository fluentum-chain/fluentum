/**
 * Fluentum validator join checklist, grounded in the current join guide and release notes:
 * - https://fluentum.tech/join.html (verified Jan 1, 2027)
 * - https://github.com/fluentum-chain/fluentum/releases/tag/testnet-1-pq-step1
 * - https://github.com/fluentum-chain/fluentum/releases/tag/testnet-1-pq-step2a
 * - docs/fluentum-testnet-1-genesis.md
 * - docs/gcp-validators.md
 * - docs/pq-step2-upgrades.md
 *
 * Strictly informational: never handles, reads, or generates validator keys.
 */

import { PQ_STEP2A_CONDITION } from "../validation.js";

export interface ChecklistItem {
  id: string;
  phase: "prepare" | "build" | "keys" | "sync" | "stake" | "upgrade";
  title: string;
  details: string;
  verification?: string;
}

export interface ValidatorJoinChecklist {
  chainId: string;
  genesisSha256: string;
  releaseRef: string;
  releaseTag: string;
  buildCommand: string;
  binarySha256: string;
  publicEndpoint: string;
  faucetUrl: string;
  joinGuideUrl: string;
  denom: { base: string; ticker: string; decimals: number };
  securityNotice: string;
  items: ChecklistItem[];
}

export function getValidatorJoinChecklist(): ValidatorJoinChecklist {
  return {
    chainId: "fluentum-testnet-1",
    genesisSha256: "382f2f8812f71a946eea8846a3b10f6e0f6caf695a11562252571a8d43e74c89",
    releaseRef: "605875bb73ed80ef82eb17e8c28569c56a19a5f0",
    releaseTag: "testnet-1-pq-step1",
    buildCommand: "make release UPGRADE_RELEASE=pre-pq-step2",
    binarySha256: "bf647c84b4a49e1c91127f02ede094e6ef97013f4b30c4e8ae77caf4018a1ab8",
    publicEndpoint: "https://seed.fluentum.tech",
    faucetUrl: "https://fluentum.tech/faucet.html",
    joinGuideUrl: "https://fluentum.tech/join.html",
    denom: { base: "uflumx", ticker: "FLUM", decimals: 6 },
    securityNotice:
      "This kit is strictly read-only and NEVER handles validator keys. Keep priv_validator_key.json, node_key.json, pq_node_key.json, and keyring files exclusively on the validator VM (mode 0600). Never copy keys off the VM or pass them into monitoring or MCP tools.",
    items: [
      {
        id: "1-host-isolation",
        phase: "prepare",
        title: "Provision a dedicated validator host with private RPC/REST/gRPC",
        details:
          "Use a dedicated Linux x86-64 server (4 vCPU, 16 GB RAM, 200 GB SSD). Keep RPC (26657), REST (1317), gRPC (9090), and Prometheus (26660) bound to localhost or a private network. The node needs outbound TCP to seed.fluentum.tech:26656; inbound TCP 26656 is optional.",
        verification: "ss -tlnp | grep -E '26656|26657|1317|9090'",
      },
      {
        id: "2-build-binary",
        phase: "build",
        title: "Build fluentumd from the current PQ Step 1 release",
        details:
          "Before joining, check https://fluentum.tech/join.html for the current build. As of Jan 1, 2027, every validator runs PQ Step 1, tag testnet-1-pq-step1, commit 605875bb73ed80ef82eb17e8c28569c56a19a5f0 (branch release/pq-step1). Clone https://github.com/fluentum-chain/fluentum, check out that tag, run python3 scripts/prepare-hybrid-fork.py check, then make release UPGRADE_RELEASE=pre-pq-step2. Stop unless the linux/amd64 binary SHA-256 is bf647c84b4a49e1c91127f02ede094e6ef97013f4b30c4e8ae77caf4018a1ab8. Do not use superseded releases, main, or the retired scripts/join-testnet.sh.",
        verification: "git clone https://github.com/fluentum-chain/fluentum\ncd fluentum\ngit checkout testnet-1-pq-step1\ngit rev-parse HEAD # must print 605875bb73ed80ef82eb17e8c28569c56a19a5f0\npython3 scripts/prepare-hybrid-fork.py check\nmake release UPGRADE_RELEASE=pre-pq-step2\necho \"bf647c84b4a49e1c91127f02ede094e6ef97013f4b30c4e8ae77caf4018a1ab8 build/release/fluentumd-linux-amd64\" | sha256sum -c",
      },
      {
        id: "3-genesis-verify",
        phase: "prepare",
        title: "Fetch genesis.json and verify SHA-256",
        details:
          "Initialize a fresh node home with fluentumd init my-moniker --chain-id fluentum-testnet-1 --consensus-key-algo hybrid_ed25519_ml_dsa_65. Download genesis.json from https://fluentum.tech/genesis.json and confirm its SHA-256 matches 382f2f8812f71a946eea8846a3b10f6e0f6caf695a11562252571a8d43e74c89 (published at https://fluentum.tech/genesis.sha256). Use goleveldb; pebbledb is not supported on this testnet.",
        verification: "sha256sum ~/.fluentum/config/genesis.json",
      },
      {
        id: "4-key-hygiene",
        phase: "keys",
        title: "Generate consensus and operator keys locally on the validator VM",
        details:
          "Consensus keys must use the hybrid Ed25519 + ML-DSA-65 scheme. The operator account defaults to secp256k1 with coin type 118; use the file or os keyring backend on a server, not test. Set mode 0600 on priv_validator_key.json, node_key.json, pq_node_key.json, and keyring files. Never copy private keys off the VM and never run the same validator key on two machines.",
        verification: "stat -c '%a %n' ~/.fluentum/config/priv_validator_key.json ~/.fluentum/config/node_key.json",
      },
      {
        id: "5-sync-node",
        phase: "sync",
        title: "Require the hybrid handshake and sync before submitting create-validator",
        details:
          "The hybrid ML-KEM-768 + X25519 P2P handshake is required: a classical node is refused by every peer. Under [p2p] in config.toml, set handshake = \"hybrid-required\", pq_identity_mode = \"pq-identity-preferred\", and pq_node_key = \"config/pq_node_key.json\". Under [consensus], set pq_shadow_verify = true. Configure persistent peers/seeds from https://fluentum.tech/join.html, set minimum-gas-prices = \"0.1uflumx\" in app.toml, start fluentumd, and wait until catching_up is false before creating the validator. After state sync, also compare your height with the seed and wait until they are within about 10 blocks.",
        verification: "grep -n '^handshake =\\|^pq_identity_mode =\\|^pq_node_key =\\|^pq_shadow_verify =' ~/.fluentum/config/config.toml\ncurl -fsS http://127.0.0.1:26657/status",
      },
      {
        id: "6-fund-and-stake",
        phase: "stake",
        title: "Fund operator account with test FLUM and submit create-validator",
        details:
          "Request test FLUM yourself from https://fluentum.tech/faucet.html (10 FLUM per 24h; test FLUM has no value). A 5 FLUM self-stake is enough to join. Follow https://fluentum.tech/join.html to submit fluentumd tx staking create-validator with --chain-id fluentum-testnet-1 --gas auto --gas-adjustment 1.5 --gas-prices 0.1uflumx.",
        verification: "fluentum-validator-kit health --validator <fluvaloper1...>",
      },
      {
        id: "7-upgrade-discipline",
        phase: "upgrade",
        title: "Never swap upgrade binaries before the scheduled halt height",
        details:
          "PQ Step 2a is planned for height 616000, estimated Thu Jan 7, 2027 around 14:07 WIB (07:07 UTC); check the live estimate with fluentum-validator-kit health. " +
          PQ_STEP2A_CONDITION +
          " Keep running testnet-1-pq-step1 until your node halts. Stage and verify the testnet-1-pq-step2a binary (commit e460c7f00aad47fa54881e5f2cb00fc54b2f8877) separately, but do NOT install it before height 616000: starting it early prevents the node from starting. After the halt writes data/upgrade-info.json, stop the service, back up data/ and your binary, then install the verified Step 2a binary and start the service.",
        verification: "fluentum-validator-kit health --json",
      },
    ],
  };
}

export function formatChecklistMarkdown(checklist: ValidatorJoinChecklist): string {
  const lines: string[] = [
    `# Fluentum Validator Join Checklist (${checklist.chainId})`,
    "",
    `- **Chain ID:** \`${checklist.chainId}\``,
    `- **Genesis SHA-256:** \`${checklist.genesisSha256}\``,
    `- **Release Ref:** \`${checklist.releaseRef}\``,
    `- **Public RPC/REST:** ${checklist.publicEndpoint}`,
    `- **Join Guide:** ${checklist.joinGuideUrl}`,
    `- **Faucet:** ${checklist.faucetUrl}`,
    `- **Denom:** \`${checklist.denom.base}\` (1 ${checklist.denom.ticker} = 10^${checklist.denom.decimals} ${checklist.denom.base})`,
    "",
    `> **Security:** ${checklist.securityNotice}`,
    "",
  ];
  for (const item of checklist.items) {
    lines.push(`## [${item.phase.toUpperCase()}] ${item.id}: ${item.title}`);
    lines.push(item.details);
    if (item.verification) {
      lines.push(`\`\`\`bash\n${item.verification}\n\`\`\``);
    }
    lines.push("");
  }
  return lines.join("\n");
}
