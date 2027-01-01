import assert from "node:assert/strict";
import { hexToBech32 } from "../bech32.js";

export function makeJsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

export const SAMPLE_HEX_ADDR = "21BFDA9B0CEBBF9F6EA36A78E12CA7D2BB5A93EB";
export const SAMPLE_CONS_ADDR = hexToBech32("fluvalcons", SAMPLE_HEX_ADDR);
export const SAMPLE_PUBKEY_B64 = "AQEAABlGIUVUBAU4CwhkiJBU";
export const SAMPLE_TX_HASH = "A".repeat(64);

export function buildMockFetch(options?: {
  restUpgradeBlocked?: boolean;
  missedBlocks?: number;
  jailed?: boolean;
  catchingUp?: boolean;
  latestBlockTime?: string;
}) {
  const restUpgradeBlocked = options?.restUpgradeBlocked ?? false;
  const missedBlocks = options?.missedBlocks ?? 0;
  const jailed = options?.jailed ?? false;
  const catchingUp = options?.catchingUp ?? false;
  const latestBlockTime = options?.latestBlockTime ?? "2027-01-01T02:00:00Z";

  return async (input: string | URL, init?: RequestInit): Promise<Response> => {
    assert.equal((init?.method ?? "GET").toUpperCase(), "GET");
    const u = new URL(String(input));
    const p = u.pathname;

    if (p === "/status") {
      return makeJsonResponse({
        result: {
          node_info: { network: "fluentum-testnet-1", moniker: "fluentum-seed", id: "node123", version: "0.39.0" },
          sync_info: {
            latest_block_height: "412200",
            latest_block_time: latestBlockTime,
            latest_block_hash: "HASH412200",
            earliest_block_height: "1",
            catching_up: catchingUp,
          },
        },
      });
    }
    if (p === "/blockchain") {
      return makeJsonResponse({
        result: {
          last_height: "412200",
          block_metas: [
            { block_id: { hash: "H200" }, header: { height: "412200", time: "2027-01-01T02:00:04Z", proposer_address: "P1" }, num_txs: "1" },
            { block_id: { hash: "H199" }, header: { height: "412199", time: "2027-01-01T02:00:02Z", proposer_address: "P2" }, num_txs: "0" },
            { block_id: { hash: "H198" }, header: { height: "412198", time: "2027-01-01T02:00:00Z", proposer_address: "P1" }, num_txs: "0" },
          ],
        },
      });
    }
    if (p === "/cosmos/base/tendermint/v1beta1/blocks/latest") {
      return makeJsonResponse({
        block_id: { hash: "LATESTHASH" },
        block: {
          header: { height: "412200", time: latestBlockTime, chain_id: "fluentum-testnet-1", proposer_address: "P1" },
          data: { txs: ["tx1"] },
          last_commit: { signatures: [{}, {}, {}] },
        },
      });
    }
    if (p === "/cosmos/base/tendermint/v1beta1/blocks/412100") {
      return makeJsonResponse({
        block_id: { hash: "H412100" },
        block: {
          header: { height: "412100", time: "2027-01-01T01:56:40Z", chain_id: "fluentum-testnet-1", proposer_address: "P1" },
          data: { txs: [] },
          last_commit: { signatures: [{}, {}, {}] },
        },
      });
    }
    if (p === `/cosmos/tx/v1beta1/txs/${SAMPLE_TX_HASH}`) {
      return makeJsonResponse({
        tx: { body: { memo: "test-memo", messages: [{ "@type": "/cosmos.gov.v1.MsgVote" }] } },
        tx_response: {
          txhash: SAMPLE_TX_HASH,
          height: "412195",
          timestamp: "2027-01-01T01:59:50Z",
          code: 0,
          gas_wanted: "100000",
          gas_used: "54321",
          raw_log: "",
        },
      });
    }
    if (p === "/cosmos/tx/v1beta1/txs") {
      return makeJsonResponse({
        total: "1",
        txs: [{ body: { memo: "m", messages: [{ "@type": "/cosmos.bank.v1beta1.MsgSend" }] } }],
        tx_responses: [
          {
            txhash: SAMPLE_TX_HASH,
            height: "412195",
            timestamp: "2027-01-01T01:59:50Z",
            code: 0,
            gas_wanted: "100000",
            gas_used: "50000",
            raw_log: "",
          },
        ],
      });
    }
    if (p === "/cosmos/auth/v1beta1/accounts/flu1nhxudv642tcf266var08frtys82wmgs5kzk49f") {
      return makeJsonResponse({
        account: {
          "@type": "/cosmos.auth.v1beta1.BaseAccount",
          address: "flu1nhxudv642tcf266var08frtys82wmgs5kzk49f",
          account_number: "7",
          sequence: "12",
          pub_key: { "@type": "/fluentum.crypto.hybrid.v1.PubKey", key: SAMPLE_PUBKEY_B64 },
        },
      });
    }
    if (p === "/cosmos/bank/v1beta1/balances/flu1nhxudv642tcf266var08frtys82wmgs5kzk49f") {
      return makeJsonResponse({
        balances: [{ denom: "uflumx", amount: "10500000" }],
      });
    }
    if (p === "/cosmos/staking/v1beta1/validators") {
      return makeJsonResponse({
        validators: [
          {
            operator_address: "fluvaloper1qa4kr4j36ljzyc3h3zywrf4yrse53je43phj6n",
            consensus_pubkey: { "@type": "/fluentum.crypto.hybrid.v1.PubKey", key: SAMPLE_PUBKEY_B64 },
            jailed,
            status: jailed ? "BOND_STATUS_UNBONDING" : "BOND_STATUS_BONDED",
            tokens: "1000000000000",
            description: { moniker: "val-1" },
            commission: { commission_rates: { rate: "0.100000000000000000" } },
          },
        ],
      });
    }
    if (p === "/cosmos/staking/v1beta1/pool") {
      return makeJsonResponse({ pool: { bonded_tokens: "4000000000000", not_bonded_tokens: "1000000" } });
    }
    if (p === "/validators") {
      return makeJsonResponse({
        result: {
          validators: [
            {
              address: SAMPLE_HEX_ADDR,
              pub_key: { type: "cometbft/PubKeyHybridEd25519MlDsa65", value: SAMPLE_PUBKEY_B64 },
            },
          ],
        },
      });
    }
    if (p === "/cosmos/slashing/v1beta1/signing_infos") {
      return makeJsonResponse({
        info: [
          {
            address: SAMPLE_CONS_ADDR,
            start_height: "1",
            index_offset: "412200",
            jailed_until: "1970-01-01T00:00:00Z",
            tombstoned: false,
            missed_blocks_counter: String(missedBlocks),
          },
        ],
      });
    }
    if (p === "/cosmos/slashing/v1beta1/params") {
      return makeJsonResponse({
        params: {
          signed_blocks_window: "100",
          min_signed_per_window: "0.500000000000000000",
          downtime_jail_duration: "600s",
          slash_fraction_double_sign: "0.050000000000000000",
          slash_fraction_downtime: "0.010000000000000000",
        },
      });
    }
    if (p === "/cosmos/gov/v1/proposals") {
      return makeJsonResponse({
        proposals: [
          {
            id: "3",
            title: "PQ Step 2a upgrade",
            summary: "Enable pure ML-DSA-65",
            status: "PROPOSAL_STATUS_VOTING_PERIOD",
            submit_time: "2026-12-30T00:00:00Z",
            deposit_end_time: "2026-12-31T00:00:00Z",
            voting_start_time: "2026-12-30T00:00:00Z",
            voting_end_time: "2027-01-03T00:00:00Z",
            messages: [
              {
                "@type": "/cosmos.upgrade.v1beta1.MsgSoftwareUpgrade",
                plan: { name: "pq-step2-enable-pure", height: "616000", info: "{}" },
              },
            ],
            final_tally_result: { yes_count: "100", abstain_count: "0", no_count: "0", no_with_veto_count: "0" },
          },
        ],
      });
    }
    if (p === "/cosmos/gov/v1/proposals/3") {
      return makeJsonResponse({
        proposal: {
          id: "3",
          title: "PQ Step 2a upgrade",
          summary: "Enable pure ML-DSA-65",
          status: "PROPOSAL_STATUS_VOTING_PERIOD",
          submit_time: "2026-12-30T00:00:00Z",
          deposit_end_time: "2026-12-31T00:00:00Z",
          voting_start_time: "2026-12-30T00:00:00Z",
          voting_end_time: "2027-01-03T00:00:00Z",
          messages: [{ "@type": "/cosmos.upgrade.v1beta1.MsgSoftwareUpgrade" }],
        },
      });
    }
    if (p === "/cosmos/gov/v1/proposals/3/tally") {
      return makeJsonResponse({
        tally: { yes_count: "3980100000000", abstain_count: "0", no_count: "0", no_with_veto_count: "0" },
      });
    }
    if (p === "/cosmos/upgrade/v1beta1/current_plan") {
      if (restUpgradeBlocked) {
        return makeJsonResponse({ error: "this route is not available on the public endpoint" }, 403);
      }
      return makeJsonResponse({
        plan: { name: "pq-step2-enable-pure", height: "616000", info: "{}" },
      });
    }
    if (p === "/abci_query") {
      return makeJsonResponse({ result: { response: { code: 0, value: "" } } });
    }
    return makeJsonResponse({ error: "not mocked", path: p }, 404);
  };
}

