import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState, isUnauthorizedError } from '@geo/api-client';
import { AdminDemoPage } from './AdminDemoPage';

export function CarriersPage() {
  const carriersQ = useQuery({
    queryKey: ['admin', 'carriers'],
    queryFn: () => api.admin.carriers(),
    retry: (count, err) => !isUnauthorizedError(err) && count < 2,
  });

  const derivedState = deriveViewState([carriersQ], false);
  const data = carriersQ.data;
  const unauthorized = isUnauthorizedError(carriersQ.error);

  return (
    <AdminDemoPage
      title="Carriers"
      description="CAMARA simulator and provider settings. Simulated evidence is always labeled."
      derivedState={derivedState}
      errorDescription={
        unauthorized
          ? 'Sign in and complete admin step-up to load carrier status.'
          : 'Admin API unreachable.'
      }
      onRetry={() => void carriersQ.refetch()}
    >
      <div className="rounded-geo border border-border bg-surface p-4 text-sm text-text">
        {data ? (
          <>
            <p>
              Mode:{' '}
              <span className="font-mono text-accent">{data.mode}</span>
            </p>
            <p className="mt-2 text-text-muted">{data.label_policy}</p>
            <p className="mt-2">
              Upstream:{' '}
              <span className="font-mono">
                {data.upstream_status ?? 'unset'}
              </span>
            </p>
            {data.mode === 'simulator' || data.upstream_status === 'unset' ? (
              <p className="mt-2 text-warning">
                Provider credentials not configured — sandbox / simulator only.
              </p>
            ) : null}
          </>
        ) : (
          <p className="text-text-muted">No carrier config returned.</p>
        )}
        <p className="mt-2 text-text-muted">
          Specs pinned: Geofencing 0.6.0 · Location Verification 3.1.0 · SIM Swap 2.2.0 · CAMARA
          r4.3
        </p>
      </div>
    </AdminDemoPage>
  );
}
