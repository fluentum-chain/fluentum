import { DEFAULT_CHAIN_ID, FluentumClient, type UpgradePlanView, type ValidatorInfo } from "../client.js";
import { isValidBlockTime, PQ_STEP2A_CONDITION } from "../validation.js";

export type CheckSeverity = "OK" | "WARN" | "CRITICAL";

export interface HealthCheckItem {
  name: string;
  status: CheckSeverity;
  summary: string;
  details: Record<string, unknown>;
}

export interface HealthCheckThresholds {
  blockStaleWarnSeconds: number;
  blockStaleCritSeconds: number;
  missedBlocksWarnRatio: number;
  missedBlocksCritRatio: number;
  upgradeWarnHours: number;
  upgradeCritHours: number;
}

export const DEFAULT_HEALTH_THRESHOLDS: HealthCheckThresholds = {
  blockStaleWarnSeconds: 30,
  blockStaleCritSeconds: 120,
  missedBlocksWarnRatio: 0.1,
  missedBlocksCritRatio: 0.5,
  upgradeWarnHours: 48,
  upgradeCritHours: 12,
};

export interface ValidatorHealthReport {
  checkedAtUtc: string;
  endpoint: { rpcUrl: string; restUrl: string };
  chainId: string;
  latestBlockHeight: number;
  latestBlockTime: string;
  overallStatus: CheckSeverity;
  exitCode: 0 | 1 | 2;
  targetValidatorQuery: string | null;
  checks: HealthCheckItem[];
}

function worstStatus(statuses: CheckSeverity[]): CheckSeverity {
  if (statuses.includes("CRITICAL")) return "CRITICAL";
  if (statuses.includes("WARN")) return "WARN";
  return "OK";
}

function severityToExitCode(status: CheckSeverity): 0 | 1 | 2 {
  if (status === "CRITICAL") return 2;
  if (status === "WARN") return 1;
  return 0;
}

function findValidator(validators: ValidatorInfo[], query: string): ValidatorInfo | null {
  const q = query.trim().toLowerCase();
  return (
    validators.find(
      (v) =>
        v.operatorAddress.toLowerCase() === q ||
        (v.consensusAddress && v.consensusAddress.toLowerCase() === q) ||
        v.moniker.toLowerCase() === q,
    ) ?? null
  );
}

