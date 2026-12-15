import { useParams, Link } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, deriveViewState } from '@geo/api-client';
import { APP_ROUTES } from '@geo/config';
import { Button, Switch } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function DeviceDetailPage() {
  const { id: deviceId = '' } = useParams();
  const qc = useQueryClient();

  const deviceQ = useQuery({
    queryKey: ['devices', deviceId],
    queryFn: () => api.devices.get(deviceId),
    enabled: Boolean(deviceId),
  });

  const liveQ = useQuery({
    queryKey: ['locations', 'live'],
    queryFn: () => api.locations.live(),
    refetchInterval: 15_000,
  });

  const startMut = useMutation({
    mutationFn: () => api.sessions.start({ device_id: deviceId, record: false }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['locations', 'live'] }),
  });
  const stopMut = useMutation({
    mutationFn: () => api.sessions.stop({ device_id: deviceId }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['locations', 'live'] }),
  });
  const revokeMut = useMutation({
    mutationFn: () => api.devices.revoke(deviceId),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['devices'] }),
  });

  const device = deviceQ.data;
  const live = liveQ.data?.points.find((p) => p.device_id === deviceId);
  const derivedState = deriveViewState(
    [deviceQ],
    deviceQ.isSuccess && !device,
  );

  const trackingOn = Boolean(live && !live.stale);

  return (
    <DemoPage
      title={device?.label ?? 'Device'}
      description={
        device
          ? `Device ${device.id}. Live coordinates are never persisted beyond Redis TTL.`
          : 'Loading device…'
      }
      derivedState={derivedState}
      onRetry={() => {
        void deviceQ.refetch();
        void liveQ.refetch();
      }}
      emptyTitle="Device not found"
      partialDescription="Device loaded; live location feed failed."
    >
      {device ? (
        <div className="space-y-4">
          <dl className="grid gap-3 rounded-geo border border-border bg-surface p-4 sm:grid-cols-2">
            <div>
              <dt className="text-xs text-text-muted">Status</dt>
              <dd className="mt-1 font-medium capitalize text-text">{device.status}</dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Platform</dt>
              <dd className="mt-1 font-medium text-text">{device.platform}</dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Last seen</dt>
              <dd className="mt-1 font-medium text-text">
                {device.last_seen_at
                  ? new Date(device.last_seen_at).toLocaleString()
                  : 'never'}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Live accuracy</dt>
              <dd className="mt-1 font-mono text-text">
                {live?.accuracy_m != null ? `±${Math.round(live.accuracy_m)} m` : 'n/a'}
              </dd>
            </div>
          </dl>

          <label className="flex items-center justify-between rounded-geo border border-border bg-surface px-4 py-3">
            <span className="text-sm text-text">Allow live tracking</span>
            <Switch
              checked={trackingOn}
              onCheckedChange={(on) => {
                if (on) startMut.mutate();
                else stopMut.mutate();
              }}
              disabled={startMut.isPending || stopMut.isPending || device.status !== 'active'}
            />
          </label>

          <div className="flex flex-wrap gap-2">
            <Button asChild variant="secondary">
              <Link to={APP_ROUTES.devices}>Back to devices</Link>
            </Button>
            <Button
              variant="danger"
              disabled={revokeMut.isPending || device.status === 'revoked'}
              onClick={() => revokeMut.mutate()}
            >
              Revoke device
            </Button>
          </div>
        </div>
      ) : null}
    </DemoPage>
  );
}
