import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState, isAuthBarrierError } from '@geo/api-client';
import { Button } from '@geo/ui';
import { EvidenceModeBadge } from '../components/EvidenceModeBadge';
import { classifyAdminError, formatTimestamp } from '../lib/adminFormat';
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
            className="rounded-geo border border-border bg-surface p-4 text-sm text-text"
          >
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-text-muted">Mode:</span>
                <span className="geo-mono font-semibold text-accent">{data.mode}</span>
                <EvidenceModeBadge simulated={isSimulated} />
              </div>

              <div className="flex flex-wrap items-center gap-2 text-xs">
                <span className="text-text-muted">Upstream:</span>
                <span
                  className={`geo-mono inline-flex items-center rounded-md px-2 py-0.5 font-medium ${upstreamBadgeClass(upstreamStatus)}`}
                >
                  {upstreamStatus}
                </span>
              </div>
            </div>

            <p className="mt-3 text-text-muted">{data.label_policy}</p>

            <dl className="mt-4 grid gap-3 sm:grid-cols-2">
              <div className="rounded-geo border border-border bg-bg/50 p-3 text-xs">
                <dt className="text-text-muted">Upstream probe status</dt>
                <dd className="geo-mono mt-1 text-sm font-medium text-text">{upstreamStatus}</dd>
              </div>
              <div className="rounded-geo border border-border bg-bg/50 p-3 text-xs">
                <dt className="text-text-muted">Last checked</dt>
                <dd
                  className="geo-mono mt-1 text-sm font-medium text-text"
                  title={data.checked_at ?? undefined}
                >
                  {formatTimestamp(data.checked_at)}
                </dd>
              </div>
            </dl>

            {isSimulated || upstreamStatus === 'unset' ? (
              <div
                role="status"
                aria-live="polite"
                className="mt-4 rounded-geo border border-warning/40 bg-warning/10 px-3 py-2.5 text-xs text-warning"
              >
                {isSimulated
                  ? 'Simulator mode is active — carrier verification and geofencing signals are labeled Simulated, not live provider evidence.'
                  : 'Provider upstream status is unset — verify carrier adapter credentials and reachability.'}
              </div>
            ) : upstreamStatus === 'degraded' || upstreamStatus === 'down' ? (
              <div
                role="alert"
                aria-live="polite"
                className="mt-4 rounded-geo border border-critical/40 bg-critical/10 px-3 py-2.5 text-xs text-critical"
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
        </div>
      ) : null}
    </AdminDemoPage>
  );
}
