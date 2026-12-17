import {
  isApiClientError,
  isAuthBarrierError,
  isOfflineError,
  isServiceUnavailable,
  isStepUpRequired,
  isUnauthorizedError,
} from '@geo/api-client';

export interface AdminErrorInfo {
  authBarrier: boolean;
  unauthorized: boolean;
  stepUpRequired: boolean;
  serviceUnavailable: boolean;
  offline: boolean;
  title?: string;
  description: string;
}

/**
 * Classify query/mutation errors for admin pages with distinct handling for
 * 401 session expiry, 403 step-up barriers, HTTP 503 service unavailable, and offline/network errors.
 */
export function classifyAdminError(
  err: unknown,
  opts: { authDescription: string; fallbackDescription: string },
): AdminErrorInfo {
  const stepUpRequired = isStepUpRequired(err);
  const unauthorized = !stepUpRequired && isUnauthorizedError(err);
  const authBarrier = isAuthBarrierError(err);
  const serviceUnavailable = isServiceUnavailable(err);
  const offline = isOfflineError(err);

  if (unauthorized) {
    return {
      authBarrier,
      unauthorized,
      stepUpRequired,
      serviceUnavailable,
      offline,
      title: 'Session expired',
      description: 'Your sign-in session expired or is missing. Sign in with your passkey to continue.',
    };
  }
  if (stepUpRequired || authBarrier) {
    return {
      authBarrier,
      unauthorized,
      stepUpRequired,
      serviceUnavailable,
      offline,
      title: 'Verification required',
      description: opts.authDescription,
    };
  }
  if (serviceUnavailable) {
    return {
      authBarrier,
      unauthorized,
      stepUpRequired,
      serviceUnavailable,
      offline,
      title: 'Service unavailable',
      description: 'Service unavailable. Try again shortly.',
    };
  }
  if (offline) {
    return {
      authBarrier,
      unauthorized,
      stepUpRequired,
      serviceUnavailable,
      offline,
      title: 'You are offline',
      description: 'You appear to be offline. Reconnect to the network and try again.',
    };
  }
  if (isApiClientError(err) && err.message) {
    return {
      authBarrier,
      unauthorized,
      stepUpRequired,
      serviceUnavailable,
      offline,
      title: undefined,
      description: err.message,
    };
  }
  return {
    authBarrier,
    unauthorized,
    stepUpRequired,
    serviceUnavailable,
    offline,
    title: undefined,
    description: opts.fallbackDescription,
  };
}

export function formatTimestamp(ts?: string | null): string {
  if (!ts) return '—';
  const parsed = new Date(ts);
  if (Number.isNaN(parsed.getTime())) return ts;
  return parsed.toLocaleString();
}

export function formatBytes(bytes?: number | null): string {
  if (typeof bytes !== 'number' || !Number.isFinite(bytes) || bytes < 0) return '—';
  if (bytes < 1024) return `${Math.round(bytes)} B`;
  const units = ['KB', 'MB', 'GB', 'TB'];
  let value = bytes / 1024;
  let unitIndex = 0;
  while (value >= 1024 && unitIndex < units.length - 1) {
    value /= 1024;
    unitIndex += 1;
  }
  const formatted = value >= 100 ? value.toFixed(0) : value >= 10 ? value.toFixed(1) : value.toFixed(2);
  return `${formatted} ${units[unitIndex]}`;
}

export function formatDuration(seconds?: number | null): string {
  if (typeof seconds !== 'number' || !Number.isFinite(seconds) || seconds < 0) return '—';
  const total = Math.floor(seconds);
  const days = Math.floor(total / 86_400);
  const hours = Math.floor((total % 86_400) / 3_600);
  const minutes = Math.floor((total % 3_600) / 60);
  const secs = total % 60;

  if (days > 0) return `${days}d ${hours}h ${minutes}m`;
  if (hours > 0) return `${hours}h ${minutes}m`;
  if (minutes > 0) return `${minutes}m ${secs}s`;
  return `${secs}s`;
}

export function formatMetricNumber(value?: number | null, maxDecimals = 2): string {
  if (typeof value !== 'number' || !Number.isFinite(value)) return '—';
  if (Number.isInteger(value)) return value.toLocaleString();
  return Number(value.toFixed(maxDecimals)).toLocaleString(undefined, {
    maximumFractionDigits: maxDecimals,
  });
}

export function truncateId(value?: string | null, maxLen = 12): string {
  if (!value) return '—';
  if (value.length <= maxLen) return value;
  return `${value.slice(0, maxLen)}…`;
}

/**
 * Formats an ISO timestamp as a concise relative time string (e.g. "just now", "4m ago", "2h ago").
 * Returns null if the timestamp is missing or unparseable.
 */
export function formatRelativeMinutes(iso?: string | null): string | null {
  if (!iso) return null;
  const parsed = new Date(iso);
  if (Number.isNaN(parsed.getTime())) return null;

  const diffMs = Date.now() - parsed.getTime();
  if (Math.abs(diffMs) < 60_000) return 'just now';

  const mins = Math.round(Math.abs(diffMs) / 60_000);
  if (mins < 60) return diffMs >= 0 ? `${mins}m ago` : `in ${mins}m`;

  const hours = Math.round(mins / 60);
  if (hours < 24) return diffMs >= 0 ? `${hours}h ago` : `in ${hours}h`;

  const days = Math.round(hours / 24);
  return diffMs >= 0 ? `${days}d ago` : `in ${days}d`;
}

/**
 * Formats the elapsed duration between two ISO timestamps (e.g. "5m", "1h", "1h 30m").
 * Returns null if either bound is missing, invalid, or inverted.
 */
export function formatWindowDuration(
  startIso?: string | null,
  endIso?: string | null,
): string | null {
  if (!startIso || !endIso) return null;
  const start = new Date(startIso).getTime();
  const end = new Date(endIso).getTime();
  if (Number.isNaN(start) || Number.isNaN(end) || end < start) return null;

  const seconds = Math.round((end - start) / 1000);
  if (seconds === 0) return '0s';
  if (seconds % 86_400 === 0) return `${seconds / 86_400}d`;
  if (seconds % 3_600 === 0 && seconds < 86_400) return `${seconds / 3_600}h`;
  if (seconds % 60 === 0 && seconds < 3_600) return `${seconds / 60}m`;
  return formatDuration(seconds);
}

