/**
 * Fluentum validator join checklist, grounded in fluentum-chain/fluentum docs:
 * - README.md
 * - docs/fluentum-testnet-1-genesis.md
 * - docs/gcp-validators.md
 * - docs/pq-step2-upgrades.md
 *
 * Strictly informational: never handles, reads, or generates validator keys.
 */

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
    releaseRef: "15b66137f46b87940fcc15bb4da8262b2282eaca",
    publicEndpoint: "https://seed.fluentum.tech",
    faucetUrl: "https://fluentum.tech/faucet.html",
    joinGuideUrl: "https://fluentum.tech/join.html",
    denom: { base: "uflumx", ticker: "FLUM", decimals: 6 },
    securityNotice:
      "This kit is strictly read-only and NEVER handles validator keys. Keep priv_validator_key.json, node_key.json, and keyring-test/ exclusively on the validator VM (mode 0600). Never copy keys off the VM or pass them into monitoring or MCP tools.",
    items: [
      {
        id: "1-host-isolation",
        phase: "prepare",
        title: "Provision a dedicated validator host with private RPC/REST/gRPC",
        details:
          "Run one validator per Debian/Linux VM. Keep RPC (26657), REST (1317), and gRPC (9090) bound to localhost or private VPC only; expose P2P (26656) to peers/sentries.",
        verification: "ss -tlnp | grep -E '26656|26657|1317|9090'",
      },
      {
        id: "2-build-binary",
        phase: "build",
        title: "Build fluentumd from the live testnet release ref",
        details:
          "Clone https://github.com/fluentum-chain/fluentum, check out the live consensus release ref (15b66137f46b87940fcc15bb4da8262b2282eaca), build the binary, and verify its SHA-256 against the published release checksum.",
        verification: "fluentumd version && sha256sum $(which fluentumd)",
      },
      {
        id: "3-genesis-verify",
        phase: "prepare",
        title: "Fetch genesis.json and verify SHA-256",
        details:
          "Download genesis.json for fluentum-testnet-1 and confirm its SHA-256 matches 382f2f8812f71a946eea8846a3b10f6e0f6caf695a11562252571a8d43e74c89 (published at https://fluentum.tech/genesis.sha256).",
        verification: "sha256sum ~/.fluentum/config/genesis.json",
      },
      {
        id: "4-key-hygiene",
        phase: "keys",
        title: "Generate consensus and operator keys locally on the validator VM",
        details:
          "Consensus keys use the hybrid Ed25519 + ML-DSA-65 scheme. P2P node keys stay Ed25519 (with optional hybrid ML-KEM-768 + X25519 P2P transport encryption). Set mode 0600 on priv_validator_key.json, node_key.json, and keyring files. Never copy private keys off the VM.",
        verification: "stat -c '%a %n' ~/.fluentum/config/priv_validator_key.json ~/.fluentum/config/node_key.json",
      },
      {
        id: "5-sync-node",
        phase: "sync",
        title: "Sync full node to latest height before submitting create-validator",
        details:
          "Configure persistent peers/seeds from https://fluentum.tech/join.html, start fluentumd, and wait until catching_up is false before creating the validator.",
        verification: "fluentum-validator-kit health --endpoint http://127.0.0.1:26657",
      },
      {
        id: "6-fund-and-stake",
        phase: "stake",
        title: "Fund operator account with test FLUM and submit create-validator",
        details:
          "Request test FLUM from https://fluentum.tech/faucet.html (10 FLUM per 24h; test FLUM has no value). Use gas flags (--gas auto --gas-adjustment 1.5 --gas-prices 0.1uflumx) when submitting create-validator on fluentum-testnet-1.",
        verification: "fluentum-validator-kit health --validator <fluvaloper1...>",
      },
      {
        id: "7-upgrade-discipline",
        phase: "upgrade",
        title: "Never swap upgrade binaries before the scheduled halt height",
        details:
          "For coordinated upgrades (such as PQ Step 2a pq-step2-enable-pure at height 616000), do NOT install the new upgrade binary ahead of the halt height: x/upgrade halts early with BINARY UPDATED BEFORE TRIGGER if the handler is present before the plan height. Monitor upgrade ETA with fluentum-validator-kit health.",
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
