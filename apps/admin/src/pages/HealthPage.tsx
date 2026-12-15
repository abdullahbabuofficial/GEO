import { useQuery } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isAuthBarrierError,
  isOfflineError,
  isServiceUnavailable,
} from '@geo/api-client';
import { Button } from '@geo/ui';
import { AdminDemoPage } from './AdminDemoPage';

function statusTextClass(status: string): string {
  if (status === 'ok') return 'text-success';
  if (status === 'degraded') return 'text-warning';
  return 'text-critical';
}

function statusBadgeClass(status: string): string {
  if (status === 'ok') {
    return 'geo-mono inline-flex items-center rounded-md bg-success/15 px-2 py-0.5 text-xs font-medium text-success';
  }
  if (status === 'degraded') {
    return 'geo-mono inline-flex items-center rounded-md bg-warning/15 px-2 py-0.5 text-xs font-medium text-warning';
  }
  return 'geo-mono inline-flex items-center rounded-md bg-critical/15 px-2 py-0.5 text-xs font-medium text-critical';
}

function formatTimestamp(ts?: string): string {
  if (!ts) return '—';
  const parsed = new Date(ts);
  if (Number.isNaN(parsed.getTime())) return ts;
  return parsed.toLocaleString();
}

export function HealthPage() {
  const healthQ = useQuery({
    queryKey: ['admin', 'health'],
    queryFn: () => api.admin.health(),
    refetchInterval: 30_000,
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });

  const components = healthQ.data?.components ?? [];
  const hasSimulated = components.some((component) => component.simulated === true);
  const authBarrier = isAuthBarrierError(healthQ.error);
  const serviceUnavailable = isServiceUnavailable(healthQ.error);
  const offline = isOfflineError(healthQ.error);

  const derivedState = deriveViewState(
    [healthQ],
    healthQ.isSuccess && components.length === 0,
  );

  const errorTitle = authBarrier
    ? 'Verification required'
    : serviceUnavailable
      ? 'Service unavailable'
      : offline
        ? 'You are offline'
        : undefined;

  const errorDescription = authBarrier
    ? 'Sign in and complete hardware passkey verification to load service health.'
    : serviceUnavailable
      ? 'Service unavailable. Try again shortly.'
      : offline
        ? 'You appear to be offline. Reconnect to the network and try again.'
        : 'Could not load service health probes. Try again shortly.';

  return (
    <AdminDemoPage
      title="Health"
      description="Live service readiness and dependency health probes."
      derivedState={derivedState}
      errorTitle={errorTitle}
      errorDescription={errorDescription}
      emptyTitle="No health probes reported"
      emptyDescription="The health service did not return any dependency components."
      onRetry={() => void healthQ.refetch()}
      partialDescription="Overall health degraded — inspect components below."
    >
      {healthQ.data ? (
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-geo border border-border bg-surface px-4 py-3 text-sm">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span className="text-text-muted">Aggregate:</span>
            <span className={statusBadgeClass(healthQ.data.status)}>{healthQ.data.status}</span>
            <span className="text-xs text-text-muted" title={healthQ.data.checked_at}>
              Checked {formatTimestamp(healthQ.data.checked_at)}
            </span>
            {healthQ.data.version ? (
              <span className="geo-mono text-xs text-text-muted">{healthQ.data.version}</span>
            ) : null}
          </div>
          <Button
            variant="secondary"
            size="sm"
            className="min-h-11"
            disabled={healthQ.isFetching}
            onClick={() => void healthQ.refetch()}
          >
            {healthQ.isFetching ? 'Probing…' : 'Refresh probes'}
          </Button>
        </div>
      ) : null}

      {healthQ.data && healthQ.data.status !== 'ok' ? (
        <div
          role="alert"
          aria-live="polite"
          className={
            healthQ.data.status === 'down'
              ? 'mb-4 rounded-geo border border-critical/40 bg-critical/10 px-4 py-3 text-sm'
              : 'mb-4 rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm'
          }
        >
          <p className={`font-medium ${statusTextClass(healthQ.data.status)}`}>
            {healthQ.data.status === 'down'
              ? 'One or more dependencies are down.'
              : 'One or more dependencies are degraded.'}
          </p>
          <p className="mt-1 text-xs text-text-muted">
            Inspect individual component probe statuses and details below.
          </p>
        </div>
      ) : null}

      {hasSimulated ? (
        <div
          role="status"
          aria-live="polite"
          className="mb-4 rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-xs text-text"
        >
          <span className="geo-mono mr-2 rounded-md border border-warning/40 bg-warning/15 px-1.5 py-0.5 font-medium text-warning">
            Simulated
          </span>
          Probes marked Simulated check the local carrier simulator, not a live network provider.
        </div>
      ) : null}

      <ul className="divide-y divide-border rounded-geo border border-border bg-surface">
        {components.map((component) => (
          <li
            key={component.name}
            className="flex flex-col gap-2 px-4 py-3 text-sm sm:flex-row sm:items-start sm:justify-between"
          >
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <span className="geo-mono font-medium text-text">{component.name}</span>
                {component.simulated === true ? (
                  <span className="geo-mono inline-flex items-center rounded-md border border-warning/40 bg-warning/15 px-2 py-0.5 text-xs font-medium text-warning">
                    Simulated
                  </span>
                ) : null}
              </div>
              {component.detail ? (
                <p className="mt-1 break-words text-xs text-text-muted">{component.detail}</p>
              ) : null}
            </div>

            <div className="flex shrink-0 flex-wrap items-center gap-x-3 gap-y-1 text-xs sm:flex-col sm:items-end">
              <div className="flex items-center gap-2">
                <span className={statusBadgeClass(component.status)}>{component.status}</span>
                {typeof component.latency_ms === 'number' && Number.isFinite(component.latency_ms) ? (
                  <span className="geo-mono text-text-muted">
                    {Math.round(component.latency_ms)} ms
                  </span>
                ) : null}
              </div>
              {component.checked_at ? (
                <span className="text-text-muted" title={component.checked_at}>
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
