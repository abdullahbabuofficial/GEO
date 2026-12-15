import { useMemo, useState } from 'react';
import { useMutation } from '@tanstack/react-query';
import { api, isApiClientError, type DeviceEnrollStartResponse, type Platform } from '@geo/api-client';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

function randomPublicKeyPlaceholder() {
  const bytes = new Uint8Array(32);
  crypto.getRandomValues(bytes);
  return btoa(String.fromCharCode(...bytes));
}

export function EnrollPage() {
  const [label, setLabel] = useState('This device');
  const [platform, setPlatform] = useState<Platform>('web');
  const [enrollment, setEnrollment] = useState<DeviceEnrollStartResponse | null>(null);
  const [confirmMsg, setConfirmMsg] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const qrPayload = useMemo(() => {
    if (!enrollment) return '';
    return JSON.stringify({
      enrollment_id: enrollment.enrollment_id,
      enrollment_code: enrollment.enrollment_code,
      expires_at: enrollment.expires_at,
    });
  }, [enrollment]);

  const startMut = useMutation({
    mutationFn: () => api.devices.enrollStart({ label: label.trim() || 'Device', platform }),
    onSuccess: (data) => {
      setEnrollment(data);
      setConfirmMsg(null);
      setError(null);
    },
    onError: (err) => {
      setError(isApiClientError(err) ? err.message : 'Enrollment start failed');
    },
  });

  const confirmMut = useMutation({
    mutationFn: () => {
      if (!enrollment) throw new Error('Start enrollment first');
      return api.devices.enrollConfirm({
        enrollment_id: enrollment.enrollment_id,
        enrollment_code: enrollment.enrollment_code,
        device_public_key: randomPublicKeyPlaceholder(),
      });
    },
    onSuccess: (device) => {
      setConfirmMsg(`Device ${device.label} is now ${device.status}.`);
      setError(null);
    },
    onError: (err) => {
      setError(isApiClientError(err) ? err.message : 'Enrollment confirm failed');
    },
  });

  return (
    <DemoPage
      title="Enroll device"
      description="Generate an expiring QR enrollment. Confirmation must happen on the device being enrolled."
      emptyTitle="Enrollment disabled"
      emptyDescription="Owner setup is incomplete or enrollment is locked."
      derivedState="active"
      hideSwitcher
    >
      <div className="space-y-4 rounded-geo border border-border bg-surface p-6">
        <div className="grid gap-3 sm:grid-cols-2">
          <label className="block text-sm">
            <span className="text-text-muted">Label</span>
            <input
              className="mt-1 w-full rounded-geo border border-border bg-bg px-3 py-2 text-text"
              value={label}
              onChange={(e) => setLabel(e.target.value)}
            />
          </label>
          <label className="block text-sm">
            <span className="text-text-muted">Platform</span>
            <select
              className="mt-1 w-full rounded-geo border border-border bg-bg px-3 py-2 text-text"
              value={platform}
              onChange={(e) => setPlatform(e.target.value as Platform)}
            >
              <option value="web">web (PWA)</option>
              <option value="android">android</option>
              <option value="ios">ios</option>
              <option value="simulator">simulator</option>
            </select>
          </label>
        </div>

        <div className="mx-auto flex min-h-48 w-full max-w-sm flex-col items-center justify-center rounded-geo border border-dashed border-accent/40 bg-bg p-4 font-mono text-xs text-text-muted">
          {enrollment ? (
            <>
              <p className="text-accent">QR payload (text)</p>
              <pre className="mt-2 w-full overflow-x-auto whitespace-pre-wrap break-all text-left text-[10px] text-text">
                {qrPayload}
              </pre>
              <p className="mt-3 text-warning">
                Expires {new Date(enrollment.expires_at).toLocaleString()}
              </p>
            </>
          ) : (
            <p>Start enrollment to show token / QR payload</p>
          )}
        </div>

        <p className="text-sm text-text-muted">
          Scan with the GEO Sentinel agent on the target phone. Tracking never starts silently.
        </p>

        {error ? <p className="text-sm text-critical">{error}</p> : null}
        {confirmMsg ? <p className="text-sm text-success">{confirmMsg}</p> : null}

        <div className="flex flex-wrap gap-2">
          <Button disabled={startMut.isPending} onClick={() => startMut.mutate()}>
            {enrollment ? 'Refresh code' : 'Start enrollment'}
          </Button>
          <Button
            variant="secondary"
            disabled={!enrollment}
            onClick={() => {
              if (qrPayload) void navigator.clipboard?.writeText(qrPayload);
            }}
          >
            Copy token
          </Button>
          <Button
            variant="secondary"
            disabled={!enrollment || confirmMut.isPending}
            onClick={() => confirmMut.mutate()}
          >
            Confirm on this PWA
          </Button>
        </div>
      </div>
    </DemoPage>
  );
}
