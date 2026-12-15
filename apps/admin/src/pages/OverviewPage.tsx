import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState, isAuthBarrierError } from '@geo/api-client';
import { AdminDemoPage } from './AdminDemoPage';

export function OverviewPage() {
  const healthQ = useQuery({
    queryKey: ['admin', 'health'],
    queryFn: () => api.admin.health(),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });
  const devicesQ = useQuery({
    queryKey: ['devices'],
    queryFn: () => api.devices.list(),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });
  const metricsQ = useQuery({
    queryKey: ['admin', 'metrics'],
    queryFn: () => api.admin.metrics(),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });
  const auditQ = useQuery({
    queryKey: ['admin', 'audit'],
    queryFn: () => api.admin.audit(),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });

  const authBarrier =
    isAuthBarrierError(healthQ.error) ||
    isAuthBarrierError(devicesQ.error) ||
    isAuthBarrierError(metricsQ.error) ||
    isAuthBarrierError(auditQ.error);

  // Prefer a full auth/step-up error over "partial" when some feeds (e.g. devices)
  // succeed without step-up while admin routes return 403.
  const derivedState = authBarrier
    ? 'error'
    : deriveViewState([healthQ, devicesQ, metricsQ, auditQ], false);

  const cards = [
    {
      label: 'Health',
      value: healthQ.data?.status ?? '—',
    },
    {
      label: 'Devices enrolled',
      value: String(devicesQ.data?.devices.length ?? '—'),
    },
    {
      label: 'Live WS clients',
      value: String(metricsQ.data?.live_ws_clients ?? '—'),
    },
    {
      label: 'Audit events (page)',
      value: String(auditQ.data?.events.length ?? '—'),
    },
  ];

  return (
    <AdminDemoPage
      title="Overview"
      description="Privileged control-plane status."
      derivedState={derivedState}
      errorDescription={
        authBarrier
          ? 'Admin APIs require an authenticated owner session with a fresh step-up. Sign in on the public app, then complete step-up.'
          : 'Admin API unreachable.'
      }
      onRetry={() => {
        void healthQ.refetch();
        void devicesQ.refetch();
        void metricsQ.refetch();
        void auditQ.refetch();
      }}
      partialDescription="Some admin feeds failed — showing available metrics only."
    >
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        {cards.map((c) => (
          <div key={c.label} className="rounded-geo border border-border bg-surface p-4">
            <p className="text-xs text-text-muted">{c.label}</p>
            <p className="mt-2 font-mono text-2xl text-text">{c.value}</p>
          </div>
        ))}
      </div>
      {healthQ.data ? (
        <p className="mt-4 text-sm text-text-muted">
          Checked {new Date(healthQ.data.checked_at).toLocaleString()}
          {healthQ.data.version ? ` · ${healthQ.data.version}` : ''}
        </p>
      ) : null}
    </AdminDemoPage>
  );
}
