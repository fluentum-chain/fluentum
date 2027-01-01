import { hexToBech32 } from "./bech32.js";
import { assertReadOnlyRequest } from "./readonly-guard.js";
import {
  decodeAbciUpgrade,
  errorText,
  isObject,
  isValidBlockTime,
  nonNegativeInt,
  PQ_STEP2A_CONDITION,
  validatedPlan,
  type RawUpgradePlan,
} from "./validation.js";

export const DEFAULT_ENDPOINT = "https://seed.fluentum.tech";
export const DEFAULT_CHAIN_ID = "fluentum-testnet-1";
export const DEFAULT_TIMEOUT_MS = 15_000;
export const BASE_DENOM = "uflumx";
export const DISPLAY_TICKER = "FLUM";
export const UFLUMX_PER_FLUM = 1_000_000;

export type FetchLike = (input: string | URL, init?: RequestInit) => Promise<Response>;

export interface FluentumClientConfig {
  rpcUrl?: string;
  restUrl?: string;
  timeoutMs?: number;
  fetchImpl?: FetchLike;
}

export class FluentumHttpError extends Error {
  readonly status: number;
  readonly url: string;
  readonly body: string;

  constructor(status: number, url: string, body: string) {
    super(`HTTP ${status} from ${url}: ${body.slice(0, 300)}`);
    this.name = "FluentumHttpError";
    this.status = status;
    this.url = url;
    this.body = body;
  }
}

export interface ChainStatus {
  chainId: string;
  latestBlockHeight: number;
  latestBlockTime: string;
  latestBlockHash: string;
  earliestBlockHeight: number;
  catchingUp: boolean;
  moniker: string;
  nodeId: string;
  cometVersion: string;
}

export interface BlockSummary {
  height: number;
  hash: string;
  time: string;
  chainId: string;
  proposerAddress: string;
  txCount: number;
  lastCommitSignatures: number;
}

export interface LatestBlocksResult {
  latestHeight: number;
  count: number;
  averageBlockTimeSeconds: number | null;
  blocks: Array<{
    height: number;
    hash: string;
    time: string;
    numTxs: number;
    proposerAddress: string;
  }>;
}

export interface TxSummary {
  hash: string;
  height: number;
  timestamp: string;
  code: number;
  ok: boolean;
  gasWanted: string;
  gasUsed: string;
  memo: string;
  messageTypes: string[];
  rawLog: string;
}

export interface SearchTxsResult {
  query: string;
  total: number;
  count: number;
  txs: TxSummary[];
}

export interface BalanceEntry {
  denom: string;
  amount: string;
  formatted?: string;
}

export interface AccountInfo {
  address: string;
  exists: boolean;
  accountType: string | null;
  accountNumber: string | null;
  sequence: string | null;
  pubKeyType: string | null;
  balances: BalanceEntry[];
}

export interface ValidatorSigningInfo {
  consensusAddress: string;
  startHeight: number;
  indexOffset: number;
  jailedUntil: string;
  tombstoned: boolean;
  missedBlocksCounter: number;
}

export interface SlashingParams {
  signedBlocksWindow: number;
  minSignedPerWindow: number;
  maxMissedBlocksBeforeJail: number;
  downtimeJailDuration: string;
  slashFractionDoubleSign: string;
  slashFractionDowntime: string;
}

export interface ValidatorInfo {
  operatorAddress: string;
  consensusAddress: string | null;
  moniker: string;
  status: string;
  bonded: boolean;
  jailed: boolean;
  tokens: string;
  tokensFlum: string;
  votingPowerPercent: number;
  commissionRate: string;
  consensusPubKeyType: string;
  signingInfo: ValidatorSigningInfo | null;
}

export interface ValidatorsResult {
  dataErrors: string[];
  totalValidators: number;
  bondedValidators: number;
  jailedValidators: number;
  bondedTokens: string;
  notBondedTokens: string;
  slashingParams: SlashingParams | null;
  validators: ValidatorInfo[];
  unmatchedSigningInfos: ValidatorSigningInfo[];
}

export interface ProposalTally {
  yesCount: string;
  abstainCount: string;
  noCount: string;
  noWithVetoCount: string;
}

export interface ProposalSummary {
  id: string;
  title: string;
  summary: string;
  status: string;
  submitTime: string;
  depositEndTime: string;
  votingStartTime: string;
  votingEndTime: string;
  messageTypes: string[];
  finalTally: ProposalTally | null;
}

export interface ProposalDetail extends ProposalSummary {
  liveTally: ProposalTally | null;
  messages: unknown[];
}

