import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState, isAuthBarrierError } from '@geo/api-client';
import { Button } from '@geo/ui';
import { EvidenceModeBadge } from '../components/EvidenceModeBadge';
import { classifyAdminError, formatRelativeMinutes, formatTimestamp } from '../lib/adminFormat';
import { summarizeServiceHealth } from '../lib/healthSummary';
import { AdminDemoPage } from './AdminDemoPage';

function statusTextClass(status: string): string {
  if (status === 'ok') return 'text-success';
  if (status === 'degraded') return 'text-warning';
  return 'text-critical';
}

function statusBadgeClass(status: string): string {
  if (status === 'ok') {
    return 'geo-mono inline-flex shrink-0 items-center whitespace-nowrap rounded-md bg-success/15 px-2 py-0.5 text-xs font-medium text-success';
  }
  if (status === 'degraded') {
    return 'geo-mono inline-flex shrink-0 items-center whitespace-nowrap rounded-md bg-warning/15 px-2 py-0.5 text-xs font-medium text-warning';
  }
  return 'geo-mono inline-flex shrink-0 items-center whitespace-nowrap rounded-md bg-critical/15 px-2 py-0.5 text-xs font-medium text-critical';
}

export function HealthPage() {
  const healthQ = useQuery({
    queryKey: ['admin', 'health'],
    queryFn: () => api.admin.health(),
    refetchInterval: 30_000,
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });

  const components = healthQ.data?.components ?? [];
  const healthSummary = healthQ.data
    ? summarizeServiceHealth(healthQ.data.status, components)
    : null;
  const hasSimulated = components.some((component) => component.simulated === true);
  const checkedRelative = formatRelativeMinutes(healthQ.data?.checked_at);

  const derivedState = deriveViewState(
    [healthQ],
    healthQ.isSuccess && components.length === 0,
  );

  const errorInfo = classifyAdminError(healthQ.error, {
    authDescription: 'Sign in and complete hardware passkey verification to load service health.',
    fallbackDescription: 'Could not load service health probes. Try again shortly.',
  });

  return (
    <AdminDemoPage
      title="Health"
      description="Live service readiness and dependency health probes."
      derivedState={derivedState}
      errorTitle={errorInfo.title}
      errorDescription={errorInfo.description}
      emptyTitle="No health probes reported"
      emptyDescription="The health service did not return any dependency components."
      onRetry={() => void healthQ.refetch()}
      partialDescription="Overall health degraded — inspect components below."
      headerActions={
        <Button
          variant="secondary"
          size="md"
          className="min-h-11"
          disabled={healthQ.isFetching}
          onClick={() => void healthQ.refetch()}
        >
          {healthQ.isFetching ? 'Probing…' : 'Refresh probes'}
        </Button>
      }
    >
      {healthQ.data ? (
        <section
          aria-label="Aggregate health summary"
          className="mb-4 flex flex-wrap items-center justify-between gap-x-4 gap-y-2 rounded-geo border border-border bg-surface px-4 py-3 text-sm"
        >
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
            <span className="text-text-muted">Aggregate:</span>
            <span className={statusBadgeClass(healthSummary?.status ?? healthQ.data.status)}>
              {healthSummary?.status ?? healthQ.data.status}
            </span>
            <span className="geo-mono text-xs tabular-nums text-text-muted">
              {healthSummary?.detail ?? `${components.length} probes`}
            </span>
          </div>

          <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-text-muted">
            <span className="break-words tabular-nums" title={healthQ.data.checked_at}>
              Checked {formatTimestamp(healthQ.data.checked_at)}
              {checkedRelative ? ` (${checkedRelative})` : ''}
            </span>
            {healthQ.data.version ? (
              <span className="geo-mono shrink-0">{healthQ.data.version}</span>
            ) : null}
          </div>
        </section>
      ) : null}

      {healthSummary && healthSummary.status !== 'ok' ? (
        <div
          role="alert"
          aria-live="polite"
          className={
            healthSummary.status === 'down'
              ? 'mb-4 rounded-geo border border-critical/40 bg-critical/10 px-4 py-3 text-sm'
              : 'mb-4 rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm'
          }
        >
          <p className={`font-medium ${statusTextClass(healthSummary.status)}`}>
            {healthSummary.status === 'down'
              ? 'One or more dependencies are down.'
              : 'One or more dependencies are degraded.'}
          </p>
          <p className="mt-1 text-xs text-text-muted">{healthSummary.detail}</p>
        </div>
      ) : null}

      {hasSimulated ? (
        <div
          role="status"
          aria-live="polite"
          className="mb-4 flex flex-wrap items-center gap-2 rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-xs text-text"
        >
          <EvidenceModeBadge simulated compact />
          <span>
            Probes marked Simulated check the local carrier simulator, not a live network provider.
          </span>
        </div>
      ) : null}

      <ul className="divide-y divide-border rounded-geo border border-border bg-surface">
        {components.map((component) => (
          <li
            key={component.name}
            className="flex flex-col gap-2.5 px-4 py-3.5 text-sm sm:flex-row sm:items-start sm:justify-between"
          >
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-center gap-2">
                <span className="geo-mono break-words font-medium text-text">{component.name}</span>
                {component.simulated === true ? <EvidenceModeBadge simulated /> : null}
              </div>
              {component.detail ? (
                <p className="mt-1 break-words text-xs text-text-muted">{component.detail}</p>
              ) : null}
            </div>

            <div className="flex shrink-0 flex-wrap items-center gap-x-3 gap-y-1 text-xs sm:flex-col sm:items-end">
              <div className="flex items-center gap-2">
                <span className={statusBadgeClass(component.status)}>{component.status}</span>
                {typeof component.latency_ms === 'number' && Number.isFinite(component.latency_ms) ? (
                  <span className="geo-mono tabular-nums text-text-muted">
                    {Math.round(component.latency_ms)} ms
                  </span>
                ) : null}
              </div>
              {component.checked_at ? (
                <span className="break-words tabular-nums text-text-muted" title={component.checked_at}>
                  Checked {formatTimestamp(component.checked_at)}
                </span>
              ) : null}
            </div>
          </li>
        ))}
      </ul>
    </AdminDemoPage>
  );
}
