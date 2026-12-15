import { useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isApiClientError,
  isConsentDenied,
  isServiceUnavailable,
} from '@geo/api-client';
import { APP_ROUTES } from '@geo/config';
import { Button, Switch } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function DeviceDetailPage() {
  const { id: deviceId = '' } = useParams();
  const qc = useQueryClient();
  const [consentDenied, setConsentDenied] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);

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
    onSuccess: () => {
      setConsentDenied(false);
      setActionError(null);
      void qc.invalidateQueries({ queryKey: ['locations', 'live'] });
    },
    onError: (err) => {
      if (isConsentDenied(err)) {
        setConsentDenied(true);
        setActionError(null);
        return;
      }
      setConsentDenied(false);
      setActionError(
        isServiceUnavailable(err)
          ? 'Service unavailable. Try again shortly.'
          : isApiClientError(err)
            ? err.message
            : 'Could not start live tracking.',
      );
    },
  });
  const stopMut = useMutation({
    mutationFn: () => api.sessions.stop({ device_id: deviceId }),
    onSuccess: () => {
      setActionError(null);
      void qc.invalidateQueries({ queryKey: ['locations', 'live'] });
    },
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
          {consentDenied ? (
            <div
              role="alert"
              aria-live="assertive"
              className="rounded-geo border border-warning/40 bg-warning/10 p-4 text-sm"
            >
              <p className="font-semibold text-warning">Live tracking consent required</p>
              <p className="mt-1 text-text">
                Enable <span className="font-mono">live_tracking</span> in Privacy settings before
                starting a live session for this device.
              </p>
              <div className="mt-3 flex flex-wrap gap-2">
                <Button asChild size="sm" variant="secondary" className="min-h-11">
                  <Link to={APP_ROUTES.privacy}>Open Privacy settings</Link>
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  className="min-h-11"
                  onClick={() => setConsentDenied(false)}
                >
                  Dismiss
                </Button>
              </div>
            </div>
          ) : actionError ? (
            <div
              role="alert"
              aria-live="assertive"
              className="rounded-geo border border-critical/40 bg-critical/10 p-3 text-sm text-critical"
            >
              {actionError}
            </div>
          ) : null}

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

          <label className="flex min-h-11 items-center justify-between rounded-geo border border-border bg-surface px-4 py-3">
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
            <Button asChild variant="secondary" className="min-h-11">
              <Link to={APP_ROUTES.devices}>Back to devices</Link>
            </Button>
            <Button
              variant="danger"
              className="min-h-11"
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
