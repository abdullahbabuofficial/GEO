import { Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState, isAuthBarrierError } from '@geo/api-client';
import { ADMIN_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { EvidenceModeBadge } from '../components/EvidenceModeBadge';
import { classifyAdminError, formatRelativeMinutes, formatTimestamp } from '../lib/adminFormat';
import { AdminDemoPage } from './AdminDemoPage';

function upstreamBadgeClass(status?: string): string {
  const normalized = (status ?? '').toLowerCase();
  if (normalized === 'ok') return 'bg-success/15 text-success';
  if (normalized === 'degraded' || normalized === 'unset') return 'bg-warning/15 text-warning';
  if (normalized === 'down' || normalized === 'error' || normalized === 'unreachable') {
    return 'bg-critical/15 text-critical';
  }
  return 'bg-surface-elevated text-text-muted';
}

export function CarriersPage() {
  const carriersQ = useQuery({
    queryKey: ['admin', 'carriers'],
    queryFn: () => api.admin.carriers(),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });

  const data = carriersQ.data;
  const derivedState = deriveViewState([carriersQ], carriersQ.isSuccess && !data);
  const errorInfo = classifyAdminError(carriersQ.error, {
    authDescription:
      'Sign in and complete hardware passkey verification to load carrier status.',
    fallbackDescription: 'Could not load carrier status. Try again shortly.',
  });

  const isSimulated = data ? (data.simulated ?? data.mode === 'simulator') : true;
  const upstreamStatus = data?.upstream_status || 'unset';
  const checkedRelative = formatRelativeMinutes(data?.checked_at);

  return (
    <AdminDemoPage
      title="Carriers"
      description="CAMARA simulator and provider settings. Simulated evidence is always labeled."
      derivedState={derivedState}
      errorTitle={errorInfo.title}
      errorDescription={errorInfo.description}
      emptyTitle="No carrier status returned"
      emptyDescription="The carrier status endpoint did not return configuration data."
      onRetry={() => void carriersQ.refetch()}
      headerActions={
        <Button
          variant="secondary"
          size="md"
          className="min-h-11"
          disabled={carriersQ.isFetching}
          onClick={() => void carriersQ.refetch()}
        >
          {carriersQ.isFetching ? 'Probing…' : 'Refresh'}
        </Button>
      }
    >
      {data ? (
        <div className="space-y-4">
          <section
            aria-label="Carrier integration status"
            className="rounded-geo border border-border bg-surface p-4 text-sm text-text sm:p-5"
          >
            <div className="flex flex-wrap items-start justify-between gap-4 border-b border-border pb-4">
              <div className="min-w-0">
                <p className="text-xs font-medium text-text-muted">Active integration mode</p>
                <div className="mt-1.5 flex flex-wrap items-center gap-2">
                  <span className="geo-mono break-words text-lg font-semibold text-accent">
                    {data.mode}
                  </span>
                  <EvidenceModeBadge simulated={isSimulated} />
                </div>
              </div>

              <div className="flex flex-col items-start gap-1 sm:items-end">
                <span className="text-xs font-medium text-text-muted">Upstream status</span>
                <span
                  className={`geo-mono inline-flex shrink-0 items-center whitespace-nowrap rounded-md px-2.5 py-1 text-xs font-medium ${upstreamBadgeClass(upstreamStatus)}`}
                >
                  {upstreamStatus}
                </span>
              </div>
            </div>

            <p className="mt-4 break-words text-sm text-text-muted">{data.label_policy}</p>

            <dl className="mt-4 grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div className="min-w-0 rounded-geo border border-border bg-bg/50 p-3.5 text-xs">
                <dt className="font-medium text-text-muted">Upstream probe status</dt>
                <dd className="geo-mono mt-1.5 break-words text-sm font-semibold text-text">
                  {upstreamStatus}
                </dd>
                <dd className="mt-1 text-xs text-text-muted">
                  {isSimulated
                    ? 'Local CAMARA simulator adapter target'
                    : 'Configured external carrier adapter endpoint'}
                </dd>
              </div>
              <div className="min-w-0 rounded-geo border border-border bg-bg/50 p-3.5 text-xs">
                <dt className="font-medium text-text-muted">Last checked</dt>
                <dd
                  className="geo-mono mt-1.5 break-words text-sm font-semibold tabular-nums text-text"
                  title={data.checked_at ?? undefined}
                >
                  {formatTimestamp(data.checked_at)}
                </dd>
                <dd className="mt-1 text-xs text-text-muted">
                  {checkedRelative ? `Updated ${checkedRelative}` : 'Live status from control plane'}
                </dd>
              </div>
            </dl>

            {isSimulated || upstreamStatus === 'unset' ? (
              <div
                role="status"
                aria-live="polite"
                className="mt-4 rounded-geo border border-warning/40 bg-warning/10 px-3.5 py-2.5 text-xs text-warning"
              >
                {isSimulated
                  ? 'Simulator mode is active — carrier verification and geofencing signals are labeled Simulated, not live provider evidence.'
                  : 'Provider upstream status is unset — verify carrier adapter credentials and reachability.'}
              </div>
            ) : upstreamStatus === 'degraded' || upstreamStatus === 'down' ? (
              <div
                role="alert"
                aria-live="polite"
                className="mt-4 rounded-geo border border-critical/40 bg-critical/10 px-3.5 py-2.5 text-xs text-critical"
              >
                Carrier upstream probe reported <span className="geo-mono">{upstreamStatus}</span>.
                Advisory trust enrichment may be degraded until upstream connectivity recovers.
              </div>
            ) : null}

            <p className="mt-4 text-xs text-text-muted">
              Specs pinned: Geofencing 0.6.0 · Location Verification 3.1.0 · SIM Swap 2.2.0 · CAMARA
              r4.3
            </p>
          </section>

          <section
            aria-labelledby="carrier-operations-heading"
            className="flex flex-col gap-3 rounded-geo border border-border bg-surface p-4 sm:flex-row sm:items-center sm:justify-between sm:p-5"
          >
            <div className="min-w-0">
              <h2 id="carrier-operations-heading" className="text-sm font-semibold text-text">
                Carrier operations
              </h2>
              <p className="mt-0.5 text-xs text-text-muted">
                Manage active CAMARA webhook subscriptions or inspect redacted carrier callbacks.
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <Button asChild variant="secondary" size="md" className="min-h-11">
                <Link to={ADMIN_ROUTES.subscriptions}>Manage subscriptions</Link>
              </Button>
              <Button asChild variant="outline" size="md" className="min-h-11">
                <Link to={ADMIN_ROUTES.events}>Inspect carrier events</Link>
              </Button>
            </div>
          </section>
        </div>
      ) : null}
    </AdminDemoPage>
  );
}