export interface UpgradePlanView {
  name: string;
  height: number;
  info: string;
  source: "rest_current_plan" | "abci_current_plan" | "gov_proposal";
  proposalId?: string;
  proposalStatus?: string;
  blocksRemaining: number;
  estimatedSecondsRemaining: number | null;
  estimatedTimeUtc: string | null;
}

export interface UpgradeScheduleResult {
  status: "scheduled" | "pending" | "none" | "unknown";
  dataErrors: string[];
  chainId: string;
  currentHeight: number;
  currentBlockTime: string;
  averageBlockTimeSeconds: number | null;
  sampleBlockSpan: number;
  restCurrentPlanAvailable: boolean;
  activePlan: UpgradePlanView | null;
  pendingGovernanceUpgradeProposals: UpgradePlanView[];
  notes: string[];
}

export function formatUflumxAsFlum(amount: string): string {
  const clean = amount.trim();
  if (!/^\d+$/.test(clean)) return clean;
  const big = BigInt(clean);
  const whole = big / BigInt(UFLUMX_PER_FLUM);
  const frac = (big % BigInt(UFLUMX_PER_FLUM)).toString().padStart(6, "0").replace(/0+$/, "");
  return frac.length > 0 ? `${whole}.${frac} ${DISPLAY_TICKER}` : `${whole} ${DISPLAY_TICKER}`;
}

function trimTrailingSlash(url: string): string {
  return url.replace(/\/+$/, "");
}

function parseIntSafe(value: unknown, fallback = 0): number {
  const n = Number.parseInt(String(value ?? ""), 10);
  return Number.isFinite(n) ? n : fallback;
}

function parseFloatSafe(value: unknown, fallback = 0): number {
  const n = Number.parseFloat(String(value ?? ""));
  return Number.isFinite(n) ? n : fallback;
}

export function createClientFromEnv(overrides?: Partial<FluentumClientConfig>): FluentumClient {
  const shared = process.env.FLUENTUM_ENDPOINT?.trim() || DEFAULT_ENDPOINT;
  const rpcUrl = overrides?.rpcUrl?.trim() || process.env.FLUENTUM_RPC_URL?.trim() || shared;
  const restUrl = overrides?.restUrl?.trim() || process.env.FLUENTUM_REST_URL?.trim() || shared;
  const envTimeout = process.env.FLUENTUM_TIMEOUT_MS
    ? Number.parseInt(process.env.FLUENTUM_TIMEOUT_MS, 10)
    : DEFAULT_TIMEOUT_MS;
  const timeoutMs =
    overrides?.timeoutMs ?? (Number.isFinite(envTimeout) && envTimeout > 0 ? envTimeout : DEFAULT_TIMEOUT_MS);

  return new FluentumClient({
    rpcUrl,
    restUrl,
    timeoutMs,
    fetchImpl: overrides?.fetchImpl,
  });
}

export class FluentumClient {
  readonly rpcUrl: string;
  readonly restUrl: string;
  readonly timeoutMs: number;
  private readonly fetchImpl: FetchLike;

  constructor(config: FluentumClientConfig = {}) {
    this.rpcUrl = trimTrailingSlash(config.rpcUrl ?? DEFAULT_ENDPOINT);
    this.restUrl = trimTrailingSlash(config.restUrl ?? DEFAULT_ENDPOINT);
    this.timeoutMs = config.timeoutMs ?? DEFAULT_TIMEOUT_MS;
    this.fetchImpl = config.fetchImpl ?? globalThis.fetch.bind(globalThis);

    // Validate base URLs immediately against the read-only guard.
    assertReadOnlyRequest(this.rpcUrl, "GET");
    assertReadOnlyRequest(this.restUrl, "GET");
  }

