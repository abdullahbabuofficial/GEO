import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState, isAuthBarrierError } from '@geo/api-client';
import { Button } from '@geo/ui';
import {
  classifyAdminError,
  formatDuration,
  formatMetricNumber,
  formatTimestamp,
} from '../lib/adminFormat';
import { AdminDemoPage } from './AdminDemoPage';

export function MetricsPage() {
  const metricsQ = useQuery({
    queryKey: ['admin', 'metrics'],
    queryFn: () => api.admin.metrics(),
    refetchInterval: 30_000,
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });

  const data = metricsQ.data;
  const derivedState = deriveViewState([metricsQ], metricsQ.isSuccess && !data);

  const errorInfo = classifyAdminError(metricsQ.error, {
    authDescription:
      'Operational metrics require an authenticated owner session with a fresh hardware passkey verification.',
    fallbackDescription: 'Could not load operational metrics. Try again shortly.',
  });

  return (
    <AdminDemoPage
      title="Metrics"
      description="Live operational telemetry, device presence, trip activity, and webhook delivery counters."
      derivedState={derivedState}
      errorTitle={errorInfo.title}
      errorDescription={errorInfo.description}
      emptyTitle="No metrics snapshot available"
      emptyDescription="The control-plane metrics endpoint did not return a snapshot yet."
      onRetry={() => void metricsQ.refetch()}
      headerActions={
        <Button
          variant="secondary"
          size="md"
          className="min-h-11"
          disabled={metricsQ.isFetching}
          onClick={() => void metricsQ.refetch()}
        >
          {metricsQ.isFetching ? 'Refreshing…' : 'Refresh'}
        </Button>
      }
    >
      {data ? (
        <>
          <section
            aria-label="Measurement window and uptime"
            className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-geo border border-border bg-surface px-4 py-3 text-xs"
          >
            <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
              <div>
                <span className="text-text-muted">Window start: </span>
                <span className="geo-mono text-text" title={data.window_start}>
                  {formatTimestamp(data.window_start)}
                </span>
              </div>
              <div>
                <span className="text-text-muted">Window end: </span>
                <span className="geo-mono text-text" title={data.window_end}>
                  {formatTimestamp(data.window_end)}
                </span>
              </div>
            </div>
            <div>
              <span className="text-text-muted">Uptime: </span>
              <span className="geo-mono font-medium text-accent">
                {formatDuration(data.uptime_seconds)}
              </span>
            </div>
          </section>

          {data.webhook_failures > 0 ? (
            <div
              role="alert"
              aria-live="polite"
              className="mb-4 rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm"
            >
              <p className="font-medium text-warning">
                {data.webhook_failures} carrier webhook failure
                {data.webhook_failures === 1 ? '' : 's'} recorded in this window.
              </p>
              <p className="mt-1 text-xs text-text-muted">
                Inspect the Events view for consent-denied or rejected carrier callbacks.
              </p>
            </div>
          ) : null}

          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <div className="rounded-geo border border-border bg-surface p-4">
              <p className="text-xs text-text-muted">Live devices active</p>
              <p className="geo-mono mt-2 text-2xl font-semibold text-accent-2">
                {formatMetricNumber(data.live_devices_active, 0)}
              </p>
              <p className="mt-1 text-xs text-text-muted">
                Volatile presence in Redis (TTL ≤ 90s)
              </p>
            </div>

            <div className="rounded-geo border border-border bg-surface p-4">
              <p className="text-xs text-text-muted">Enrolled devices</p>
              <p className="geo-mono mt-2 text-2xl font-semibold text-text">
                {formatMetricNumber(data.enrolled_devices_total, 0)}
              </p>
              <p className="mt-1 text-xs text-text-muted">Authorized owner tracking endpoints</p>
            </div>

            <div className="rounded-geo border border-border bg-surface p-4">
              <p className="text-xs text-text-muted">Active trips</p>
              <p className="geo-mono mt-2 text-2xl font-semibold text-accent">
                {formatMetricNumber(data.active_trips_total, 0)}
              </p>
              <p className="mt-1 text-xs text-text-muted">Opt-in durable recording sessions</p>
            </div>

            <div className="rounded-geo border border-border bg-surface p-4">
              <p className="text-xs text-text-muted">Alert rate / hour</p>
              <p className="geo-mono mt-2 text-2xl font-semibold text-text">
                {formatMetricNumber(data.alert_rate_per_hour, 1)}
              </p>
              <p className="mt-1 text-xs text-text-muted">Geofence, trust, and system alerts</p>
            </div>

            <div className="rounded-geo border border-border bg-surface p-4">
              <p className="text-xs text-text-muted">Webhook events accepted</p>
              <p className="geo-mono mt-2 text-2xl font-semibold text-success">
                {formatMetricNumber(data.webhook_events_accepted, 0)}
              </p>
              <p className="mt-1 text-xs text-text-muted">Verified CAMARA callbacks accepted</p>
            </div>

            <div className="rounded-geo border border-border bg-surface p-4">
              <p className="text-xs text-text-muted">Webhook failures</p>
              <p
                className={`geo-mono mt-2 text-2xl font-semibold ${
                  data.webhook_failures > 0 ? 'text-critical' : 'text-success'
                }`}
              >
                {formatMetricNumber(data.webhook_failures, 0)}
              </p>
              <p className="mt-1 text-xs text-text-muted">Rejected or consent-denied webhooks</p>
            </div>

            <div className="rounded-geo border border-border bg-surface p-4">
              <p className="text-xs text-text-muted">Ingest points / sec</p>
              <p className="geo-mono mt-2 text-2xl font-semibold text-text">
                {formatMetricNumber(data.ingest_points_per_sec, 2)}
              </p>
              <p className="mt-1 text-xs text-text-muted">Telemetry ingress rate</p>
            </div>

            <div className="rounded-geo border border-border bg-surface p-4">
              <p className="text-xs text-text-muted">Live WebSocket clients</p>
              <p className="geo-mono mt-2 text-2xl font-semibold text-text">
                {formatMetricNumber(data.live_ws_clients, 0)}
              </p>
              <p className="mt-1 text-xs text-text-muted">Active /ws/v1/live subscribers</p>
            </div>
          </div>
        </>
      ) : null}
    </AdminDemoPage>
  );
}
