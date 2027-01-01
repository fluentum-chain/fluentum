/**
 * Strict read-only transport guard.
 *
 * Guarantees that this package can never issue state-mutating HTTP requests,
 * broadcast transactions, call faucets, or interact with signing/key endpoints.
 */

export class ReadOnlyViolationError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "ReadOnlyViolationError";
  }
}

export const ALLOWED_HTTP_METHODS = new Set(["GET", "HEAD"]);

/**
 * URL path patterns that are unconditionally blocked even on GET.
 * Includes CometBFT tx broadcast RPC endpoints, Cosmos tx simulation/broadcast,
 * faucet endpoints, and key/wallet/signing paths.
 */
export const BLOCKED_PATH_PATTERNS: readonly RegExp[] = [
  /\/broadcast_tx_(?:sync|async|commit)(?:\/|$)/i,
  /\/check_tx(?:\/|$)/i,
  /\/cosmos\/tx\/v1beta1\/simulate(?:\/|$)/i,
  /\/faucet(?:\/|$)/i,
  /\/sign(?:ing)?(?:\/|$)/i,
  /\/keys(?:\/|$)/i,
  /\/wallet(?:\/|$)/i,
  /\/unsafe_/i,
];

/**
 * Forbidden tool-name / schema patterns used by tests to assert no write,
 * broadcast, signing, key-handling, mnemonic, or faucet surface exists.
 */
export const FORBIDDEN_TOOL_PATTERNS: readonly RegExp[] = [
  /\b(send|broadcast|sign|submit|delegate|undelegate|redelegate|vote|transfer|mint|burn|faucet|withdraw|claim|create|update|delete|write|post|put|patch|mnemonic|privkey|private_key|keyring|seed_phrase)\b/i,
];

export const READ_ONLY_TOOL_ANNOTATIONS = {
  readOnlyHint: true,
  destructiveHint: false,
  idempotentHint: true,
  openWorldHint: true,
} as const;

export function assertReadOnlyRequest(urlInput: string | URL, method = "GET"): URL {
  const normalizedMethod = method.toUpperCase();
  if (!ALLOWED_HTTP_METHODS.has(normalizedMethod)) {
    throw new ReadOnlyViolationError(
      `HTTP method ${normalizedMethod} is forbidden: this client is strictly read-only (only GET/HEAD allowed).`,
    );
  }

  let parsed: URL;
  try {
    parsed = urlInput instanceof URL ? urlInput : new URL(urlInput);
  } catch {
    throw new ReadOnlyViolationError(`Invalid URL: ${String(urlInput)}`);
  }

  if (parsed.protocol !== "https:" && parsed.protocol !== "http:") {
    throw new ReadOnlyViolationError(
      `Protocol ${parsed.protocol} is forbidden: only http: and https: are allowed.`,
    );
  }

  const pathname = parsed.pathname;
  for (const pattern of BLOCKED_PATH_PATTERNS) {
    if (pattern.test(pathname)) {
      throw new ReadOnlyViolationError(
        `Path "${pathname}" is blocked by the read-only guard (matches ${pattern}).`,
      );
    }
  }

  return parsed;
}
