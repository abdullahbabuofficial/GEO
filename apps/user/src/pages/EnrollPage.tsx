import { useEffect, useRef, useState } from 'react';
import { useMutation } from '@tanstack/react-query';
import QRCode from 'qrcode';
import {
  api,
  enrollmentConfirmBody,
  isApiClientError,
  mapEnrollmentStart,
  type EnrollmentView,
  type Platform,
} from '@geo/api-client';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

function formatExpiry(iso: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return date.toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
}

function EnrollmentQr({ payload }: { payload: string }) {
  const [src, setSrc] = useState<string | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let cancelled = false;
    setSrc(null);
    setFailed(false);
    QRCode.toDataURL(payload, {
      margin: 2,
      width: 220,
      errorCorrectionLevel: 'M',
      color: { dark: '#0f172a', light: '#ffffff' },
    })
      .then((url) => {
        if (!cancelled) setSrc(url);
      })
      .catch(() => {
        if (!cancelled) setFailed(true);
      });
    return () => {
      cancelled = true;
    };
  }, [payload]);

  if (failed) {
    return <p className="text-sm text-critical">Could not draw the QR code. Copy the token instead.</p>;
  }
  if (!src) {
    return <p className="text-sm text-text-muted">Drawing QR code…</p>;
  }
  return (
    <img
      src={src}
      width={220}
      height={220}
      alt="Enrollment QR code"
      className="h-auto w-[220px] max-w-full"
    />
  );
}

export function EnrollPage() {
  const [label, setLabel] = useState('This device');
  const [platform, setPlatform] = useState<Platform>('web');
  const [enrollment, setEnrollment] = useState<EnrollmentView | null>(null);
  const [startedPlatform, setStartedPlatform] = useState<Platform | null>(null);
  const [status, setStatus] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [confirmedToken, setConfirmedToken] = useState<string | null>(null);
  const shownToken = useRef<string | null>(null);
  shownToken.current = enrollment?.enrollmentToken ?? null;

  const startMut = useMutation({
    mutationFn: async () => {
      const data = await api.devices.enrollStart({
        label: label.trim() || 'Device',
        platform,
      });
      return { view: mapEnrollmentStart(data), platform };
    },
    onSuccess: ({ view, platform: started }) => {
      setEnrollment(view);
      setStartedPlatform(started);
      setStatus(null);
      setError(null);
    },
    onError: (err) => {
      setStatus(null);
      setError(isApiClientError(err) ? err.message : err instanceof Error ? err.message : 'Enrollment start failed');
    },
  });

  const confirmMut = useMutation({
    mutationFn: (token: string) => {
      // Simulator only. The phone posts its own key; this browser does not mint one.
      return api.devices
        .enrollConfirm(
          enrollmentConfirmBody({ enrollment_token: token }, '', {
            device_label: label.trim() || 'Simulator',
            platform: 'simulator',
          }),
        )
        .then((device) => ({ device, token }));
    },
    onSuccess: ({ device, token }) => {
      if (shownToken.current !== token) return;
      setConfirmedToken(token);
      setStatus(`Simulator ${device.label || 'device'} is now ${device.status || 'active'}.`);
      setError(null);
    },
    onError: (err, token) => {
      if (shownToken.current !== token) return;
      setStatus(null);
      setError(isApiClientError(err) ? err.message : err instanceof Error ? err.message : 'Enrollment confirm failed');
    },
  });

  async function copyToken() {
    if (!enrollment) return;
    try {
      await navigator.clipboard.writeText(enrollment.enrollmentToken);
      setStatus('Enrollment token copied');
      setError(null);
    } catch {
      setStatus(null);
      setError('Could not copy the enrollment token');
    }
  }

  return (
    <DemoPage
      title="Enroll device"
      description="Create an expiring enrollment code. Scan the QR with the phone, or copy the token. The phone confirms enrollment."
      emptyTitle="Enrollment disabled"
      emptyDescription="Owner setup is incomplete or enrollment is locked."
      derivedState="active"
      hideSwitcher
    >
      <div className="space-y-4 rounded-geo border border-border bg-surface p-4 sm:p-6">
        <div className="grid gap-3 sm:grid-cols-2">
          <label className="block text-sm" htmlFor="enroll-label">
            <span className="text-text-muted">Label</span>
            <input
              id="enroll-label"
              className="mt-1 w-full rounded-geo border border-border bg-bg px-3 py-2 text-text"
              value={label}
              onChange={(e) => setLabel(e.target.value)}
            />
          </label>
          <label className="block text-sm" htmlFor="enroll-platform">
            <span className="text-text-muted">Platform</span>
            <select
              id="enroll-platform"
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

        <div className="mx-auto flex w-full max-w-sm flex-col items-stretch gap-4 rounded-geo border border-dashed border-accent/40 bg-bg p-4">
          {enrollment ? (
            <>
              <div className="mx-auto rounded-geo bg-white p-3">
                <EnrollmentQr payload={enrollment.qrPayload} />
              </div>
              <div>
                <p id="enrollment-token-label" className="text-sm text-text-muted">
                  Enrollment token
                </p>
                <p
                  aria-labelledby="enrollment-token-label"
                  className="mt-1 break-all font-mono text-sm text-text"
                >
                  {enrollment.enrollmentToken}
                </p>
              </div>
              <time dateTime={enrollment.expiresAt} className="text-sm text-text">
                Expires {formatExpiry(enrollment.expiresAt)}
              </time>
            </>
          ) : (
            <p className="py-10 text-center text-sm text-text-muted">
              Start enrollment to show the token and QR code
            </p>
          )}
        </div>

        <p className="text-sm text-text-muted">
          Scan with the GEO Sentinel agent on the target phone. Tracking never starts silently.
        </p>

        <div role="status" aria-live="polite">
          {error ? <p className="text-sm text-critical">{error}</p> : null}
          {status ? <p className="text-sm text-success">{status}</p> : null}
        </div>

        <div className="flex flex-wrap gap-2">
          <Button
            disabled={startMut.isPending || confirmMut.isPending}
            onClick={() => startMut.mutate()}
          >
            {enrollment ? 'Refresh code' : 'Start enrollment'}
          </Button>
          <Button
            variant="secondary"
            disabled={!enrollment || startMut.isPending || confirmMut.isPending}
            onClick={() => void copyToken()}
          >
            Copy token
          </Button>
          {startedPlatform === 'simulator' &&
          enrollment &&
          confirmedToken !== enrollment.enrollmentToken ? (
            <Button
              variant="secondary"
              disabled={confirmMut.isPending || startMut.isPending}
              onClick={() => confirmMut.mutate(enrollment.enrollmentToken)}
            >
              Confirm simulator
            </Button>
          ) : null}
        </div>
        {startedPlatform === 'simulator' && enrollment ? (
          <p className="text-sm text-text-muted">
            Simulator only. This does not pair a phone.
          </p>
        ) : null}
      </div>
    </DemoPage>
  );
}
