import { useQuery } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isAuthBarrierError,
  isOfflineError,
  isServiceUnavailable,
} from '@geo/api-client';
import { AdminDemoPage } from './AdminDemoPage';

export function CarriersPage() {
  const carriersQ = useQuery({
    queryKey: ['admin', 'carriers'],
    queryFn: () => api.admin.carriers(),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });

  const derivedState = deriveViewState([carriersQ], false);
  const data = carriersQ.data;
  const authBarrier = isAuthBarrierError(carriersQ.error);
  const serviceUnavailable = isServiceUnavailable(carriersQ.error);
  const offline = isOfflineError(carriersQ.error);

  const errorTitle = authBarrier
    ? 'Verification required'
    : serviceUnavailable
      ? 'Service unavailable'
      : offline
        ? 'You are offline'
        : undefined;

  const errorDescription = authBarrier
    ? 'Sign in and complete hardware passkey verification to load carrier status.'
    : serviceUnavailable
      ? 'Service unavailable. Try again shortly.'
      : offline
        ? 'You appear to be offline. Reconnect to the network and try again.'
        : 'Could not load carrier status. Try again shortly.';

  return (
    <AdminDemoPage
      title="Carriers"
      description="CAMARA simulator and provider settings. Simulated evidence is always labeled."
      derivedState={derivedState}
      errorTitle={errorTitle}
      errorDescription={errorDescription}
      onRetry={() => void carriersQ.refetch()}
    >
      <div className="rounded-geo border border-border bg-surface p-4 text-sm text-text">
        {data ? (
          <>
            <div className="flex flex-wrap items-center gap-2">
              <span>Mode:</span>
              <span className="font-mono text-accent">{data.mode}</span>
              {data.mode === 'simulator' ? (
                <span className="geo-mono inline-flex items-center rounded-md border border-warning/40 bg-warning/15 px-2 py-0.5 text-xs font-medium text-warning">
                  Simulated
                </span>
              ) : null}
            </div>
            <p className="mt-2 text-text-muted">{data.label_policy}</p>
            <p className="mt-2">
              Upstream:{' '}
              <span className="font-mono">{data.upstream_status ?? 'unset'}</span>
            </p>
            {data.mode === 'simulator' || data.upstream_status === 'unset' ? (
              <p className="mt-2 text-warning">
                Provider credentials not configured — sandbox / simulator only.
              </p>
            ) : null}
          </>
        ) : (
          <p className="text-text-muted">No carrier configuration returned.</p>
        )}
        <p className="mt-3 text-xs text-text-muted">
          Specs pinned: Geofencing 0.6.0 · Location Verification 3.1.0 · SIM Swap 2.2.0 · CAMARA
          r4.3
        </p>
      </div>
    </AdminDemoPage>
  );
}
