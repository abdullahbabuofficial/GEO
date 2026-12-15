import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isAuthBarrierError,
  type AdminAuditChainStatus,
} from '@geo/api-client';
import { Button, EmptyState } from '@geo/ui';
import { classifyAdminError, formatTimestamp } from '../lib/adminFormat';
import { AdminDemoPage } from './AdminDemoPage';

function truncateHash(value?: string): string {
  if (!value) return 'genesis';
  if (value.length <= 16) return value;
  return `${value.slice(0, 12)}…`;
}

function isIntegrityFailed(status?: AdminAuditChainStatus): boolean {
  return status === 'integrity_failed' || status === 'broken';
}

function isVerified(status?: AdminAuditChainStatus): boolean {
  return status === 'verified' || status === 'ok';
}

export function AuditPage() {
  const [cursor, setCursor] = useState<string | undefined>(undefined);
  const [filterQuery, setFilterQuery] = useState('');

  const auditQ = useQuery({
    queryKey: ['admin', 'audit', cursor ?? 'latest'],
    queryFn: () => api.admin.audit({ limit: 50, cursor }),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });

  const events = auditQ.data?.events ?? [];
  const chainStatus = auditQ.data?.chain_status;
  const nextCursor = auditQ.data?.next_cursor;
  const integrityFailed = isIntegrityFailed(chainStatus);

  const isEmpty =
    auditQ.isSuccess &&
    events.length === 0 &&
    !integrityFailed &&
    (chainStatus === 'empty' || chainStatus !== 'unverified');

  const derivedState = deriveViewState([auditQ], isEmpty);

  const errorInfo = classifyAdminError(auditQ.error, {
    authDescription:
      'Admin audit log requires an authenticated owner session with a fresh hardware passkey verification.',
    fallbackDescription: 'Could not load audit log. Try again shortly.',
  });

  const trimmedQuery = filterQuery.trim().toLowerCase();
  const hasFilter = trimmedQuery.length > 0;

  const filteredEvents = useMemo(() => {
    if (!trimmedQuery) return events;
    return events.filter((ev) => {
      const haystack = [
        String(ev.id),
        ev.action,
        ev.actor,
        ev.resource_type ?? '',
        ev.resource_id ?? '',
        ev.hash ?? ev.row_hash ?? '',
      ]
        .join(' ')
        .toLowerCase();
      return haystack.includes(trimmedQuery);
    });
  }, [events, trimmedQuery]);

  const pageLabel = cursor ? 'Older page (cursor)' : 'Latest page';

  return (
    <AdminDemoPage
      title="Audit"
      description="Hash-chained audit log viewer (90-day retention)."
      derivedState={derivedState}
      errorTitle={errorInfo.title}
      errorDescription={errorInfo.description}
      emptyTitle="No audit events"
      emptyDescription="Audit chain is empty. Security and administrative actions will appear here once recorded."
      onRetry={() => void auditQ.refetch()}
      headerActions={
        <Button
          variant="secondary"
          size="md"
          className="min-h-11"
          disabled={auditQ.isFetching}
          onClick={() => void auditQ.refetch()}
        >
          {auditQ.isFetching ? 'Refreshing…' : 'Refresh'}
        </Button>
      }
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

      <div className="mb-4 flex flex-col gap-2 rounded-geo border border-border bg-surface p-3 sm:flex-row sm:items-center sm:p-4">
        <div className="min-w-0 flex-1">
          <label className="sr-only" htmlFor="audit-quick-filter">
            Filter audit log events
          </label>
          <input
            id="audit-quick-filter"
            type="search"
            value={filterQuery}
            onChange={(e) => setFilterQuery(e.target.value)}
            placeholder="Filter by action, actor, or resource…"
            className="min-h-11 w-full min-w-0 rounded-geo border border-border bg-bg px-3 py-2 text-sm text-text placeholder:text-text-muted focus-visible:border-accent"
          />
        </div>
        {hasFilter ? (
          <Button
            variant="secondary"
            size="md"
            className="min-h-11 shrink-0"
            onClick={() => setFilterQuery('')}
          >
            Clear filter
          </Button>
        ) : null}
      </div>

      <div className="mb-3 flex flex-wrap items-center justify-between gap-2 text-xs">
        <div className="flex flex-wrap items-center gap-2">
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
          <span className="rounded-geo border border-border bg-surface px-2 py-0.5 text-text-muted">
            {pageLabel}
          </span>
        </div>
        <span className="geo-mono tabular-nums text-text-muted">
          {hasFilter
            ? `Showing ${filteredEvents.length} of ${events.length} event${events.length === 1 ? '' : 's'}`
            : `${events.length} event${events.length === 1 ? '' : 's'}`}
        </span>
      </div>

      {events.length > 0 && filteredEvents.length === 0 ? (
        <EmptyState
          title="No matching audit events"
          description="No audit entries on this page match your filter query."
          actionLabel="Clear filter"
          onAction={() => setFilterQuery('')}
        />
      ) : (
        <>
          <ul aria-label="Audit log events" className="space-y-3 lg:hidden">
            {filteredEvents.map((ev) => {
              const timestamp = ev.created_at ?? ev.at;
              const hashValue = ev.hash ?? ev.row_hash;
              return (
                <li
                  key={String(ev.id)}
                  className="rounded-geo border border-border bg-surface p-4 text-sm"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                    <span className="geo-mono tabular-nums font-medium text-text-muted">
                      #{String(ev.id)}
                    </span>
                    <span className="tabular-nums text-text-muted" title={timestamp}>
                      {formatTimestamp(timestamp)}
                    </span>
                  </div>

                  <p className="geo-mono mt-1.5 break-all text-xs font-medium text-accent">
                    {ev.action}
                  </p>

                  <dl className="mt-3 grid gap-2.5 border-t border-border pt-3 text-xs sm:grid-cols-2">
                    <div className="min-w-0">
                      <dt className="text-[11px] font-medium uppercase tracking-wide text-text-muted">
                        Actor
                      </dt>
                      <dd className="mt-0.5 break-words text-text">{ev.actor}</dd>
                    </div>

                    <div className="min-w-0">
                      <dt className="text-[11px] font-medium uppercase tracking-wide text-text-muted">
                        Resource
                      </dt>
                      <dd className="mt-0.5 break-all text-text-muted">
                        <span>{ev.resource_type || '—'}</span>
                        {ev.resource_id ? (
                          <span
                            className="geo-mono ml-1 tabular-nums text-[11px] text-text-muted"
                            title={ev.resource_id}
                          >
                            ({ev.resource_id.slice(0, 8)})
                          </span>
                        ) : null}
                      </dd>
                    </div>
                  </dl>

                  <div className="geo-mono mt-3 rounded-md border border-border bg-bg/60 px-2.5 py-2 text-[11px]">
                    <div className="break-all text-text" title={hashValue ?? ''}>
                      <span className="text-text-muted">hash: </span>
                      {truncateHash(hashValue)}
                    </div>
                    <div
                      className="mt-0.5 break-all text-text-muted"
                      title={ev.prev_hash ?? 'genesis'}
                    >
                      <span>prev: </span>
                      {truncateHash(ev.prev_hash)}
                    </div>
                  </div>
                </li>
              );
            })}
          </ul>

          <div
            tabIndex={0}
            role="region"
            aria-label="Audit log events table"
            className="hidden overflow-x-auto rounded-geo border border-border bg-surface lg:block"
          >
            <table className="w-full border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-border bg-surface-elevated/60 text-xs uppercase tracking-wide text-text-muted">
                  <th scope="col" className="px-3 py-2.5 font-medium xl:px-4">
                    ID
                  </th>
                  <th scope="col" className="px-3 py-2.5 font-medium xl:px-4">
                    Action
                  </th>
                  <th scope="col" className="px-3 py-2.5 font-medium xl:px-4">
                    Actor
                  </th>
                  <th scope="col" className="px-3 py-2.5 font-medium xl:px-4">
                    Resource
                  </th>
                  <th scope="col" className="px-3 py-2.5 font-medium xl:px-4">
                    Timestamp
                  </th>
                  <th scope="col" className="px-3 py-2.5 font-medium xl:px-4">
                    Hash / Prev
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {filteredEvents.map((ev) => {
                  const timestamp = ev.created_at ?? ev.at;
                  const hashValue = ev.hash ?? ev.row_hash;
                  return (
                    <tr key={String(ev.id)} className="hover:bg-surface-elevated/40">
                      <td className="geo-mono whitespace-nowrap tabular-nums px-3 py-3 align-top text-xs text-text-muted xl:px-4">
                        {String(ev.id)}
                      </td>
                      <td className="geo-mono max-w-[16rem] break-all px-3 py-3 align-top text-xs font-medium text-accent xl:px-4">
                        {ev.action}
                      </td>
                      <td className="break-words px-3 py-3 align-top text-xs text-text xl:px-4">
                        {ev.actor}
                      </td>
                      <td className="break-words px-3 py-3 align-top text-xs text-text-muted xl:px-4">
                        <span>{ev.resource_type || '—'}</span>
                        {ev.resource_id ? (
                          <span
                            className="geo-mono ml-1 tabular-nums text-[11px] text-text-muted"
                            title={ev.resource_id}
                          >
                            ({ev.resource_id.slice(0, 8)})
                          </span>
                        ) : null}
                      </td>
                      <td
                        className="tabular-nums px-3 py-3 align-top text-xs text-text-muted xl:px-4"
                        title={timestamp}
                      >
                        {formatTimestamp(timestamp)}
                      </td>
                      <td className="geo-mono whitespace-nowrap tabular-nums px-3 py-3 align-top text-xs xl:px-4">
                        <div className="text-text" title={hashValue ?? ''}>
                          {truncateHash(hashValue)}
                        </div>
                        <div
                          className="text-[11px] text-text-muted"
                          title={ev.prev_hash ?? 'genesis'}
                        >
                          prev: {truncateHash(ev.prev_hash)}
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </>
      )}

      {events.length > 0 || cursor || nextCursor ? (
        <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-geo border border-border bg-surface px-4 py-3">
          <span className="text-xs text-text-muted">
            Viewing: <span className="font-medium text-text">{pageLabel}</span>
          </span>
          <div className="flex flex-wrap items-center gap-2">
            {cursor ? (
              <Button
                variant="secondary"
                size="md"
                className="min-h-11"
                onClick={() => setCursor(undefined)}
              >
                Back to latest
              </Button>
            ) : null}
            {nextCursor ? (
              <Button
                variant="secondary"
                size="md"
                className="min-h-11"
                onClick={() => setCursor(nextCursor)}
              >
                Load older events
              </Button>
            ) : null}
          </div>
        </div>
      ) : null}
    </AdminDemoPage>
  );
}
