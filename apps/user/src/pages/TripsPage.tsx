import { useState } from 'react';
import { Link } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  extractConsentPurpose,
  isApiClientError,
  isConsentDenied,
  isServiceUnavailable,
} from '@geo/api-client';
import { APP_ROUTES, tripDetailPath } from '@geo/config';
import { Button } from '@geo/ui';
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

function tripStatusBadgeClass(status: string): string {
  if (status === 'recording') return 'bg-critical/15 text-critical';
  if (status === 'paused') return 'bg-warning/15 text-warning';
  return 'bg-accent-2/10 text-accent-2';
}

type RecordingFeedback =
  | { kind: 'consent_denied'; purpose: string }
  | { kind: 'service_unavailable'; message: string }
  | { kind: 'error'; message: string };

export function TripsPage() {
  const qc = useQueryClient();
  const [feedback, setFeedback] = useState<RecordingFeedback | null>(null);

  const tripsQ = useQuery({
    queryKey: ['trips'],
    queryFn: () => api.trips.list(),
  });
  const devicesQ = useQuery({
    queryKey: ['devices'],
    queryFn: () => api.devices.list(),
  });

  const trips = tripsQ.data?.trips ?? [];
  const devices = devicesQ.data?.devices ?? [];
  const activeDevice = devices.find((d) => d.status === 'active') ?? devices[0];
  const recordingTrip = trips.find((t) => t.status === 'recording');
  const deviceLabel = new Map(devices.map((d) => [d.id, d.label]));

  const startRecordingMut = useMutation({
    mutationFn: () => {
      if (!activeDevice) throw new Error('Enroll an active device before recording a trip.');
      return api.sessions.start({ device_id: activeDevice.id, record: true });
    },
    onSuccess: () => {
      setFeedback(null);
      void qc.invalidateQueries({ queryKey: ['trips'] });
      void qc.invalidateQueries({ queryKey: ['locations', 'live'] });
    },
    onError: (err) => {
      if (isConsentDenied(err)) {
        setFeedback({
          kind: 'consent_denied',
          purpose: extractConsentPurpose(err) ?? 'trip_recording',
        });
        return;
      }
      if (isServiceUnavailable(err)) {
        setFeedback({
          kind: 'service_unavailable',
          message: 'Service unavailable. Try again shortly.',
        });
        return;
      }
      setFeedback({
        kind: 'error',
        message: isApiClientError(err) ? err.message : 'Could not start trip recording.',
      });
    },
  });

  const stopRecordingMut = useMutation({
    mutationFn: (deviceId: string) => api.sessions.stop({ device_id: deviceId }),
    onSuccess: () => {
      setFeedback(null);
      void qc.invalidateQueries({ queryKey: ['trips'] });
      void qc.invalidateQueries({ queryKey: ['locations', 'live'] });
    },
    onError: (err) => {
      setFeedback({
        kind: isServiceUnavailable(err) ? 'service_unavailable' : 'error',
        message: isServiceUnavailable(err)
          ? 'Service unavailable. Try again shortly.'
          : isApiClientError(err)
            ? err.message
            : 'Could not stop trip recording.',
      });
    },
  });

  const tripsQueryConsentDenied = tripsQ.isError && isConsentDenied(tripsQ.error);
  const tripsQueryForState = tripsQueryConsentDenied
    ? { ...tripsQ, isError: false, isSuccess: true }
    : tripsQ;

  const consentPurpose =
    feedback?.kind === 'consent_denied'
      ? feedback.purpose
      : tripsQueryConsentDenied
        ? (extractConsentPurpose(tripsQ.error) ?? 'trip_recording')
        : null;

  const derivedState = deriveViewState(
    [tripsQueryForState, devicesQ],
    !tripsQ.isPending &&
      trips.length === 0 &&
      !feedback &&
      !consentPurpose &&
      !activeDevice,
  );

  return (
    <DemoPage
      title="Trips"
      description="Durable route history only exists after explicit recording."
      emptyTitle="No recorded trips"
      emptyDescription="Enroll a device and explicitly start recording to save route history."
      derivedState={derivedState}
      onRetry={() => {
        void tripsQ.refetch();
        void devicesQ.refetch();
      }}
      partialDescription="Trip list loaded; device labels may be incomplete."
    >
      {consentPurpose ? (
        <div
          role="alert"
          aria-live="assertive"
          className="mb-4 rounded-geo border border-warning/40 bg-warning/10 p-4 text-sm"
        >
          <p className="font-semibold text-warning">
            Consent required ({consentPurpose})
          </p>
          <p className="mt-1 text-text">
            Recording is blocked because{' '}
            <span className="font-mono">{consentPurpose}</span> consent is turned off. Enable it in
            Privacy settings, then start recording again.
          </p>
          <div className="mt-3 flex flex-wrap gap-2">
            <Button asChild size="md" variant="secondary" className="min-h-11">
              <Link to={APP_ROUTES.privacy}>Enable in Privacy settings</Link>
            </Button>
            {feedback?.kind === 'consent_denied' ? (
              <Button
                size="md"
                variant="ghost"
                className="min-h-11"
                onClick={() => setFeedback(null)}
              >
                Dismiss
              </Button>
            ) : null}
          </div>
        </div>
      ) : feedback && feedback.kind !== 'consent_denied' ? (
        <div
          role="alert"
          aria-live="assertive"
          className="mb-4 rounded-geo border border-critical/40 bg-critical/10 p-3 text-sm text-critical"
        >
          {feedback.message}
        </div>
      ) : null}

      {activeDevice ? (
        <section className="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-geo border border-border bg-surface px-4 py-3">
          <div>
            <p className="text-sm font-medium text-text">
              {recordingTrip ? 'Recording in progress' : `Ready to record · ${activeDevice.label}`}
            </p>
            <p className="text-xs text-text-muted">
              Trip points are only stored while recording is active.
            </p>
          </div>
          {recordingTrip ? (
            <Button
              variant="danger"
              size="md"
              className="min-h-11"
              disabled={stopRecordingMut.isPending}
              onClick={() => stopRecordingMut.mutate(recordingTrip.device_id)}
            >
              {stopRecordingMut.isPending ? 'Stopping…' : 'Stop recording'}
            </Button>
          ) : (
            <Button
              size="md"
              className="min-h-11"
              disabled={startRecordingMut.isPending}
              onClick={() => {
                setFeedback(null);
                startRecordingMut.mutate();
              }}
            >
              {startRecordingMut.isPending ? 'Starting…' : 'Start trip recording'}
            </Button>
          )}
        </section>
      ) : null}

      {trips.length === 0 ? (
        <div className="rounded-geo border border-border bg-surface p-6 text-center">
          <p className="text-sm font-medium text-text">No recorded trips yet</p>
          <p className="mt-1 text-xs text-text-muted">
            Live tracking stays volatile in Redis. Start a recording session above or from the Map
            to keep durable route history.
          </p>
        </div>
      ) : (
        <ul className="space-y-2">
          {trips.map((t) => (
            <li key={t.id}>
              <Link
                to={tripDetailPath(t.id)}
                className="group flex min-h-11 items-center justify-between gap-3 rounded-geo border border-border bg-surface px-4 py-3 transition hover:border-accent/40"
              >
                <div className="min-w-0">
                  <p className="truncate font-medium text-text">
                    {deviceLabel.get(t.device_id) ?? t.device_id.slice(0, 8)}
                  </p>
                  <p className="mt-0.5 text-xs tabular-nums text-text-muted">
                    {formatDistance(t.distance_m)} · {formatDuration(t.started_at, t.ended_at)} ·{' '}
                    {t.point_count} pts
                  </p>
                </div>
                <div className="flex shrink-0 items-center gap-2.5">
                  <span
                    className={`geo-mono inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium capitalize ${tripStatusBadgeClass(t.status)}`}
                  >
                    {t.status}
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
      )}
    </DemoPage>
  );
}
