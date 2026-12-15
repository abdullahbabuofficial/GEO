import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState, isAuthBarrierError } from '@geo/api-client';
import { Button } from '@geo/ui';
import { EvidenceModeBadge } from '../components/EvidenceModeBadge';
import { classifyAdminError, formatTimestamp, truncateId } from '../lib/adminFormat';
import { AdminDemoPage } from './AdminDemoPage';

function describeEventStatus(accepted: boolean, reason?: string): {
  label: string;
  badgeClass: string;
  detail?: string;
} {
  if (accepted) {
    return {
      label: 'Accepted',
      badgeClass: 'bg-success/15 text-success',
      detail: reason,
    };
  }
  const normalizedReason = (reason ?? '').trim();
  const isConsentDenied = !normalizedReason || /consent/i.test(normalizedReason);
  return {
    label: isConsentDenied ? 'Consent denied' : 'Rejected',
    badgeClass: isConsentDenied ? 'bg-warning/15 text-warning' : 'bg-critical/15 text-critical',
    detail: normalizedReason && normalizedReason !== 'consent_denied' ? normalizedReason : undefined,
  };
}

export function EventsPage() {
  const eventsQ = useQuery({
    queryKey: ['admin', 'events'],
    queryFn: () => api.admin.events(),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });

  const events = eventsQ.data?.events ?? [];
  const hasSimulated = events.some((ev) => ev.simulated);
  const derivedState = deriveViewState([eventsQ], eventsQ.isSuccess && events.length === 0);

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

      <div className="mb-3 flex flex-wrap items-center justify-between gap-2 text-xs">
        <span className="text-text-muted">Redacted CloudEvents stream (newest first)</span>
        <span className="geo-mono text-text-muted">
          {events.length} event{events.length === 1 ? '' : 's'}
        </span>
      </div>

      <div className="overflow-x-auto rounded-geo border border-border bg-surface">
        <table className="w-full min-w-[46rem] border-collapse text-left text-sm">
          <thead>
            <tr className="border-b border-border bg-surface-elevated/60 text-xs uppercase tracking-wide text-text-muted">
              <th className="px-4 py-2.5 font-medium">Event</th>
              <th className="px-4 py-2.5 font-medium">Source</th>
              <th className="px-4 py-2.5 font-medium">Device</th>
              <th className="px-4 py-2.5 font-medium">Status</th>
              <th className="px-4 py-2.5 font-medium">Observed</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-border">
            {events.map((ev) => {
              const status = describeEventStatus(ev.accepted, ev.reason);
              return (
                <tr key={ev.id || ev.event_id} className="hover:bg-surface-elevated/40">
                  <td className="px-4 py-3 align-top">
                    <div className="geo-mono text-xs font-medium text-accent">{ev.event_type}</div>
                    <div className="geo-mono mt-0.5 text-[11px] text-text-muted" title={ev.event_id}>
                      event_id: {truncateId(ev.event_id, 18)}
                    </div>
                  </td>
                  <td className="px-4 py-3 align-top">
                    <div className="flex flex-col items-start gap-1">
                      <EvidenceModeBadge simulated={ev.simulated} />
                      <span className="geo-mono text-[11px] text-text-muted">{ev.provider}</span>
                    </div>
                  </td>
                  <td
                    className="geo-mono px-4 py-3 align-top text-xs text-text"
                    title={ev.device_id}
                  >
                    {truncateId(ev.device_id, 16)}
                  </td>
                  <td className="px-4 py-3 align-top">
                    <span
                      className={`geo-mono inline-flex items-center rounded-md px-2 py-0.5 text-xs font-medium ${status.badgeClass}`}
                    >
                      {status.label}
                    </span>
                    {status.detail ? (
                      <div className="mt-1 text-[11px] text-text-muted">{status.detail}</div>
                    ) : null}
                  </td>
                  <td
                    className="px-4 py-3 align-top text-xs text-text-muted"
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
    </AdminDemoPage>
  );
}
