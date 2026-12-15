import { useMemo, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState, isAuthBarrierError } from '@geo/api-client';
import { Button, EmptyState } from '@geo/ui';
import { EvidenceModeBadge } from '../components/EvidenceModeBadge';
import { classifyAdminError, formatTimestamp, truncateId } from '../lib/adminFormat';
import { AdminDemoPage } from './AdminDemoPage';

type EventStatusFilter = 'all' | 'accepted' | 'consent_denied' | 'rejected';

function describeEventStatus(accepted: boolean, reason?: string): {
  category: Exclude<EventStatusFilter, 'all'>;
  label: string;
  badgeClass: string;
  detail?: string;
} {
  if (accepted) {
    return {
      category: 'accepted',
      label: 'Accepted',
      badgeClass: 'bg-success/15 text-success',
      detail: reason,
    };
  }
  const normalizedReason = (reason ?? '').trim();
  const isConsentDenied = !normalizedReason || /consent/i.test(normalizedReason);
  return {
    category: isConsentDenied ? 'consent_denied' : 'rejected',
    label: isConsentDenied ? 'Consent denied' : 'Rejected',
    badgeClass: isConsentDenied ? 'bg-warning/15 text-warning' : 'bg-critical/15 text-critical',
    detail: normalizedReason && normalizedReason !== 'consent_denied' ? normalizedReason : undefined,
  };
}

