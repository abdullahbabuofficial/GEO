import { Link, useNavigate } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState } from '@geo/api-client';
import { APP_ROUTES, deviceDetailPath } from '@geo/config';
import { DemoPage } from '../components/DemoPage';

function formatLastSeen(iso?: string) {
  if (!iso) return 'never';
  const ms = Date.now() - new Date(iso).getTime();
  if (Number.isNaN(ms)) return iso;
  if (ms < 60_000) return `${Math.max(1, Math.round(ms / 1000))}s ago`;
  if (ms < 3_600_000) return `${Math.round(ms / 60_000)}m ago`;
  return `${Math.round(ms / 3_600_000)}h ago`;
}

export function DevicesPage() {
  const navigate = useNavigate();
  const devicesQ = useQuery({
    queryKey: ['devices'],
    queryFn: () => api.devices.list(),
  });
  const devices = devicesQ.data?.devices ?? [];
  const derivedState = deriveViewState([devicesQ], devicesQ.isSuccess && devices.length === 0);

  return (
    <DemoPage
      title="Devices"
      description="Authorized tracking endpoints. Enrollment requires on-device confirmation."
      emptyTitle="No enrolled devices"
      emptyActionLabel="Enroll device"
      onEmptyAction={() => navigate(APP_ROUTES.enroll)}
      derivedState={derivedState}
      onRetry={() => void devicesQ.refetch()}
    >
      <ul className="space-y-2">
        {devices.map((d) => (
          <li key={d.id}>
            <Link
              to={deviceDetailPath(d.id)}
              className="flex items-center justify-between rounded-geo border border-border bg-surface px-4 py-3 transition hover:border-accent/40"
            >
              <div>
                <p className="font-medium text-text">{d.label}</p>
                <p className="text-xs text-text-muted">
                  {d.status} · {d.platform} · last seen {formatLastSeen(d.last_seen_at)}
                </p>
              </div>
              <span className="geo-mono text-xs text-accent">{d.status}</span>
            </Link>
          </li>
        ))}
      </ul>
    </DemoPage>
  );
}
