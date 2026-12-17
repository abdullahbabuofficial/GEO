import { useRef, useState } from 'react';
import { useParams, Link } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isApiClientError,
  isConsentDenied,
  isServiceUnavailable,
  type DeviceStatus,
} from '@geo/api-client';
import { APP_ROUTES } from '@geo/config';
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  Switch,
} from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

function deviceStatusBadgeClass(status: DeviceStatus | string): string {
  if (status === 'active') return 'bg-success/15 text-success';
  if (status === 'revoked') return 'bg-critical/15 text-critical';
  return 'bg-surface-elevated text-text-muted';
}

function shortId(id: string): string {
  return id.length > 8 ? `${id.slice(0, 8)}…` : id;
}

export function DeviceDetailPage() {
  const { id: deviceId = '' } = useParams();
  const qc = useQueryClient();
  const [consentDenied, setConsentDenied] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);
  const [confirmRevokeOpen, setConfirmRevokeOpen] = useState(false);
  const revokeTriggerRef = useRef<HTMLButtonElement>(null);
  const [revokeError, setRevokeError] = useState<string | null>(null);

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
    onError: (err) => {
      setActionError(
        isServiceUnavailable(err)
          ? 'Service unavailable. Try again shortly.'
          : isApiClientError(err)
            ? err.message
            : 'Could not stop live tracking.',
      );
    },
  });
  const revokeMut = useMutation({
    mutationFn: () => api.devices.revoke(deviceId),
    onSuccess: () => {
      setRevokeError(null);
      setConfirmRevokeOpen(false);
      void qc.invalidateQueries({ queryKey: ['devices'] });
    },
    onError: (err) => {
      setRevokeError(
        isServiceUnavailable(err)
          ? 'Service unavailable. Try again shortly.'
          : isApiClientError(err)
            ? err.message
            : 'Could not revoke device.',
      );
    },
  });

  const device = deviceQ.data;
  const live = liveQ.data?.points.find((p) => p.device_id === deviceId);
  const derivedState = deriveViewState([deviceQ], deviceQ.isSuccess && !device);

  const trackingOn = Boolean(live && !live.stale);

  return (
    <DemoPage
      title={device?.label ?? 'Device'}
      description={
        device
          ? `Device ${shortId(device.id)}. Live coordinates are never persisted beyond Redis TTL.`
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
                <Button asChild size="md" variant="secondary" className="min-h-11">
                  <Link to={APP_ROUTES.privacy}>Open Privacy settings</Link>
                </Button>
                <Button
                  size="md"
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
              <dd className="mt-1">
                <span
                  className={`geo-mono inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium capitalize ${deviceStatusBadgeClass(device.status)}`}
                >
                  {device.status}
                </span>
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Platform</dt>
              <dd className="mt-1 font-medium text-text">{device.platform}</dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Last seen</dt>
              <dd className="mt-1 font-medium tabular-nums text-text">
                {device.last_seen_at
                  ? new Date(device.last_seen_at).toLocaleString()
                  : 'never'}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Live accuracy</dt>
              <dd className="geo-mono mt-1 tabular-nums text-text">
                {live?.accuracy_m != null ? `±${Math.round(live.accuracy_m)} m` : 'n/a'}
              </dd>
            </div>
            <div className="sm:col-span-2">
              <dt className="text-xs text-text-muted">Device ID</dt>
              <dd className="geo-mono mt-1 break-all text-xs text-text">{device.id}</dd>
            </div>
          </dl>

          <label className="flex min-h-11 items-center justify-between gap-3 rounded-geo border border-border bg-surface px-4 py-3">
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
            <Button asChild variant="secondary" size="md" className="min-h-11">
              <Link to={APP_ROUTES.devices}>Back to devices</Link>
            </Button>
            <Button
              ref={revokeTriggerRef}
              variant="danger"
              size="md"
              className="min-h-11"
              disabled={revokeMut.isPending || device.status === 'revoked'}
              onClick={() => {
                setRevokeError(null);
                setConfirmRevokeOpen(true);
              }}
            >
              Revoke device
            </Button>
          </div>
        </div>
      ) : null}

      <Dialog
        open={confirmRevokeOpen}
        onOpenChange={(open) => {
          if (!open && !revokeMut.isPending) {
            setConfirmRevokeOpen(false);
            setRevokeError(null);
          }
        }}
      >
        <DialogContent
          onCloseAutoFocus={(event) => {
            const trigger = revokeTriggerRef.current;
            if (trigger && trigger.isConnected && !trigger.disabled) {
              event.preventDefault();
              trigger.focus();
            }
          }}
        >
          <DialogHeader>
            <DialogTitle>Revoke device?</DialogTitle>
            <DialogDescription>
              Live tracking for{' '}
              <span className="font-medium text-text">{device?.label ?? 'this device'}</span> stops
              immediately. The device must be re-enrolled before tracking can resume.
            </DialogDescription>
          </DialogHeader>

          {revokeError ? (
            <div
              role="alert"
              aria-live="assertive"
              className="mb-4 rounded-geo border border-critical/40 bg-critical/10 px-3 py-2 text-xs text-critical"
            >
              {revokeError}
            </div>
          ) : null}

          <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
            <Button
              variant="secondary"
              size="md"
              className="min-h-11"
              disabled={revokeMut.isPending}
              onClick={() => {
                setConfirmRevokeOpen(false);
                setRevokeError(null);
              }}
            >
              Cancel
            </Button>
            <Button
              variant="danger"
              size="md"
              className="min-h-11"
              disabled={revokeMut.isPending}
              onClick={() => {
                setRevokeError(null);
                revokeMut.mutate();
              }}
            >
              {revokeMut.isPending ? 'Revoking…' : 'Confirm revoke'}
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </DemoPage>
  );
}