export function EventsPage() {
  const [statusFilter, setStatusFilter] = useState<EventStatusFilter>('all');
  const [searchQuery, setSearchQuery] = useState('');

  const eventsQ = useQuery({
    queryKey: ['admin', 'events'],
    queryFn: () => api.admin.events(),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });

  const events = eventsQ.data?.events ?? [];
  const hasSimulated = events.some((ev) => ev.simulated);
  const derivedState = deriveViewState([eventsQ], eventsQ.isSuccess && events.length === 0);

  const statusCounts = useMemo(() => {
    const counts = {
      all: events.length,
      accepted: 0,
      consent_denied: 0,
      rejected: 0,
    };
    for (const ev of events) {
      const { category } = describeEventStatus(ev.accepted, ev.reason);
      counts[category] += 1;
    }
    return counts;
  }, [events]);

  const trimmedQuery = searchQuery.trim().toLowerCase();
  const hasActiveFilters = statusFilter !== 'all' || trimmedQuery.length > 0;

  const filteredEvents = useMemo(() => {
    return events.filter((ev) => {
      if (statusFilter !== 'all') {
        const { category } = describeEventStatus(ev.accepted, ev.reason);
        if (category !== statusFilter) return false;
      }
      if (!trimmedQuery) return true;
      const haystack = [
        ev.event_type,
        ev.device_id,
        ev.event_id,
        ev.id,
        ev.provider,
        ev.reason ?? '',
        ev.simulated ? 'simulated' : 'provider',
      ]
        .join(' ')
        .toLowerCase();
      return haystack.includes(trimmedQuery);
    });
  }, [events, statusFilter, trimmedQuery]);

  const filterOptions: Array<{ id: EventStatusFilter; label: string; count: number }> = [
    { id: 'all', label: 'All', count: statusCounts.all },
    { id: 'accepted', label: 'Accepted', count: statusCounts.accepted },
    { id: 'consent_denied', label: 'Consent denied', count: statusCounts.consent_denied },
    { id: 'rejected', label: 'Rejected', count: statusCounts.rejected },
  ];

  function clearFilters() {
    setStatusFilter('all');
    setSearchQuery('');
  }

  const errorInfo = classifyAdminError(eventsQ.error, {
    authDescription:
      'Carrier event diagnostics require an authenticated owner session with a fresh hardware passkey verification.',
    fallbackDescription: 'Could not load redacted carrier events. Try again shortly.',
  });

  return (
    <AdminDemoPage
      title="Events"
      description="Redacted CAMARA CloudEvents and carrier webhook deliveries. Sensitive payloads are redacted before storage."
      derivedState={derivedState}
      errorTitle={errorInfo.title}
      errorDescription={errorInfo.description}
      emptyTitle="No carrier events recorded"
      emptyDescription="Verified CAMARA webhooks and simulator callbacks will appear here once delivered. Events denied by privacy consent are also logged with redacted details."
      onRetry={() => void eventsQ.refetch()}
      headerActions={
        <Button
          variant="secondary"
          size="md"
          className="min-h-11"
          disabled={eventsQ.isFetching}
          onClick={() => void eventsQ.refetch()}
        >
          {eventsQ.isFetching ? 'Refreshing…' : 'Refresh'}
        </Button>
      }
    >
      {hasSimulated ? (
        <div
          role="status"
          aria-live="polite"
          className="mb-4 rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-xs text-text"
        >
          <EvidenceModeBadge simulated compact className="mr-2" />
          Events marked Simulated originated from the local CAMARA simulator, not a live mobile
          carrier.
        </div>
      ) : null}

      <div className="mb-4 space-y-3 rounded-geo border border-border bg-surface p-3 sm:p-4">
        <div
          role="group"
          aria-label="Filter carrier events by status"
          className="flex flex-wrap items-center gap-2"
        >
          {filterOptions.map((opt) => {
            const isActive = statusFilter === opt.id;
            return (
              <button
                key={opt.id}
                type="button"
                aria-pressed={isActive}
                onClick={() => setStatusFilter(opt.id)}
                className={
                  isActive
                    ? 'inline-flex min-h-11 items-center rounded-geo border border-accent bg-accent px-3 py-2 text-xs font-medium text-on-accent tabular-nums transition'
                    : 'inline-flex min-h-11 items-center rounded-geo border border-border bg-bg px-3 py-2 text-xs font-medium text-text-muted tabular-nums transition hover:border-accent/40 hover:text-text'
                }
              >
                {opt.label} ({opt.count})
              </button>
            );
          })}
        </div>

        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <div className="min-w-0 flex-1">
            <label className="sr-only" htmlFor="events-search">
              Filter carrier events
            </label>
            <input
              id="events-search"
              type="search"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="Filter by event type, device, or ID…"
              className="min-h-11 w-full min-w-0 rounded-geo border border-border bg-bg px-3 py-2 text-sm text-text placeholder:text-text-muted focus-visible:border-accent"
            />
          </div>
          {hasActiveFilters ? (
            <Button
              variant="secondary"
              size="md"
              className="min-h-11 shrink-0"
              onClick={clearFilters}
            >
              Clear filters
            </Button>
          ) : null}
        </div>
      </div>

      <div className="mb-3 flex flex-wrap items-center justify-between gap-2 text-xs">
        <span className="text-text-muted">Redacted CloudEvents stream (newest first)</span>
        <span className="geo-mono tabular-nums text-text-muted">
          {hasActiveFilters
            ? `Showing ${filteredEvents.length} of ${events.length} event${events.length === 1 ? '' : 's'}`
            : `${events.length} event${events.length === 1 ? '' : 's'}`}
        </span>
      </div>

      {filteredEvents.length === 0 ? (
        <EmptyState
          title="No matching carrier events"
          description="No redacted carrier events match the selected status filter or search query."
          actionLabel="Clear filters"
          onAction={clearFilters}
        />
      ) : (
        <>
          <ul aria-label="Redacted carrier events" className="space-y-3 lg:hidden">
            {filteredEvents.map((ev) => {
              const status = describeEventStatus(ev.accepted, ev.reason);
              return (
                <li
                  key={ev.id || ev.event_id}
                  className="rounded-geo border border-border bg-surface p-4 text-sm"
                >
                  <div className="flex items-start justify-between gap-2">
                    <p className="geo-mono min-w-0 flex-1 break-words [overflow-wrap:anywhere] text-xs font-medium text-accent">
                      {ev.event_type}
                    </p>
                    <span
                      className={`geo-mono shrink-0 inline-flex items-center rounded-md px-2 py-0.5 text-xs font-medium ${status.badgeClass}`}
                    >
                      {status.label}
                    </span>
                  </div>

                  {status.detail ? (
                    <p className="mt-1.5 break-words text-xs text-text-muted">
                      Reason: {status.detail}
                    </p>
                  ) : null}

                  <div className="mt-2.5 flex flex-wrap items-center gap-2">
                    <EvidenceModeBadge simulated={ev.simulated} />
                    <span className="geo-mono break-all text-xs text-text-muted">
                      {ev.provider}
                    </span>
                  </div>

                  <dl className="mt-3 grid gap-2.5 border-t border-border pt-3 text-xs sm:grid-cols-2">
                    <div className="min-w-0">
                      <dt className="text-[11px] font-medium uppercase tracking-wide text-text-muted">
                        Device
                      </dt>
                      <dd
                        className="geo-mono mt-0.5 break-all tabular-nums text-text"
                        title={ev.device_id}
                      >
                        {truncateId(ev.device_id, 16)}
                      </dd>
                    </div>

                    <div className="min-w-0">
                      <dt className="text-[11px] font-medium uppercase tracking-wide text-text-muted">
                        Event ID
                      </dt>
                      <dd
                        className="geo-mono mt-0.5 break-all tabular-nums text-text-muted"
                        title={ev.event_id}
                      >
                        {truncateId(ev.event_id, 18)}
                      </dd>
                    </div>

                    <div className="min-w-0">
                      <dt className="text-[11px] font-medium uppercase tracking-wide text-text-muted">
                        Observed
                      </dt>
                      <dd
                        className="mt-0.5 tabular-nums text-text-muted"
                        title={ev.observed_at}
                      >
                        {formatTimestamp(ev.observed_at)}
                      </dd>
                    </div>

                    {ev.created_at && ev.created_at !== ev.observed_at ? (
                      <div className="min-w-0">
                        <dt className="text-[11px] font-medium uppercase tracking-wide text-text-muted">
                          Stored
                        </dt>
                        <dd
                          className="mt-0.5 tabular-nums text-text-muted"
                          title={ev.created_at}
                        >
                          {formatTimestamp(ev.created_at)}
                        </dd>
                      </div>
                    ) : null}
                  </dl>
                </li>
              );
            })}
          </ul>

          <div
            tabIndex={0}
            role="region"
            aria-label="Redacted carrier events table"
            className="hidden overflow-x-auto rounded-geo border border-border bg-surface lg:block"
          >
            <table className="w-full border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-border bg-surface-elevated/60 text-xs uppercase tracking-wide text-text-muted">
                  <th scope="col" className="px-3 py-2.5 font-medium xl:px-4">
                    Event
                  </th>
                  <th scope="col" className="px-3 py-2.5 font-medium xl:px-4">
                    Source
                  </th>
                  <th scope="col" className="px-3 py-2.5 font-medium xl:px-4">
                    Device
                  </th>
                  <th scope="col" className="px-3 py-2.5 font-medium xl:px-4">
                    Status
                  </th>
                  <th scope="col" className="px-3 py-2.5 font-medium xl:px-4">
                    Observed
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {filteredEvents.map((ev) => {
                  const status = describeEventStatus(ev.accepted, ev.reason);
                  return (
                    <tr key={ev.id || ev.event_id} className="hover:bg-surface-elevated/40">
                      <td className="max-w-[22rem] px-3 py-3 align-top xl:px-4">
                        <div className="geo-mono break-words [overflow-wrap:anywhere] text-xs font-medium text-accent">
                          {ev.event_type}
                        </div>
                        <div
                          className="geo-mono mt-0.5 tabular-nums text-[11px] text-text-muted"
                          title={ev.event_id}
                        >
                          event_id: {truncateId(ev.event_id, 18)}
                        </div>
                      </td>
                      <td className="px-3 py-3 align-top xl:px-4">
                        <div className="flex flex-col items-start gap-1">
                          <EvidenceModeBadge simulated={ev.simulated} />
                          <span className="geo-mono break-words text-[11px] text-text-muted">
                            {ev.provider}
                          </span>
                        </div>
                      </td>
                      <td
                        className="geo-mono tabular-nums px-3 py-3 align-top text-xs text-text xl:px-4"
                        title={ev.device_id}
                      >
                        {truncateId(ev.device_id, 16)}
                      </td>
                      <td className="px-3 py-3 align-top xl:px-4">
                        <span
                          className={`geo-mono inline-flex items-center whitespace-nowrap rounded-md px-2 py-0.5 text-xs font-medium ${status.badgeClass}`}
                        >
                          {status.label}
                        </span>
                        {status.detail ? (
                          <div className="mt-1 break-words text-[11px] text-text-muted">
                            {status.detail}
                          </div>
                        ) : null}
                      </td>
                      <td
                        className="tabular-nums px-3 py-3 align-top text-xs text-text-muted xl:px-4"
                        title={ev.observed_at}
                      >
                        <div>{formatTimestamp(ev.observed_at)}</div>
                        {ev.created_at && ev.created_at !== ev.observed_at ? (
                          <div className="mt-0.5 text-[11px] text-text-muted" title={ev.created_at}>
                            stored {formatTimestamp(ev.created_at)}
                          </div>
                        ) : null}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </>
      )}
    </AdminDemoPage>
  );
}
