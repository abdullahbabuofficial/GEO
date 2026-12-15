/** Shown when creating a ceremony returns 429 rate_limited. */
export const CEREMONY_RATE_LIMIT_MESSAGE = 'Too many attempts. Wait a moment and try again.';

/**
 * Recoverable copy for a flooded ceremony. Undefined for every other error
 * so the caller can keep its own passkey or API message.
 */
export function ceremonyRateLimitMessage(err: unknown): string | undefined {
  if (!err || typeof err !== 'object') return undefined;
  const status = (err as { status?: unknown }).status;
  const code = (err as { code?: unknown }).code;
  if (status === 429 || code === 'rate_limited') return CEREMONY_RATE_LIMIT_MESSAGE;
  return undefined;
}
