import { Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState, isAuthBarrierError } from '@geo/api-client';
import { ADMIN_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import {
  classifyAdminError,
  formatDuration,
  formatMetricNumber,
  formatTimestamp,
  formatWindowDuration,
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
  const windowDuration = formatWindowDuration(data?.window_start, data?.window_end);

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
        <div className="space-y-4">
          <section
            aria-label="Measurement window and uptime"
            className="rounded-geo border border-border bg-surface p-4 text-xs"
          >
            <dl className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
              <div className="min-w-0">
                <dt className="font-medium text-text-muted">Window start</dt>
                <dd
                  className="geo-mono mt-1 break-words tabular-nums text-text"
                  title={data.window_start}
                >
                  {formatTimestamp(data.window_start)}
                </dd>
              </div>
              <div className="min-w-0">
                <dt className="font-medium text-text-muted">Window end</dt>
                <dd
                  className="geo-mono mt-1 break-words tabular-nums text-text"
                  title={data.window_end}
                >
                  {formatTimestamp(data.window_end)}
                </dd>
              </div>
              <div className="min-w-0">
                <dt className="font-medium text-text-muted">Window duration</dt>
                <dd className="geo-mono mt-1 font-medium tabular-nums text-text">
                  {windowDuration ?? '—'}
                </dd>
              </div>
              <div className="min-w-0">
                <dt className="font-medium text-text-muted">Service uptime</dt>
                <dd className="geo-mono mt-1 font-semibold tabular-nums text-accent">
                  {formatDuration(data.uptime_seconds)}
                </dd>
              </div>
            </dl>
          </section>

          {data.webhook_failures > 0 ? (
            <div
              role="alert"
              aria-live="polite"
              className="flex flex-col gap-3 rounded-geo border border-warning/40 bg-warning/10 px-4 py-3 text-sm sm:flex-row sm:items-center sm:justify-between"
            >
              <div className="min-w-0">
                <p className="font-medium tabular-nums text-warning">
                  {formatMetricNumber(data.webhook_failures, 0)} carrier webhook failure
                  {data.webhook_failures === 1 ? '' : 's'} recorded in this window.
                </p>
                <p className="mt-1 text-xs text-text-muted">
                  Inspect the Events view for consent-denied or rejected carrier callbacks.
                </p>
              </div>
              <Button
                asChild
                variant="secondary"
                size="md"
                className="min-h-11 shrink-0 self-start sm:self-center"
              >
                <Link to={ADMIN_ROUTES.events}>Inspect carrier events</Link>
              </Button>
            </div>
          ) : null}

          <section aria-labelledby="metrics-presence-heading">
            <h2 id="metrics-presence-heading" className="text-sm font-semibold text-text">
              Presence &amp; activity
            </h2>
            <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-2 xl:grid-cols-4">
              <div className="min-w-0 rounded-geo border border-border bg-surface p-4">
                <p className="text-xs font-medium text-text-muted">Live devices active</p>
                <p className="geo-mono mt-2 text-2xl font-semibold tabular-nums text-accent-2">
                  {formatMetricNumber(data.live_devices_active, 0)}
                </p>
                <p className="mt-1 text-xs text-text-muted">
                  Volatile presence in Redis (TTL ≤ 90s)
                </p>
              </div>

              <div className="min-w-0 rounded-geo border border-border bg-surface p-4">
                <p className="text-xs font-medium text-text-muted">Enrolled devices</p>
                <p className="geo-mono mt-2 text-2xl font-semibold tabular-nums text-text">
                  {formatMetricNumber(data.enrolled_devices_total, 0)}
                </p>
                <p className="mt-1 text-xs text-text-muted">Authorized owner tracking endpoints</p>
              </div>

              <div className="min-w-0 rounded-geo border border-border bg-surface p-4">
                <p className="text-xs font-medium text-text-muted">Active trips</p>
                <p className="geo-mono mt-2 text-2xl font-semibold tabular-nums text-accent">
                  {formatMetricNumber(data.active_trips_total, 0)}
                </p>
                <p className="mt-1 text-xs text-text-muted">Opt-in durable recording sessions</p>
              </div>

              <div className="min-w-0 rounded-geo border border-border bg-surface p-4">
                <p className="text-xs font-medium text-text-muted">Live WebSocket clients</p>
                <p className="geo-mono mt-2 text-2xl font-semibold tabular-nums text-text">
                  {formatMetricNumber(data.live_ws_clients, 0)}
                </p>
                <p className="mt-1 break-words text-xs text-text-muted">
                  Active /ws/v1/live subscribers
                </p>
              </div>
            </div>
          </section>

          <section aria-labelledby="metrics-telemetry-heading">
            <h2 id="metrics-telemetry-heading" className="text-sm font-semibold text-text">
              Ingestion, alerts &amp; webhooks
            </h2>
            <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-2 xl:grid-cols-4">
              <div className="min-w-0 rounded-geo border border-border bg-surface p-4">
                <p className="text-xs font-medium text-text-muted">Ingest points / sec</p>
                <p className="geo-mono mt-2 text-2xl font-semibold tabular-nums text-text">
                  {formatMetricNumber(data.ingest_points_per_sec, 2)}
                </p>
                <p className="mt-1 text-xs text-text-muted">Telemetry ingress rate</p>
              </div>

              <div className="min-w-0 rounded-geo border border-border bg-surface p-4">
                <p className="text-xs font-medium text-text-muted">Alert rate / hour</p>
                <p className="geo-mono mt-2 text-2xl font-semibold tabular-nums text-text">
                  {formatMetricNumber(data.alert_rate_per_hour, 1)}
                </p>
                <p className="mt-1 text-xs text-text-muted">Geofence, trust, and system alerts</p>
              </div>

              <div className="min-w-0 rounded-geo border border-border bg-surface p-4">
                <p className="text-xs font-medium text-text-muted">Webhook events accepted</p>
                <p className="geo-mono mt-2 text-2xl font-semibold tabular-nums text-success">
                  {formatMetricNumber(data.webhook_events_accepted, 0)}
                </p>
                <p className="mt-1 text-xs text-text-muted">Verified CAMARA callbacks accepted</p>
              </div>

              <div className="min-w-0 rounded-geo border border-border bg-surface p-4">
                <p className="text-xs font-medium text-text-muted">Webhook failures</p>
                <p
                  className={`geo-mono mt-2 text-2xl font-semibold tabular-nums ${
                    data.webhook_failures > 0 ? 'text-critical' : 'text-success'
                  }`}
                >
                  {formatMetricNumber(data.webhook_failures, 0)}
                </p>
                <p className="mt-1 text-xs text-text-muted">Rejected or consent-denied webhooks</p>
              </div>
            </div>
          </section>
        </div>
      ) : null}
    </AdminDemoPage>
  );
}
