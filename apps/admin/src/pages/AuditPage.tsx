import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isAuthBarrierError,
  isOfflineError,
  isServiceUnavailable,
  type AdminAuditChainStatus,
} from '@geo/api-client';
import { Button } from '@geo/ui';
import { AdminDemoPage } from './AdminDemoPage';

function truncateHash(value?: string): string {
  if (!value) return 'genesis';
  if (value.length <= 16) return value;
  return `${value.slice(0, 12)}…`;
}

function formatTimestamp(ts?: string): string {
  if (!ts) return '—';
  const parsed = new Date(ts);
  if (Number.isNaN(parsed.getTime())) return ts;
  return parsed.toLocaleString();
}

function isIntegrityFailed(status?: AdminAuditChainStatus): boolean {
  return status === 'integrity_failed' || status === 'broken';
}

function isVerified(status?: AdminAuditChainStatus): boolean {
  return status === 'verified' || status === 'ok';
}

export function AuditPage() {
  const [cursor, setCursor] = useState<string | undefined>(undefined);

  const auditQ = useQuery({
    queryKey: ['admin', 'audit', cursor ?? 'latest'],
    queryFn: () => api.admin.audit({ limit: 50, cursor }),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });

  const events = auditQ.data?.events ?? [];
  const chainStatus = auditQ.data?.chain_status;
  const nextCursor = auditQ.data?.next_cursor;
  const authBarrier = isAuthBarrierError(auditQ.error);
  const serviceUnavailable = isServiceUnavailable(auditQ.error);
  const offline = isOfflineError(auditQ.error);
  const integrityFailed = isIntegrityFailed(chainStatus);

  const isEmpty =
    auditQ.isSuccess &&
    events.length === 0 &&
    !integrityFailed &&
    (chainStatus === 'empty' || chainStatus !== 'unverified');

  const derivedState = deriveViewState([auditQ], isEmpty);

  const errorTitle = authBarrier
    ? 'Verification required'
    : serviceUnavailable
      ? 'Service unavailable'
      : offline
        ? 'You are offline'
        : undefined;

  const errorDescription = authBarrier
    ? 'Admin audit log requires an authenticated owner session with a fresh hardware passkey verification.'
    : serviceUnavailable
      ? 'Service unavailable. Try again shortly.'
      : offline
        ? 'You appear to be offline. Reconnect to the network and try again.'
        : 'Could not load audit log. Try again shortly.';

  return (
    <AdminDemoPage
      title="Audit"
      description="Hash-chained audit log viewer (90-day retention)."
      derivedState={derivedState}
      errorTitle={errorTitle}
      errorDescription={errorDescription}
      emptyTitle="No audit events"
      emptyDescription="Audit chain is empty. Security and administrative actions will appear here once recorded."
      onRetry={() => void auditQ.refetch()}
    >
      {integrityFailed ? (
        <div
          role="alert"
          aria-live="assertive"
          className="mb-4 rounded-geo border border-critical bg-critical/15 p-4 text-sm"
        >
          <p className="font-semibold text-critical">
            CRITICAL: Audit chain integrity verification failed
          </p>
          <p className="mt-1 text-text">
            One or more rows failed SHA-256 hash-chain verification (
            <span className="font-mono">{chainStatus}</span>). Do not trust log completeness until
            investigated.
          </p>
        </div>
      ) : chainStatus === 'unverified' ? (
        <div
          role="status"
          aria-live="polite"
          className="mb-4 rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm text-warning"
        >
          Chain status: <span className="font-mono">unverified</span> — hash verification is not
          confirmed for this page.
        </div>
      ) : null}

      <div className="mb-3 flex flex-wrap items-center justify-between gap-2 text-xs">
        <div className="flex items-center gap-2">
          <span className="text-text-muted">Chain status:</span>
          <span
            className={
              integrityFailed
                ? 'geo-mono rounded-geo bg-critical/15 px-2 py-0.5 font-medium text-critical'
                : isVerified(chainStatus)
                  ? 'geo-mono rounded-geo bg-success/15 px-2 py-0.5 font-medium text-success'
                  : chainStatus === 'empty'
                    ? 'geo-mono rounded-geo bg-surface-elevated px-2 py-0.5 font-medium text-text-muted'
                    : 'geo-mono rounded-geo bg-warning/15 px-2 py-0.5 font-medium text-warning'
            }
          >
            {chainStatus ?? 'unknown'}
          </span>
        </div>
        <span className="geo-mono text-text-muted">
          {events.length} event{events.length === 1 ? '' : 's'}
        </span>
      </div>

      <div className="overflow-x-auto rounded-geo border border-border bg-surface">
        <table className="w-full min-w-[44rem] border-collapse text-left text-sm">
          <thead>
            <tr className="border-b border-border bg-surface-elevated/60 text-xs uppercase tracking-wide text-text-muted">
              <th className="px-4 py-2.5 font-medium">ID</th>
              <th className="px-4 py-2.5 font-medium">Action</th>
              <th className="px-4 py-2.5 font-medium">Actor</th>
              <th className="px-4 py-2.5 font-medium">Resource</th>
              <th className="px-4 py-2.5 font-medium">Timestamp</th>
              <th className="px-4 py-2.5 font-medium">Hash / Prev</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border">
            {events.map((ev) => {
              const timestamp = ev.created_at ?? ev.at;
              const hashValue = ev.hash ?? ev.row_hash;
              return (
                <tr key={String(ev.id)} className="hover:bg-surface-elevated/40">
                  <td className="geo-mono px-4 py-3 text-xs text-text-muted">{String(ev.id)}</td>
                  <td className="geo-mono px-4 py-3 text-xs font-medium text-accent">{ev.action}</td>
                  <td className="px-4 py-3 text-xs text-text">{ev.actor}</td>
                  <td className="px-4 py-3 text-xs text-text-muted">
                    <span>{ev.resource_type || '—'}</span>
                    {ev.resource_id ? (
                      <span className="geo-mono ml-1 text-[11px] text-text-muted">
                        ({ev.resource_id.slice(0, 8)})
                      </span>
                    ) : null}
                  </td>
                  <td className="px-4 py-3 text-xs text-text-muted" title={timestamp}>
                    {formatTimestamp(timestamp)}
                  </td>
                  <td className="geo-mono px-4 py-3 text-xs">
                    <div className="text-text" title={hashValue ?? ''}>
                      {truncateHash(hashValue)}
                    </div>
                    <div className="text-[11px] text-text-muted" title={ev.prev_hash ?? 'genesis'}>
                      prev: {truncateHash(ev.prev_hash)}
                    </div>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>

      {cursor || nextCursor ? (
        <div className="mt-4 flex flex-wrap items-center justify-between gap-2">
          {cursor ? (
            <Button
              variant="secondary"
              size="sm"
              className="min-h-11"
              onClick={() => setCursor(undefined)}
            >
              Back to latest
            </Button>
          ) : (
            <span />
          )}
          {nextCursor ? (
            <Button
              variant="secondary"
              size="sm"
              className="min-h-11"
              onClick={() => setCursor(nextCursor)}
            >
              Load older events
            </Button>
          ) : null}
        </div>
      ) : null}
    </AdminDemoPage>
  );
}
