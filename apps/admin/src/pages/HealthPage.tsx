import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState, isUnauthorizedError } from '@geo/api-client';
import { AdminDemoPage } from './AdminDemoPage';

function statusClass(status: string) {
  if (status === 'ok' || status === 'healthy') return 'text-success';
  if (status === 'degraded' || status === 'simulated') return 'text-warning';
  return 'text-critical';
}

export function HealthPage() {
  const healthQ = useQuery({
    queryKey: ['admin', 'health'],
    queryFn: () => api.admin.health(),
    refetchInterval: 30_000,
    retry: (count, err) => !isUnauthorizedError(err) && count < 2,
  });

  const components = healthQ.data?.components ?? [];
  const unauthorized = isUnauthorizedError(healthQ.error);
  const derivedState = deriveViewState(
    [healthQ],
    healthQ.isSuccess && components.length === 0,
  );

  return (
    <AdminDemoPage
      title="Health"
      description="Service readiness and dependency health."
      derivedState={derivedState}
      errorDescription={
        unauthorized
          ? 'Sign in and complete admin step-up to load health.'
          : 'Admin API unreachable.'
      }
      onRetry={() => void healthQ.refetch()}
      partialDescription="Overall health degraded — inspect components below."
    >
      {healthQ.data ? (
        <p className="mb-3 text-sm text-text-muted">
          Aggregate:{' '}
          <span className={statusClass(healthQ.data.status)}>{healthQ.data.status}</span>
          {' · '}
          {new Date(healthQ.data.checked_at).toLocaleString()}
        </p>
      ) : null}
      <ul className="divide-y divide-border rounded-geo border border-border bg-surface">
        {components.map((d) => (
          <li key={d.name} className="flex justify-between gap-3 px-4 py-3 text-sm">
            <span className="font-mono text-text">{d.name}</span>
            <span className={statusClass(d.status)}>
              {d.status}
              {d.latency_ms != null ? ` · ${Math.round(d.latency_ms)}ms` : ''}
            </span>
          </li>
        ))}
      </ul>
    </AdminDemoPage>
  );
}
