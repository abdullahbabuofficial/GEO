import { Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState } from '@geo/api-client';
import { APP_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function HomePage() {
  const devicesQ = useQuery({
    queryKey: ['devices'],
    queryFn: () => api.devices.list(),
  });
  const alertsQ = useQuery({
    queryKey: ['alerts'],
    queryFn: () => api.alerts.list(),
  });

  const devices = devicesQ.data?.devices ?? [];
  const alerts = alertsQ.data?.alerts ?? [];
  const activeDevices = devices.filter((d) => d.status === 'active');
  const openAlerts = alerts.filter((a) => !a.acked_at && !a.dismissed_at);

  const derivedState = deriveViewState(
    [devicesQ, alertsQ],
    devices.length === 0 && alerts.length === 0 && (devicesQ.isSuccess || alertsQ.isSuccess),
  );

  const emptyContent = (
    <section
      aria-label="Get started"
      className="w-full space-y-6 rounded-geo border border-dashed border-border bg-surface/80 p-6 lg:p-8"
    >
      <div className="space-y-2">
        <h2 className="text-lg font-semibold text-text">No devices enrolled</h2>
        <p className="max-w-2xl text-sm text-text-muted">
          Confirm enrollment on a tracking device to begin monitoring. Live positions remain
          volatile (Redis TTL ≤ 90s) unless you explicitly start recording a trip.
        </p>
      </div>

      <div className="grid w-full gap-4 md:grid-cols-3">
        <div className="flex flex-col justify-between gap-4 rounded-geo border border-border bg-surface-elevated/60 p-4">
          <div className="space-y-1">
            <p className="text-sm font-semibold text-text">Enroll a device</p>
            <p className="text-xs text-text-muted">
              Generate an expiring QR code and token to authorize your phone or browser.
            </p>
          </div>
          <Button asChild className="min-h-11 w-full">
            <Link to={APP_ROUTES.enroll}>Enroll device</Link>
          </Button>
        </div>

        <div className="flex flex-col justify-between gap-4 rounded-geo border border-border bg-surface-elevated/60 p-4">
          <div className="space-y-1">
            <p className="text-sm font-semibold text-text">Live map</p>
            <p className="text-xs text-text-muted">
              Review foreground tracking controls, accuracy rings, and geofence boundaries.
            </p>
          </div>
          <Button asChild variant="secondary" className="min-h-11 w-full">
            <Link to={APP_ROUTES.map}>Open live map</Link>
          </Button>
        </div>

        <div className="flex flex-col justify-between gap-4 rounded-geo border border-border bg-surface-elevated/60 p-4">
          <div className="space-y-1">
            <p className="text-sm font-semibold text-text">Privacy consents</p>
            <p className="text-xs text-text-muted">
              Manage explicit permissions for live tracking, trip recording, and carrier evidence.
            </p>
          </div>
          <Button asChild variant="secondary" className="min-h-11 w-full">
            <Link to={APP_ROUTES.privacy}>Privacy settings</Link>
          </Button>
        </div>
      </div>
    </section>
  );

  return (
    <DemoPage
      title="Home"
      description="Live posture for enrolled devices. Coordinates remain volatile unless you start a trip."
      emptyTitle="No devices enrolled"
      emptyDescription="Confirm enrollment on a tracking device to begin monitoring."
      emptyContent={emptyContent}
      derivedState={derivedState}
      onRetry={() => {
        void devicesQ.refetch();
        void alertsQ.refetch();
      }}
      partialDescription="Some feeds failed. Showing partial device and alert data."
    >
      <div className="grid gap-4 md:grid-cols-3">
        <div className="rounded-geo border border-border bg-surface p-4">
          <p className="text-xs uppercase tracking-wide text-text-muted">Active</p>
          <p className="mt-2 font-mono text-3xl text-accent">{activeDevices.length}</p>
        </div>
        <div className="rounded-geo border border-border bg-surface p-4">
          <p className="text-xs uppercase tracking-wide text-text-muted">Enrolled</p>
          <p className="mt-2 font-mono text-3xl text-text">{devices.length}</p>
        </div>
        <div className="rounded-geo border border-border bg-surface p-4">
          <p className="text-xs uppercase tracking-wide text-text-muted">Open alerts</p>
          <p className="mt-2 font-mono text-3xl text-warning">{openAlerts.length}</p>
        </div>
      </div>

      <section className="mt-2">
        <div className="mb-2 flex items-center justify-between">
          <h2 className="text-sm font-semibold text-text">Recent alerts</h2>
          <Button asChild variant="ghost" size="sm">
            <Link to={APP_ROUTES.alerts}>View all</Link>
          </Button>
        </div>
        {openAlerts.length === 0 ? (
          <p className="rounded-geo border border-border bg-surface px-4 py-3 text-sm text-text-muted">
            No open alerts.
          </p>
        ) : (
          <ul className="divide-y divide-border rounded-geo border border-border bg-surface">
            {openAlerts.slice(0, 5).map((a) => (
              <li key={a.id} className="flex items-center justify-between gap-3 px-4 py-3 text-sm">
                <div>
                  <p className="font-medium text-text">{a.title}</p>
                  <p className="text-text-muted">{a.body}</p>
                </div>
                <span className="geo-mono text-xs text-text-muted">
                  {new Date(a.created_at).toLocaleTimeString()}
                </span>
              </li>
            ))}
          </ul>
        )}
      </section>
    </DemoPage>
  );
}
