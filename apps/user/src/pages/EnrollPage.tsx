import { useEffect, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import {
  api,
  enrollmentConfirmBody,
  isApiClientError,
  isServiceUnavailable,
  mapEnrollmentStart,
  type DeviceEnrollStartResponse,
  type EnrollmentView,
  type Platform,
} from '@geo/api-client';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';
import { QrCodeSvg } from '../components/QrCodeSvg';

interface StartedEnrollment {
  raw: DeviceEnrollStartResponse;
  view: EnrollmentView;
  platform: Platform;
}

export function EnrollPage() {
  const qc = useQueryClient();
  const [label, setLabel] = useState('This device');
  const [platform, setPlatform] = useState<Platform>('web');
  const [enrollment, setEnrollment] = useState<StartedEnrollment | null>(null);
  const [copied, setCopied] = useState(false);
  const [copyStatus, setCopyStatus] = useState<string | null>(null);
  const [confirmMsg, setConfirmMsg] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [isOnline, setIsOnline] = useState(
    typeof navigator === 'undefined' ? true : navigator.onLine,
  );

  useEffect(() => {
    const onOnline = () => setIsOnline(true);
    const onOffline = () => setIsOnline(false);
    window.addEventListener('online', onOnline);
    window.addEventListener('offline', onOffline);
    return () => {
      window.removeEventListener('online', onOnline);
      window.removeEventListener('offline', onOffline);
    };
  }, []);

  const startMut = useMutation({
    mutationFn: async () => {
      const requestedPlatform = platform;
      const raw = await api.devices.enrollStart({
        label: label.trim() || 'Device',
        platform: requestedPlatform,
      });
      const view = mapEnrollmentStart(raw);
      return { raw, view, platform: requestedPlatform } satisfies StartedEnrollment;
    },
    onSuccess: (started) => {
      setEnrollment(started);
      setCopied(false);
      setCopyStatus(null);
      setConfirmMsg(null);
      setError(null);
    },
    onError: (err) => {
      if (isServiceUnavailable(err)) {
        setError('Service unavailable. Try again shortly.');
      } else if (isApiClientError(err)) {
        setError(err.message);
      } else if (err instanceof Error) {
        setError(err.message);
      } else {
        setError('Enrollment start failed.');
      }
    },
  });

  const confirmMut = useMutation({
    mutationFn: () => {
      if (!enrollment) throw new Error('Start enrollment first.');
      if (enrollment.platform !== 'simulator') {
        throw new Error('Quick-confirm is only available for simulator devices.');
      }
      return api.devices.enrollConfirm(
        enrollmentConfirmBody(enrollment.raw, undefined, { platform: 'simulator' }),
      );
    },
    onSuccess: (device) => {
      const deviceName =
        device && typeof device === 'object' && 'label' in device && device.label
          ? device.label
          : label.trim() || 'Simulator device';
      const status =
        device && typeof device === 'object' && 'status' in device && device.status
          ? device.status
          : 'active';
      setConfirmMsg(`Device ${deviceName} is now ${status}.`);
      setError(null);
      void qc.invalidateQueries({ queryKey: ['devices'] });
    },
    onError: (err) => {
      if (isServiceUnavailable(err)) {
        setError('Service unavailable. Try again shortly.');
      } else {
        setError(isApiClientError(err) ? err.message : 'Enrollment confirmation failed.');
      }
    },
  });

  const handleCopyToken = async () => {
    if (!enrollment) return;
    try {
      await navigator.clipboard?.writeText(enrollment.view.enrollmentToken);
      setCopied(true);
      setCopyStatus('Enrollment token copied to clipboard.');
    } catch {
      setCopied(false);
      setCopyStatus('Could not copy automatically. Select and copy the token above.');
    }
  };

  const formattedExpiry = enrollment
    ? new Date(enrollment.view.expiresAt).toLocaleString()
    : null;
  const showSimulatorConfirm =
    platform === 'simulator' && enrollment?.platform === 'simulator';

  return (
    <DemoPage
      title="Enroll device"
      description="Generate an expiring QR enrollment token. Confirmation must happen on the device being enrolled."
      emptyTitle="Enrollment disabled"
      emptyDescription="Owner setup is incomplete or enrollment is locked."
      derivedState="active"
      hideSwitcher
    >
      <div className="space-y-4 rounded-geo border border-border bg-surface p-6">
        {!isOnline ? (
          <div
            role="status"
            aria-live="polite"
            className="rounded-geo border border-warning/40 bg-warning/10 px-3 py-2 text-sm text-warning"
          >
            You are offline. Reconnect to start device enrollment.
          </div>
        ) : null}

        <div className="grid gap-3 sm:grid-cols-2">
          <label className="block text-sm">
            <span className="text-text-muted">Label</span>
            <input
              className="mt-1 min-h-11 w-full rounded-geo border border-border bg-bg px-3 py-2 text-text"
              value={label}
              onChange={(e) => setLabel(e.target.value)}
            />
          </label>
          <label className="block text-sm">
            <span className="text-text-muted">Platform</span>
            <select
              className="mt-1 min-h-11 w-full rounded-geo border border-border bg-bg px-3 py-2 text-text"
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

        <div className="mx-auto flex min-h-56 w-full max-w-md flex-col items-center justify-center gap-3 rounded-geo border border-dashed border-accent/40 bg-bg p-5 text-center">
          {enrollment ? (
            <>
              <div className="rounded-geo bg-white p-2 shadow-float">
                <QrCodeSvg
                  value={enrollment.view.qrPayload}
                  size={192}
                  label="Device enrollment QR code"
                  className="block h-48 w-48"
                />
              </div>
              <div className="w-full space-y-1 text-left">
                <p className="text-xs font-medium uppercase tracking-wide text-text-muted">
                  Enrollment token
                </p>
                <code
                  data-testid="enrollment-token"
                  className="geo-mono block w-full select-all break-all rounded-geo border border-border bg-surface px-3 py-2 text-xs text-text"
                >
                  {enrollment.view.enrollmentToken}
                </code>
              </div>
              <time
                dateTime={enrollment.view.expiresAt}
                className="text-xs font-medium text-warning"
              >
                Expires {formattedExpiry}
              </time>
            </>
          ) : (
            <p className="geo-mono text-xs text-text-muted">
              Start enrollment to generate an expiring QR code and token.
            </p>
          )}
        </div>

        <p className="text-sm text-text-muted">
          Scan with the GEO Sentinel agent on the target device or enter the enrollment token
          there. Tracking never starts silently.
        </p>

        {copyStatus ? (
          <p role="status" aria-live="polite" className="text-sm text-success">
            {copyStatus}
          </p>
        ) : null}
        {error ? (
          <p role="alert" aria-live="assertive" className="text-sm text-critical">
            {error}
          </p>
        ) : null}
        {confirmMsg ? (
          <p role="status" aria-live="polite" className="text-sm text-success">
            {confirmMsg}
          </p>
        ) : null}

        <div className="flex flex-wrap gap-2">
          <Button
            className="min-h-11"
            disabled={startMut.isPending || !isOnline}
            onClick={() => startMut.mutate()}
          >
            {startMut.isPending
              ? 'Starting…'
              : enrollment
                ? 'Refresh code'
                : 'Start enrollment'}
          </Button>
          <Button
            variant="secondary"
            className="min-h-11"
            disabled={!enrollment}
            onClick={() => void handleCopyToken()}
          >
            {copied ? 'Copied token' : 'Copy token'}
          </Button>
          {showSimulatorConfirm ? (
            <Button
              variant="secondary"
              className="min-h-11"
              disabled={confirmMut.isPending || !isOnline}
              onClick={() => confirmMut.mutate()}
            >
              {confirmMut.isPending ? 'Confirming…' : 'Confirm simulator device'}
            </Button>
          ) : null}
        </div>
      </div>
    </DemoPage>
  );
}