  private async getJson<T>(baseUrl: string, path: string, query?: Record<string, string | number | undefined>): Promise<T> {
    const url = new URL(baseUrl + (path.startsWith("/") ? path : "/" + path));
    if (query) {
      for (const [k, v] of Object.entries(query)) {
        if (v !== undefined && v !== "") {
          url.searchParams.set(k, String(v));
        }
      }
    }

    assertReadOnlyRequest(url, "GET");

    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), this.timeoutMs);
    try {
      const res = await this.fetchImpl(url.toString(), {
        method: "GET",
        headers: { Accept: "application/json" },
        signal: controller.signal,
        redirect: "error",
      });
      if ((res.status >= 300 && res.status < 400) || res.type === "opaqueredirect" || res.redirected) {
        await res.body?.cancel();
        throw new Error("HTTP redirects are forbidden: this client only queries the configured endpoint.");
      }
      const text = await res.text();
      if (!res.ok) {
        throw new FluentumHttpError(res.status, url.toString(), text);
      }
      return JSON.parse(text) as T;
    } finally {
      clearTimeout(timer);
    }
  }

  async getChainStatus(): Promise<ChainStatus> {
    const data = await this.getJson<any>(this.rpcUrl, "/status");
    if (!isObject(data)) throw new Error("Malformed /status response: expected an object.");
    if (data.error != null) throw new Error("JSON-RPC error returned by /status.");
    const result = data.result;
    if (!isObject(result) || !isObject(result.node_info) || !isObject(result.sync_info)) {
      throw new Error("Malformed /status response: missing node_info or sync_info.");
    }
    const nodeInfo = result.node_info;
    const syncInfo = result.sync_info;
    if (typeof nodeInfo.network !== "string" || nodeInfo.network.trim() === "") {
      throw new Error("Malformed /status response: missing chain id.");
    }
    const height = nonNegativeInt(syncInfo.latest_block_height);
    if (height === null || height < 1) {
      throw new Error("Malformed /status response: latest_block_height must be a positive integer.");
    }
    if (!isValidBlockTime(syncInfo.latest_block_time)) {
      throw new Error("Malformed /status response: missing or invalid latest_block_time.");
    }
    if (typeof syncInfo.catching_up !== "boolean") {
      throw new Error("Malformed /status response: catching_up must be a boolean.");
    }
    return {
      chainId: nodeInfo.network,
      latestBlockHeight: height,
      latestBlockTime: syncInfo.latest_block_time,
      latestBlockHash: String(syncInfo.latest_block_hash ?? ""),
      earliestBlockHeight: parseIntSafe(syncInfo.earliest_block_height),
      catchingUp: syncInfo.catching_up,
      moniker: String(nodeInfo.moniker ?? ""),
      nodeId: String(nodeInfo.id ?? ""),
      cometVersion: String(nodeInfo.version ?? ""),
    };
  }

  async getBlock(height?: number): Promise<BlockSummary> {
    if (height !== undefined && (!Number.isInteger(height) || height < 1)) {
      throw new Error(`Invalid block height: ${height}. Expected a positive integer.`);
    }
    const path =
      height === undefined
        ? "/cosmos/base/tendermint/v1beta1/blocks/latest"
        : `/cosmos/base/tendermint/v1beta1/blocks/${height}`;
    const data = await this.getJson<any>(this.restUrl, path);
    const block = data?.block ?? {};
    const header = block.header ?? {};
    const txs = Array.isArray(block.data?.txs) ? block.data.txs : [];
    const sigs = Array.isArray(block.last_commit?.signatures) ? block.last_commit.signatures : [];
    return {
      height: parseIntSafe(header.height),
      hash: String(data?.block_id?.hash ?? ""),
      time: String(header.time ?? ""),
      chainId: String(header.chain_id ?? ""),
      proposerAddress: String(header.proposer_address ?? ""),
      txCount: txs.length,
      lastCommitSignatures: sigs.length,
    };
  }

  async getLatestBlocks(count = 10): Promise<LatestBlocksResult> {
    const clamped = Math.max(1, Math.min(20, Math.floor(count)));
    const status = await this.getChainStatus();
    const maxHeight = status.latestBlockHeight;
    const minHeight = Math.max(1, maxHeight - clamped + 1);
    const data = await this.getJson<any>(this.rpcUrl, "/blockchain", {
      minHeight,
      maxHeight,
    });
    const metas: any[] = Array.isArray(data?.result?.block_metas) ? data.result.block_metas : [];
    const blocks = metas
      .map((m) => ({
        height: parseIntSafe(m?.header?.height),
        hash: String(m?.block_id?.hash ?? ""),
        time: String(m?.header?.time ?? ""),
        numTxs: parseIntSafe(m?.num_txs),
        proposerAddress: String(m?.header?.proposer_address ?? ""),
      }))
      .sort((a, b) => b.height - a.height);

    let averageBlockTimeSeconds: number | null = null;
    if (blocks.length >= 2) {
      const newest = blocks[0];
      const oldest = blocks[blocks.length - 1];
      const spanBlocks = newest.height - oldest.height;
      const tNew = Date.parse(newest.time);
      const tOld = Date.parse(oldest.time);
      if (spanBlocks > 0 && Number.isFinite(tNew) && Number.isFinite(tOld) && tNew > tOld) {
        averageBlockTimeSeconds = Number(((tNew - tOld) / 1000 / spanBlocks).toFixed(3));
      }
    }

    return {
      latestHeight: maxHeight,
      count: blocks.length,
      averageBlockTimeSeconds,
      blocks,
    };
  }

  private mapTxResponse(txResp: any, txBody?: any): TxSummary {
    const body = txBody ?? txResp?.tx?.body ?? {};
    const messages: any[] = Array.isArray(body.messages) ? body.messages : [];
    const code = parseIntSafe(txResp?.code);
    return {
      hash: String(txResp?.txhash ?? ""),
      height: parseIntSafe(txResp?.height),
      timestamp: String(txResp?.timestamp ?? ""),
      code,
      ok: code === 0,
      gasWanted: String(txResp?.gas_wanted ?? "0"),
      gasUsed: String(txResp?.gas_used ?? "0"),
      memo: String(body.memo ?? ""),
      messageTypes: messages.map((m) => String(m?.["@type"] ?? "unknown")),
      rawLog: String(txResp?.raw_log ?? "").slice(0, 500),
    };
  }

  async getTx(hash: string): Promise<TxSummary> {
    const clean = hash.trim().replace(/^0x/i, "").toUpperCase();
    if (!/^[0-9A-F]{64}$/.test(clean)) {
      throw new Error(`Invalid tx hash "${hash}". Expected a 64-character hex string.`);
    }
    const data = await this.getJson<any>(this.restUrl, `/cosmos/tx/v1beta1/txs/${clean}`);
    return this.mapTxResponse(data?.tx_response, data?.tx?.body);
  }

  async searchTxs(params: {
    query: string;
    limit?: number;
    page?: number;
    orderBy?: "ORDER_BY_ASC" | "ORDER_BY_DESC";
  }): Promise<SearchTxsResult> {
    const query = params.query.trim();
    if (!query) {
      throw new Error('searchTxs requires a non-empty Cosmos event query (e.g. "tx.height>0").');
    }
    const limit = Math.max(1, Math.min(50, Math.floor(params.limit ?? 10)));
    const page = Math.max(1, Math.floor(params.page ?? 1));
    const orderBy = params.orderBy ?? "ORDER_BY_DESC";

    const data = await this.getJson<any>(this.restUrl, "/cosmos/tx/v1beta1/txs", {
      query,
      "pagination.limit": limit,
      "pagination.offset": (page - 1) * limit,
      order_by: orderBy,
    });

    const responses: any[] = Array.isArray(data?.tx_responses) ? data.tx_responses : [];
    const bodies: any[] = Array.isArray(data?.txs) ? data.txs : [];
    const txs = responses.map((resp, idx) => this.mapTxResponse(resp, bodies[idx]?.body));
    const total = parseIntSafe(data?.total ?? data?.pagination?.total, txs.length);

    return {
      query,
      total,
      count: txs.length,
      txs,
    };
  }

  async getAccount(address: string): Promise<AccountInfo> {
    const clean = address.trim();
    if (!/^flu1[a-z0-9]{20,80}$/.test(clean)) {
      throw new Error(`Invalid Fluentum account address "${address}". Expected a bech32 address starting with "flu1".`);
    }

    const [acctResult, balResult] = await Promise.all([
      this.getJson<any>(this.restUrl, `/cosmos/auth/v1beta1/accounts/${clean}`).catch((err) => {
        if (err instanceof FluentumHttpError && err.status === 404) return null;
        throw err;
      }),
      this.getJson<any>(this.restUrl, `/cosmos/bank/v1beta1/balances/${clean}`, {
        "pagination.limit": 50,
      }),
    ]);

    const rawAcct = acctResult?.account ?? null;
    const base = rawAcct?.base_account ?? rawAcct;
    const balances: BalanceEntry[] = (Array.isArray(balResult?.balances) ? balResult.balances : []).map((b: any) => {
      const denom = String(b?.denom ?? "");
      const amount = String(b?.amount ?? "0");
      return {
        denom,
        amount,
        ...(denom === BASE_DENOM ? { formatted: formatUflumxAsFlum(amount) } : {}),
      };
    });

    return {
      address: clean,
      exists: rawAcct !== null,
      accountType: rawAcct ? String(rawAcct["@type"] ?? "unknown") : null,
      accountNumber: base?.account_number !== undefined ? String(base.account_number) : null,
      sequence: base?.sequence !== undefined ? String(base.sequence) : null,
      pubKeyType: base?.pub_key?.["@type"] ? String(base.pub_key["@type"]) : null,
      balances,
    };
  }

  async getValidators(options?: { status?: string; limit?: number }): Promise<ValidatorsResult> {
    const dataErrors: string[] = [];
    let signingFetchFailed = false;
    const limit = Math.max(1, Math.min(200, Math.floor(options?.limit ?? 100)));
    const [stakingRes, poolRes, signingRes, slashingParamsRes, rpcValsRes] = await Promise.all([
      this.getJson<any>(this.restUrl, "/cosmos/staking/v1beta1/validators", {
        status: options?.status,
        "pagination.limit": limit,
      }),
      this.getJson<any>(this.restUrl, "/cosmos/staking/v1beta1/pool").catch(() => null),
      this.getJson<any>(this.restUrl, "/cosmos/slashing/v1beta1/signing_infos", {
        "pagination.limit": limit,
      }).catch((err) => {
        dataErrors.push("Signing info unavailable (" + errorText(err) + ").");
        signingFetchFailed = true;
        return null;
      }),
      this.getJson<any>(this.restUrl, "/cosmos/slashing/v1beta1/params").catch(() => null),
      this.getJson<any>(this.rpcUrl, "/validators", { per_page: limit }).catch(() => null),
    ]);

    // Build pubkey base64 -> fluvalcons1... lookup from CometBFT RPC /validators
    const pubKeyToConsAddr = new Map<string, string>();
    const rpcVals: any[] = Array.isArray(rpcValsRes?.result?.validators) ? rpcValsRes.result.validators : [];
    for (const rv of rpcVals) {
      const hexAddr = typeof rv?.address === "string" ? rv.address : "";
      const pubVal = typeof rv?.pub_key?.value === "string" ? rv.pub_key.value : "";
      if (hexAddr && pubVal) {
        try {
          pubKeyToConsAddr.set(pubVal, hexToBech32("fluvalcons", hexAddr));
        } catch {
          // Ignore malformed address
        }
      }
    }

    const signingByCons = new Map<string, ValidatorSigningInfo>();
    let rawInfos: any[] = [];
    if (!signingFetchFailed) {
      if (!isObject(signingRes) || signingRes.error != null || !Array.isArray(signingRes.info)) {
        dataErrors.push("Signing info response is malformed.");
      } else {
        rawInfos = signingRes.info;
        if (signingRes.pagination?.next_key) {
          dataErrors.push("Signing info response is incomplete (more pages are available).");
        }
      }
    }
    for (const info of rawInfos) {
      const addr = isObject(info) && typeof info.address === "string" ? info.address : "";
      const missed = isObject(info) ? nonNegativeInt(info.missed_blocks_counter) : null;
      const startHeight = isObject(info) ? nonNegativeInt(info.start_height) : null;
      const indexOffset = isObject(info) ? nonNegativeInt(info.index_offset) : null;
      if (
        !addr ||
        missed === null ||
        startHeight === null ||
        indexOffset === null ||
        typeof info.tombstoned !== "boolean" ||
        signingByCons.has(addr)
      ) {
        dataErrors.push("Malformed signing info entry" + (addr ? " for " + addr : "") + ".");
        if (addr) signingByCons.delete(addr);
        continue;
      }
      signingByCons.set(addr, {
        consensusAddress: addr,
        startHeight,
        indexOffset,
        jailedUntil: String(info?.jailed_until ?? ""),
        tombstoned: info.tombstoned,
        missedBlocksCounter: missed,
      });
    }

    let slashingParams: SlashingParams | null = null;
    const p = isObject(slashingParamsRes) && isObject(slashingParamsRes.params) ? slashingParamsRes.params : null;
    const window = p ? nonNegativeInt(p.signed_blocks_window) : null;
    const minRaw = p?.min_signed_per_window;
    const minSigned =
      (typeof minRaw === "string" && /^\d+(?:\.\d+)?$/.test(minRaw)) || typeof minRaw === "number"
        ? Number(minRaw)
        : NaN;
    if (p && window !== null && window > 0 && Number.isFinite(minSigned) && minSigned >= 0 && minSigned <= 1) {
      slashingParams = {
        signedBlocksWindow: window,
        minSignedPerWindow: minSigned,
        maxMissedBlocksBeforeJail: Math.floor(window * (1 - minSigned)),
        downtimeJailDuration: String(p.downtime_jail_duration ?? ""),
        slashFractionDoubleSign: String(p.slash_fraction_double_sign ?? ""),
        slashFractionDowntime: String(p.slash_fraction_downtime ?? ""),
      };
    } else {
      dataErrors.push("Slashing parameters are unavailable or malformed.");
    }

    const bondedTokens = String(poolRes?.pool?.bonded_tokens ?? "0");
    const notBondedTokens = String(poolRes?.pool?.not_bonded_tokens ?? "0");
    const totalBondedNum = Number(bondedTokens) || 0;

    const matchedCons = new Set<string>();
    const rawValidators: any[] = Array.isArray(stakingRes?.validators) ? stakingRes.validators : [];
    if (!isObject(stakingRes) || !Array.isArray(stakingRes.validators)) {
      dataErrors.push("Validator list response is malformed.");
    } else if (stakingRes.pagination?.next_key) {
      dataErrors.push("Validator list response is incomplete (more pages are available).");
    }
    const validators: ValidatorInfo[] = rawValidators.filter((v) => {
      if (isObject(v)) return true;
      dataErrors.push("Malformed validator entry.");
      return false;
    }).map((v) => {
      const rawTokens = String(v?.tokens ?? "");
      const validTokens = /^\d+$/.test(rawTokens);
      const tokens = validTokens ? rawTokens : "0";
      const status = String(v?.status ?? "");
      if (
        !validTokens ||
        typeof v.jailed !== "boolean" ||
        !["BOND_STATUS_BONDED", "BOND_STATUS_UNBONDING", "BOND_STATUS_UNBONDED"].includes(status) ||
        typeof v.operator_address !== "string" ||
        v.operator_address === ""
      ) {
        dataErrors.push("Malformed validator entry" + (typeof v.operator_address === "string" ? " for " + v.operator_address : "") + ".");
      }
      const bonded = status === "BOND_STATUS_BONDED";
      const pubKeyValue = String(v?.consensus_pubkey?.key ?? "");
      const consAddr = pubKeyValue ? (pubKeyToConsAddr.get(pubKeyValue) ?? null) : null;
      const signingInfo = consAddr ? (signingByCons.get(consAddr) ?? null) : null;
      if (consAddr && signingInfo) matchedCons.add(consAddr);

      const votingPowerPercent =
        bonded && totalBondedNum > 0 ? Number(((Number(tokens) / totalBondedNum) * 100).toFixed(2)) : 0;

      return {
        operatorAddress: String(v?.operator_address ?? ""),
        consensusAddress: consAddr,
        moniker: String(v?.description?.moniker ?? ""),
        status,
        bonded,
        jailed: Boolean(v?.jailed),
        tokens,
        tokensFlum: formatUflumxAsFlum(tokens),
        votingPowerPercent,
        commissionRate: String(v?.commission?.commission_rates?.rate ?? "0"),
        consensusPubKeyType: String(v?.consensus_pubkey?.["@type"] ?? ""),
        signingInfo,
      };
    });

    validators.sort((a, b) => {
      if (a.bonded !== b.bonded) return a.bonded ? -1 : 1;
      return Number(BigInt(b.tokens) - BigInt(a.tokens));
    });

    const unmatchedSigningInfos: ValidatorSigningInfo[] = [];
    for (const [addr, info] of signingByCons.entries()) {
      if (!matchedCons.has(addr)) unmatchedSigningInfos.push(info);
    }

    return {
      dataErrors,
      totalValidators: validators.length,
      bondedValidators: validators.filter((v) => v.bonded).length,
      jailedValidators: validators.filter((v) => v.jailed).length,
      bondedTokens,
      notBondedTokens,
      slashingParams,
      validators,
      unmatchedSigningInfos,
    };
  }

  private mapTally(raw: any): ProposalTally | null {
    if (!raw) return null;
    return {
      yesCount: String(raw.yes_count ?? raw.yes ?? "0"),
      abstainCount: String(raw.abstain_count ?? raw.abstain ?? "0"),
      noCount: String(raw.no_count ?? raw.no ?? "0"),
      noWithVetoCount: String(raw.no_with_veto_count ?? raw.no_with_veto ?? "0"),
    };
  }

  private mapProposal(p: any): ProposalSummary {
    const messages: any[] = Array.isArray(p?.messages) ? p.messages : [];
    return {
      id: String(p?.id ?? ""),
      title: String(p?.title ?? ""),
      summary: String(p?.summary ?? ""),
      status: String(p?.status ?? ""),
      submitTime: String(p?.submit_time ?? ""),
      depositEndTime: String(p?.deposit_end_time ?? ""),
      votingStartTime: String(p?.voting_start_time ?? ""),
      votingEndTime: String(p?.voting_end_time ?? ""),
      messageTypes: messages.map((m) => String(m?.["@type"] ?? "unknown")),
      finalTally: this.mapTally(p?.final_tally_result),
    };
  }

  async getProposals(options?: { status?: string; limit?: number }): Promise<ProposalSummary[]> {
    const limit = Math.max(1, Math.min(100, Math.floor(options?.limit ?? 20)));
    const data = await this.getJson<any>(this.restUrl, "/cosmos/gov/v1/proposals", {
      proposal_status: options?.status,
      "pagination.limit": limit,
      "pagination.reverse": "true",
    });
    const list: any[] = Array.isArray(data?.proposals) ? data.proposals : [];
    return list.map((p) => this.mapProposal(p));
  }

  async getProposal(id: string): Promise<ProposalDetail> {
    const clean = String(id).trim();
    if (!/^\d+$/.test(clean)) {
      throw new Error(`Invalid proposal id "${id}". Expected a positive integer.`);
    }
    const [propRes, tallyRes] = await Promise.all([
      this.getJson<any>(this.restUrl, `/cosmos/gov/v1/proposals/${clean}`),
      this.getJson<any>(this.restUrl, `/cosmos/gov/v1/proposals/${clean}/tally`).catch(() => null),
    ]);
    const p = propRes?.proposal ?? {};
    const summary = this.mapProposal(p);
    return {
      ...summary,
      liveTally: this.mapTally(tallyRes?.tally),
      messages: Array.isArray(p?.messages) ? p.messages : [],
    };
  }

  private buildUpgradePlanView(
    raw: { name: string; height: number; info: string },
    source: UpgradePlanView["source"],
    currentHeight: number,
    currentBlockMs: number,
    avgBlockTimeSec: number | null,
    extra?: { proposalId?: string; proposalStatus?: string },
  ): UpgradePlanView {
    const blocksRemaining = Math.max(0, raw.height - currentHeight);
    let estimatedSecondsRemaining: number | null = null;
    let estimatedTimeUtc: string | null = null;
    if (avgBlockTimeSec !== null && avgBlockTimeSec > 0) {
      estimatedSecondsRemaining = Math.round(blocksRemaining * avgBlockTimeSec);
      if (Number.isFinite(currentBlockMs)) {
        estimatedTimeUtc = new Date(currentBlockMs + estimatedSecondsRemaining * 1000).toISOString();
      }
    }
    return {
      name: raw.name,
      height: raw.height,
      info: raw.info,
      source,
      ...(extra?.proposalId ? { proposalId: extra.proposalId } : {}),
      ...(extra?.proposalStatus ? { proposalStatus: extra.proposalStatus } : {}),
      blocksRemaining,
      estimatedSecondsRemaining,
      estimatedTimeUtc,
    };
  }

  async getUpgradeSchedule(sampleWindow = 100): Promise<UpgradeScheduleResult> {
    const status = await this.getChainStatus();
    const currentHeight = status.latestBlockHeight;
    const currentBlockMs = Date.parse(status.latestBlockTime);
    const span = Math.max(1, Math.min(1000, Math.floor(sampleWindow)));
    const earlierHeight = Math.max(1, currentHeight - span);

    let averageBlockTimeSeconds: number | null = null;
    let actualSpan = 0;
    if (currentHeight > earlierHeight) {
      try {
        const earlierBlock = await this.getBlock(earlierHeight);
        const earlierMs = Date.parse(earlierBlock.time);
        actualSpan = currentHeight - earlierBlock.height;
        if (actualSpan > 0 && Number.isFinite(currentBlockMs) && Number.isFinite(earlierMs) && currentBlockMs > earlierMs) {
          averageBlockTimeSeconds = Number(((currentBlockMs - earlierMs) / 1000 / actualSpan).toFixed(3));
        }
      } catch {
        // Leave averageBlockTimeSeconds null if historical block is pruned.
      }
    }

    const notes: string[] = [];
    const dataErrors: string[] = [];
    let restCurrentPlanAvailable = true;
    let currentPlanKnown = false;
    let activePlan: UpgradePlanView | null = null;
    const view = (
      raw: RawUpgradePlan,
      source: UpgradePlanView["source"],
      extra?: { proposalId?: string; proposalStatus?: string },
    ) => this.buildUpgradePlanView(raw, source, currentHeight, currentBlockMs, averageBlockTimeSeconds, extra);

    // 1) Standard Cosmos REST upgrade endpoint (available on private/local nodes).
    try {
      const planRes = await this.getJson<any>(this.restUrl, "/cosmos/upgrade/v1beta1/current_plan");
      if (!isObject(planRes) || planRes.error != null || !Object.prototype.hasOwnProperty.call(planRes, "plan")) {
        throw new Error("Malformed REST current_plan response");
      }
      if (planRes.plan !== null) activePlan = view(validatedPlan(planRes.plan), "rest_current_plan");
      currentPlanKnown = true;
    } catch (err) {
      restCurrentPlanAvailable = false;
      notes.push(
        "REST /cosmos/upgrade/v1beta1/current_plan returned " + errorText(err) +
        " on this endpoint; falling back to ABCI query and gov/v1 MsgSoftwareUpgrade proposals.",
      );
    }

    // 2) ABCI CurrentPlan is also authoritative, including when it returns an empty plan.
    if (!currentPlanKnown) {
      try {
        const abci = await this.getJson<any>(this.rpcUrl, "/abci_query", {
          path: '"/cosmos.upgrade.v1beta1.Query/CurrentPlan"',
        });
        const plan = decodeAbciUpgrade(abci);
        if (plan) activePlan = view(plan, "abci_current_plan");
        currentPlanKnown = true;
      } catch (err) {
        dataErrors.push("Current upgrade plan is unknown: ABCI query failed (" + errorText(err) + ").");
      }
    }

    // 3) Inspect gov/v1 proposals for software upgrades.
    const pendingGovernanceUpgradeProposals: UpgradePlanView[] = [];
    let inferredPlan: UpgradePlanView | null = null;
    try {
      const rawProps = await this.getJson<any>(this.restUrl, "/cosmos/gov/v1/proposals", {
        "pagination.limit": 50,
        "pagination.reverse": "true",
      });
      if (!isObject(rawProps) || rawProps.error != null || !Array.isArray(rawProps.proposals)) {
        throw new Error("Malformed governance proposals response");
      }
      for (const prop of rawProps.proposals) {
        if (!isObject(prop) || typeof prop.status !== "string" || !Array.isArray(prop.messages)) {
          throw new Error("Malformed governance proposal");
        }
        const propStatus: string = prop.status;
        const relevant =
          propStatus === "PROPOSAL_STATUS_PASSED" ||
          propStatus === "PROPOSAL_STATUS_VOTING_PERIOD" ||
          propStatus === "PROPOSAL_STATUS_DEPOSIT_PERIOD";
        for (const msg of prop.messages) {
          if (!isObject(msg)) throw new Error("Malformed governance proposal message");
          if (msg["@type"] !== "/cosmos.upgrade.v1beta1.MsgSoftwareUpgrade" || !relevant) continue;
          const plan = validatedPlan(msg.plan);
          if (plan.height <= currentHeight) continue;
          const proposalView = view(plan, "gov_proposal", {
            proposalId: String(prop.id ?? ""),
            proposalStatus: propStatus,
          });
          if (propStatus !== "PROPOSAL_STATUS_PASSED") {
            pendingGovernanceUpgradeProposals.push(proposalView);
          } else if (!currentPlanKnown && !inferredPlan) {
            // Historical governance data is used only when neither current-plan query succeeded.
            inferredPlan = proposalView;
          }
        }
      }
    } catch (err) {
      pendingGovernanceUpgradeProposals.length = 0;
      inferredPlan = null;
      dataErrors.push(
        "Could not query /cosmos/gov/v1/proposals for software upgrade proposals (" + errorText(err) + ").",
      );
    }
    if (!currentPlanKnown && inferredPlan) activePlan = inferredPlan;

    notes.push(...dataErrors);
    const planned: UpgradePlanView[] = [...pendingGovernanceUpgradeProposals];
    if (activePlan) planned.unshift(activePlan);
    if (planned.some((p) => p.name === "pq-step2-enable-pure")) notes.push(PQ_STEP2A_CONDITION);

    let upgradeStatus: UpgradeScheduleResult["status"];
    if (!currentPlanKnown || dataErrors.length > 0) upgradeStatus = "unknown";
    else if (activePlan) upgradeStatus = "scheduled";
    else if (pendingGovernanceUpgradeProposals.length > 0) upgradeStatus = "pending";
    else upgradeStatus = "none";

    return {
      status: upgradeStatus,
      dataErrors,
      chainId: status.chainId,
      currentHeight,
      currentBlockTime: status.latestBlockTime,
      averageBlockTimeSeconds,
      sampleBlockSpan: actualSpan,
      restCurrentPlanAvailable,
      activePlan,
      pendingGovernanceUpgradeProposals,
      notes,
    };
  }
}