export async function runValidatorHealthCheck(
  client: FluentumClient,
  options?: {
    validator?: string;
    thresholds?: Partial<HealthCheckThresholds>;
    nowMs?: number;
  },
): Promise<ValidatorHealthReport> {
  const thresholds: HealthCheckThresholds = {
    ...DEFAULT_HEALTH_THRESHOLDS,
    ...options?.thresholds,
  };
  const nowMs = options?.nowMs ?? Date.now();
  const [status, valResult, upgrade] = await Promise.all([
    client.getChainStatus(),
    client.getValidators({ limit: 100 }),
    client.getUpgradeSchedule(100),
  ]);

  const checks: HealthCheckItem[] = [];

  // 1) Node sync & block freshness
  const latestMs = Date.parse(status.latestBlockTime);
  const blockAgeSec = Number.isFinite(latestMs) ? Math.max(0, Math.round((nowMs - latestMs) / 1000)) : null;
  let syncStatus: CheckSeverity = "OK";
  let syncSummary = `Synced at height ${status.latestBlockHeight}` + (blockAgeSec !== null ? ` (age ${blockAgeSec}s)` : "");
  if (
    !isValidBlockTime(status.latestBlockTime) ||
    !Number.isSafeInteger(status.latestBlockHeight) ||
    status.latestBlockHeight < 1 ||
    typeof status.catchingUp !== "boolean" ||
    !status.chainId
  ) {
    syncStatus = "CRITICAL";
    syncSummary = "Node status is unknown: required status fields are missing or invalid.";
  } else if (status.catchingUp) {
    syncStatus = "CRITICAL";
    syncSummary = `Node is catching up (height ${status.latestBlockHeight})`;
  } else if (blockAgeSec !== null && blockAgeSec >= thresholds.blockStaleCritSeconds) {
    syncStatus = "CRITICAL";
    syncSummary = `Latest block is stale (${blockAgeSec}s old >= ${thresholds.blockStaleCritSeconds}s)`;
  } else if (blockAgeSec !== null && blockAgeSec >= thresholds.blockStaleWarnSeconds) {
    syncStatus = "WARN";
    syncSummary = `Latest block age elevated (${blockAgeSec}s >= ${thresholds.blockStaleWarnSeconds}s)`;
  }
  checks.push({
    name: "node_synced",
    status: syncStatus,
    summary: syncSummary,
    details: {
      catchingUp: status.catchingUp,
      latestBlockHeight: status.latestBlockHeight,
      latestBlockTime: status.latestBlockTime,
      blockAgeSeconds: blockAgeSec,
      moniker: status.moniker,
    },
  });

  checks.push({
    name: "chain_id",
    status: status.chainId === DEFAULT_CHAIN_ID ? "OK" : "WARN",
    summary:
      status.chainId === DEFAULT_CHAIN_ID
        ? "Chain id is " + DEFAULT_CHAIN_ID
        : "Chain id mismatch: expected " + DEFAULT_CHAIN_ID + ", got " + (status.chainId || "unknown"),
    details: { expected: DEFAULT_CHAIN_ID, actual: status.chainId },
  });

  // 2 & 3) Validator status (bonded / jailed / tombstoned) + missed blocks
  const maxMissed = valResult.slashingParams?.maxMissedBlocksBeforeJail ?? 50;
  const warnMissed = Math.max(1, Math.floor(maxMissed * thresholds.missedBlocksWarnRatio));
  const critMissed = Math.max(warnMissed + 1, Math.floor(maxMissed * thresholds.missedBlocksCritRatio));

  if (options?.validator) {
    const target = findValidator(valResult.validators, options.validator);
    if (!target) {
      checks.push({
        name: "validator_status",
        status: "CRITICAL",
        summary: `Validator "${options.validator}" not found in staking validator set.`,
        details: { query: options.validator, totalValidators: valResult.totalValidators },
      });
    } else {
      const tombstoned = Boolean(target.signingInfo?.tombstoned);
      let vStatus: CheckSeverity = "OK";
      let vSummary = `${target.moniker || target.operatorAddress} is bonded (${target.votingPowerPercent}% voting power)`;
      if (tombstoned) {
        vStatus = "CRITICAL";
        vSummary = `${target.moniker || target.operatorAddress} is TOMBSTONED.`;
      } else if (target.jailed) {
        vStatus = "CRITICAL";
        vSummary = `${target.moniker || target.operatorAddress} is JAILED (until ${target.signingInfo?.jailedUntil ?? "unknown"}).`;
      } else if (!target.bonded) {
        vStatus = "WARN";
        vSummary = `${target.moniker || target.operatorAddress} is not bonded (${target.status}).`;
      }
      checks.push({
        name: "validator_status",
        status: vStatus,
        summary: vSummary,
        details: {
          operatorAddress: target.operatorAddress,
          consensusAddress: target.consensusAddress,
          moniker: target.moniker,
          status: target.status,
          bonded: target.bonded,
          jailed: target.jailed,
          tombstoned,
          votingPowerPercent: target.votingPowerPercent,
        },
      });

      const missed = target.signingInfo?.missedBlocksCounter ?? null;
      let mStatus: CheckSeverity = "OK";
      let mSummary =
        missed === null
          ? "Signing info unavailable for validator (consensus address could not be matched)."
          : `Missed ${missed} / ${maxMissed} blocks before jail (window ${valResult.slashingParams?.signedBlocksWindow ?? "unknown"})`;
      if (missed === null) {
        mStatus = "WARN";
      } else if (missed >= critMissed) {
        mStatus = "CRITICAL";
        mSummary = `CRITICAL missed blocks: ${missed} / ${maxMissed} (>= ${critMissed})`;
      } else if (missed >= warnMissed) {
        mStatus = "WARN";
        mSummary = `Elevated missed blocks: ${missed} / ${maxMissed} (>= ${warnMissed})`;
      }
      checks.push({
        name: "missed_blocks",
        status: mStatus,
        summary: mSummary,
        details: {
          missedBlocksCounter: missed,
          maxMissedBlocksBeforeJail: maxMissed,
          warnThreshold: warnMissed,
          critThreshold: critMissed,
          signedBlocksWindow: valResult.slashingParams?.signedBlocksWindow ?? null,
        },
      });
    }
  } else {
    // Fleet-wide check across all bonded/jailed validators
    const jailedList = valResult.validators.filter((v) => v.jailed || v.signingInfo?.tombstoned);
    const highMissed = valResult.validators.filter(
      (v) => v.bonded && v.signingInfo && v.signingInfo.missedBlocksCounter >= warnMissed,
    );
    const critMissedList = highMissed.filter(
      (v) => v.signingInfo && v.signingInfo.missedBlocksCounter >= critMissed,
    );

    checks.push({
      name: "validator_set_health",
      status: valResult.bondedValidators === 0 ? "CRITICAL" : jailedList.length > 0 ? "WARN" : "OK",
      summary: `${valResult.bondedValidators} bonded, ${valResult.jailedValidators} jailed (of ${valResult.totalValidators} total)`,
      details: {
        bondedValidators: valResult.bondedValidators,
        jailedValidators: valResult.jailedValidators,
        totalValidators: valResult.totalValidators,
        jailedOperators: jailedList.map((v) => ({
          operatorAddress: v.operatorAddress,
          moniker: v.moniker,
          tombstoned: Boolean(v.signingInfo?.tombstoned),
        })),
      },
    });

    const missingSigning = valResult.validators.filter((v) => v.bonded && !v.signingInfo);
    const signingUnavailable = missingSigning.length > 0 || valResult.dataErrors.length > 0;
    checks.push({
      name: "missed_blocks",
      status:
        critMissedList.length > 0
          ? "CRITICAL"
          : highMissed.length > 0 || signingUnavailable
            ? "WARN"
            : "OK",
      summary: signingUnavailable
        ? `Signing or slashing data is unavailable or incomplete for ${missingSigning.length} bonded validator(s); missed-block status cannot be confirmed.` +
          (highMissed.length > 0 ? ` ${highMissed.length} bonded validator(s) have >= ${warnMissed} missed blocks.` : "")
        : highMissed.length === 0
          ? `All bonded validators within missed-block threshold (< ${warnMissed} / ${maxMissed})`
          : `${highMissed.length} bonded validator(s) have >= ${warnMissed} missed blocks`,
      details: {
        maxMissedBlocksBeforeJail: maxMissed,
        warnThreshold: warnMissed,
        critThreshold: critMissed,
        affected: highMissed.map((v) => ({
          operatorAddress: v.operatorAddress,
          moniker: v.moniker,
          missedBlocksCounter: v.signingInfo?.missedBlocksCounter ?? null,
        })),
        missingSigningInfo: missingSigning.map((v) => v.operatorAddress),
        dataErrors: valResult.dataErrors,
      },
    });
  }

  if (valResult.dataErrors.length > 0) {
    checks.push({
      name: "validator_data",
      status: "WARN",
      summary: valResult.dataErrors.join(" "),
      details: { dataErrors: valResult.dataErrors },
    });
  }

  // 4) Upgrade height readiness
  const relevantPlans: UpgradePlanView[] = [
    ...(upgrade.activePlan ? [upgrade.activePlan] : []),
    ...upgrade.pendingGovernanceUpgradeProposals,
  ];
  let upgStatus: CheckSeverity = "OK";
  let upgSummary = "No scheduled or pending software upgrades.";
  if (upgrade.status === "unknown" || upgrade.dataErrors.length > 0) {
    upgStatus = "WARN";
    upgSummary = "Upgrade status unknown: " + (upgrade.dataErrors.join(" ") || "upgrade data could not be read.");
  }
  if (relevantPlans.length > 0) {
    const unknownMessage = upgrade.status === "unknown" || upgrade.dataErrors.length > 0 ? upgSummary : null;
    const nearest = [...relevantPlans].sort((a, b) => a.blocksRemaining - b.blocksRemaining)[0];
    const hoursRemaining =
      nearest.estimatedSecondsRemaining !== null
        ? Number((nearest.estimatedSecondsRemaining / 3600).toFixed(1))
        : null;
    const isActive = nearest === upgrade.activePlan;
    if (isActive && hoursRemaining !== null && hoursRemaining <= thresholds.upgradeCritHours) {
      upgStatus = "CRITICAL";
    } else if (hoursRemaining !== null && hoursRemaining <= thresholds.upgradeWarnHours) {
      upgStatus = "WARN";
    } else if (isActive) {
      upgStatus = "WARN";
    }
    upgSummary = `${isActive ? "Active" : "Pending gov"} upgrade "${nearest.name}" at height ${nearest.height} (${nearest.blocksRemaining} blocks remaining${hoursRemaining !== null ? `, ~${hoursRemaining}h, ETA ${nearest.estimatedTimeUtc}` : ""}). Do NOT install the new binary before halt height.`;
    if (nearest.name === "pq-step2-enable-pure") upgSummary += " " + PQ_STEP2A_CONDITION;
    if (unknownMessage !== null) {
      upgStatus = worstStatus([upgStatus, "WARN"]);
      upgSummary = unknownMessage + " " + upgSummary;
    }
  }

  checks.push({
    name: "upgrade_readiness",
    status: upgStatus,
    summary: upgSummary,
    details: {
      upgradeStatus: upgrade.status,
      dataErrors: upgrade.dataErrors,
      notes: upgrade.notes,
      averageBlockTimeSeconds: upgrade.averageBlockTimeSeconds,
      activePlan: upgrade.activePlan,
      pendingGovernanceUpgradeProposals: upgrade.pendingGovernanceUpgradeProposals,
    },
  });

  const overallStatus = worstStatus(checks.map((c) => c.status));
  return {
    checkedAtUtc: new Date(nowMs).toISOString(),
    endpoint: { rpcUrl: client.rpcUrl, restUrl: client.restUrl },
    chainId: status.chainId,
    latestBlockHeight: status.latestBlockHeight,
    latestBlockTime: status.latestBlockTime,
    overallStatus,
    exitCode: severityToExitCode(overallStatus),
    targetValidatorQuery: options?.validator ?? null,
    checks,
  };
}
