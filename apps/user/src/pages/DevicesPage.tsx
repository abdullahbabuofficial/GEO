import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState, type DeviceStatus } from '@geo/api-client';
import { APP_ROUTES, deviceDetailPath } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

function formatLastSeen(iso?: string) {
  if (!iso) return 'never';
  const ms = Date.now() - new Date(iso).getTime();
  if (Number.isNaN(ms)) return iso;
  if (ms < 60_000) return `${Math.max(1, Math.round(ms / 1000))}s ago`;
  if (ms < 3_600_000) return `${Math.round(ms / 60_000)}m ago`;
  return `${Math.round(ms / 3_600_000)}h ago`;
}

function deviceStatusBadgeClass(status: DeviceStatus | string): string {
  if (status === 'active') return 'bg-success/15 text-success';
  if (status === 'revoked') return 'bg-critical/15 text-critical';
  return 'bg-surface-elevated text-text-muted';
}

export function DevicesPage() {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const devicesQ = useQuery({
    queryKey: ['devices'],
    queryFn: () => api.devices.list(),
  });
  const devices = devicesQ.data?.devices ?? [];
  const derivedState = deriveViewState([devicesQ], devicesQ.isSuccess && devices.length === 0);
  const resolvedState = params.get('state') ?? derivedState;
  const showHeaderAction = resolvedState === 'active' || resolvedState === 'partial';

  return (
    <DemoPage
      title="Devices"
      description="Authorized tracking endpoints. Enrollment requires on-device confirmation."
      headerActions={
        showHeaderAction ? (
          <Button asChild size="md" className="min-h-11">
            <Link to={APP_ROUTES.enroll}>Enroll device</Link>
          </Button>
        ) : undefined
      }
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
              className="group flex min-h-11 items-center justify-between gap-3 rounded-geo border border-border bg-surface px-4 py-3 transition hover:border-accent/40"
            >
              <div className="min-w-0">
                <p className="truncate font-medium text-text">{d.label}</p>
                <p className="mt-0.5 text-xs tabular-nums text-text-muted">
                  {d.platform} · last seen {formatLastSeen(d.last_seen_at)}
                </p>
              </div>
              <div className="flex shrink-0 items-center gap-2.5">
                <span
                  className={`geo-mono inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium capitalize ${deviceStatusBadgeClass(d.status)}`}
                >
                  {d.status}
                </span>
                <span
                  aria-hidden="true"
                  className="text-sm text-text-muted transition group-hover:translate-x-0.5 group-hover:text-accent"
                >
                  →
                </span>
              </div>
            </Link>
          </li>
        ))}
      </ul>
    </DemoPage>
  );
}
