export interface RawUpgradePlan {
  name: string;
  height: number;
  info: string;
}

export function isObject(value: unknown): value is Record<string, any> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function nonNegativeInt(value: unknown): number | null {
  if (typeof value === "number") return Number.isSafeInteger(value) && value >= 0 ? value : null;
  if (typeof value !== "string" || !/^(0|[1-9]\d*)$/.test(value)) return null;
  const n = Number(value);
  return Number.isSafeInteger(n) ? n : null;
}

export function isValidBlockTime(value: unknown): value is string {
  if (typeof value !== "string") return false;
  const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$/.exec(value);
  if (!m) return false;
  const [year, month, day, hour, minute, second] = m.slice(1, 7).map(Number);
  if (month < 1 || month > 12 || day < 1 || hour > 23 || minute > 59 || second > 59) return false;
  const days = new Date(Date.UTC(year, month, 0)).getUTCDate();
  if (day > days) return false;
  const ms = Date.parse(value);
  return Number.isFinite(ms) && ms > 0;
}

export function validatedPlan(value: unknown): RawUpgradePlan {
  if (!isObject(value) || typeof value.name !== "string" || value.name.trim() === "") {
    throw new Error("Malformed upgrade plan");
  }
  const height = nonNegativeInt(value.height);
  if (height === null || height < 1) throw new Error("Malformed upgrade plan height");
  if (value.info !== undefined && value.info !== null && typeof value.info !== "string") {
    throw new Error("Malformed upgrade plan info");
  }
  return { name: value.name, height, info: value.info ?? "" };
}

interface PbField {
  field: number;
  wire: number;
  num?: bigint;
  bytes?: Uint8Array;
}

function pbFields(bytes: Uint8Array): PbField[] {
  let i = 0;
  const out: PbField[] = [];
  const varint = (): bigint => {
    let result = 0n;
    for (let shift = 0n; shift < 70n; shift += 7n) {
      if (i >= bytes.length) throw new Error("Truncated protobuf data");
      const b = bytes[i++];
      result |= BigInt(b & 127) << shift;
      if ((b & 128) === 0) return result;
    }
    throw new Error("Invalid protobuf varint");
  };
  while (i < bytes.length) {
    const tag = varint();
    const field = Number(tag >> 3n);
    const wire = Number(tag & 7n);
    if (field === 0) throw new Error("Invalid protobuf field");
    if (wire === 0) {
      out.push({ field, wire, num: varint() });
    } else if (wire === 2 || wire === 1 || wire === 5) {
      const len = wire === 2 ? Number(varint()) : wire === 1 ? 8 : 4;
      if (!Number.isSafeInteger(len) || len < 0 || i + len > bytes.length) {
        throw new Error("Truncated protobuf field");
      }
      out.push({ field, wire, bytes: bytes.subarray(i, i + len) });
      i += len;
    } else {
      throw new Error("Unsupported protobuf wire type");
    }
  }
  return out;
}

// Decodes cosmos.upgrade.v1beta1.QueryCurrentPlanResponse { Plan plan = 1 }.
export function decodeAbciUpgrade(data: unknown): RawUpgradePlan | null {
  if (!isObject(data) || data.error != null || !isObject(data.result) || !isObject(data.result.response)) {
    throw new Error("Malformed ABCI upgrade response");
  }
  const response = data.result.response;
  if (response.code !== undefined && response.code !== 0) {
    throw new Error("ABCI upgrade query returned an error");
  }
  if (!Object.prototype.hasOwnProperty.call(response, "value")) {
    throw new Error("ABCI upgrade response is missing its value");
  }
  const value = response.value;
  if (value === "" || value === null) return null;
  if (
    typeof value !== "string" ||
    !/^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$/.test(value)
  ) {
    throw new Error("Malformed ABCI upgrade value");
  }
  const outer = pbFields(Buffer.from(value, "base64"));
  if (outer.length === 0) return null;
  if (outer.length !== 1 || outer[0].field !== 1 || outer[0].wire !== 2 || !outer[0].bytes) {
    throw new Error("Malformed ABCI upgrade plan");
  }
  const plan: Record<string, unknown> = { info: "" };
  const decoder = new TextDecoder("utf-8", { fatal: true });
  for (const f of pbFields(outer[0].bytes)) {
    if (f.field === 1 || f.field === 4) {
      if (f.wire !== 2 || !f.bytes) throw new Error("Malformed ABCI upgrade plan field");
      plan[f.field === 1 ? "name" : "info"] = decoder.decode(f.bytes);
    } else if (f.field === 3) {
      if (f.wire !== 0 || f.num === undefined) throw new Error("Malformed ABCI upgrade height");
      plan.height = Number(f.num);
    }
  }
  return validatedPlan(plan);
}

export function errorText(err: unknown): string {
  if (err instanceof SyntaxError) return "invalid JSON";
  const status = (err as { status?: unknown } | null)?.status;
  if (err instanceof Error && err.name === "FluentumHttpError" && typeof status === "number") return "HTTP " + status;
  return err instanceof Error ? err.message : String(err);
}

export const PQ_STEP2A_CONDITION =
  "PQ Step 2a (pq-step2-enable-pure) at height 616000 is conditional on the PQ Step 1 7-day pq_shadow_verify window passing on Jan 6, 2027 at 17:58 WIB (10:58 UTC) with zero mismatches. If the shadow check fails, the team will cancel or skip the upgrade and announce it.";
