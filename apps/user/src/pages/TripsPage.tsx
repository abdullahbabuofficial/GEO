import { Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState } from '@geo/api-client';
import { tripDetailPath } from '@geo/config';
import { DemoPage } from '../components/DemoPage';

function formatDistance(m?: number) {
  if (m == null) return '—';
  if (m < 1000) return `${Math.round(m)} m`;
  return `${(m / 1000).toFixed(1)} km`;
}

function formatDuration(startedAt: string, endedAt?: string) {
  const end = endedAt ? new Date(endedAt).getTime() : Date.now();
  const mins = Math.max(0, Math.round((end - new Date(startedAt).getTime()) / 60_000));
  return `${mins} min`;
}

export function TripsPage() {
  const tripsQ = useQuery({
    queryKey: ['trips'],
    queryFn: () => api.trips.list(),
  });
  const devicesQ = useQuery({
    queryKey: ['devices'],
    queryFn: () => api.devices.list(),
  });

  const trips = tripsQ.data?.trips ?? [];
  const deviceLabel = new Map((devicesQ.data?.devices ?? []).map((d) => [d.id, d.label]));
  const derivedState = deriveViewState(
    [tripsQ, devicesQ],
    tripsQ.isSuccess && trips.length === 0,
  );

  return (
    <DemoPage
      title="Trips"
      description="Durable route history only exists after explicit recording."
      emptyTitle="No recorded trips"
      derivedState={derivedState}
      onRetry={() => {
        void tripsQ.refetch();
        void devicesQ.refetch();
      }}
      partialDescription="Trip list loaded; device labels may be incomplete."
    >
      <ul className="space-y-2">
        {trips.map((t) => (
          <li key={t.id}>
            <Link
              to={tripDetailPath(t.id)}
              className="flex min-h-11 items-center justify-between rounded-geo border border-border bg-surface px-4 py-3 hover:bg-surface-elevated"
            >
              <div>
                <p className="font-medium text-text">
                  {deviceLabel.get(t.device_id) ?? t.device_id.slice(0, 8)}
                </p>
                <p className="text-xs text-text-muted">
                  {formatDistance(t.distance_m)} · {formatDuration(t.started_at, t.ended_at)} ·{' '}
                  {t.point_count} pts
                </p>
              </div>
              <span className="geo-mono text-xs capitalize text-accent-2">{t.status}</span>
            </Link>
          </li>
        ))}
      </ul>
    </DemoPage>
  );
}
