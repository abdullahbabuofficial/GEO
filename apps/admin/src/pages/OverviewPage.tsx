import { Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isAuthBarrierError,
  isOfflineError,
  isServiceUnavailable,
} from '@geo/api-client';
import { ADMIN_ROUTES } from '@geo/config';
import { EvidenceModeBadge } from '../components/EvidenceModeBadge';
import { AdminDemoPage } from './AdminDemoPage';

function statusTextClass(status?: string): string {
  if (status === 'ok' || status === 'verified') return 'text-success';
  if (status === 'degraded' || status === 'unverified') return 'text-warning';
  if (status === 'down' || status === 'integrity_failed' || status === 'broken') {
    return 'text-critical';
  }
  return 'text-text';
}

function formatTimestamp(ts?: string): string {
  if (!ts) return '—';
  const parsed = new Date(ts);
  if (Number.isNaN(parsed.getTime())) return ts;
  return parsed.toLocaleString();
}

export function OverviewPage() {
  const healthQ = useQuery({
    queryKey: ['admin', 'health'],
    queryFn: () => api.admin.health(),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });
  const carriersQ = useQuery({
    queryKey: ['admin', 'carriers'],
    queryFn: () => api.admin.carriers(),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });
  const devicesQ = useQuery({
    queryKey: ['devices'],
    queryFn: () => api.devices.list(),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });
  const auditQ = useQuery({
    queryKey: ['admin', 'audit'],
    queryFn: () => api.admin.audit({ limit: 50 }),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });

  const errors = [healthQ.error, carriersQ.error, devicesQ.error, auditQ.error];
  const authBarrier = errors.some((err) => isAuthBarrierError(err));
  const serviceUnavailable = errors.some((err) => isServiceUnavailable(err));
  const offline = errors.some((err) => isOfflineError(err));

  // Prefer a full auth/step-up error over "partial" when some feeds (e.g. devices)
  // succeed without step-up while admin routes return 403.
  const derivedState = authBarrier
    ? 'error'
    : deriveViewState([healthQ, carriersQ, devicesQ, auditQ], false);

  const components = healthQ.data?.components ?? [];
  const okCount = components.filter((c) => c.status === 'ok').length;
  const activeDevices = devicesQ.data?.devices.filter((d) => d.status === 'active').length ?? 0;

  const errorTitle = authBarrier
    ? 'Verification required'
    : serviceUnavailable
      ? 'Service unavailable'
      : offline
        ? 'You are offline'
        : undefined;

  const errorDescription = authBarrier
    ? 'Admin views require an authenticated owner session with a fresh hardware passkey verification.'
    : serviceUnavailable
      ? 'Service unavailable. Try again shortly.'
      : offline
        ? 'You appear to be offline. Reconnect to the network and try again.'
        : 'Could not load control-plane status. Try again shortly.';

  return (
    <AdminDemoPage
      title="Overview"
      description="Live control-plane health, carrier mode, device count, and audit integrity."
      derivedState={derivedState}
      errorTitle={errorTitle}
      errorDescription={errorDescription}
      onRetry={() => {
        void healthQ.refetch();
        void carriersQ.refetch();
        void devicesQ.refetch();
        void auditQ.refetch();
      }}
      partialDescription="Some live feeds failed — showing available status only."
    >
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <div className="rounded-geo border border-border bg-surface p-4">
          <p className="text-xs text-text-muted">System health</p>
          <p className={`mt-2 font-mono text-2xl ${statusTextClass(healthQ.data?.status)}`}>
            {healthQ.data?.status ?? '—'}
          </p>
          <p className="mt-1 text-xs text-text-muted">
            {components.length > 0 ? `${okCount}/${components.length} probes ok` : 'No probes yet'}
          </p>
        </div>

        <div className="rounded-geo border border-border bg-surface p-4">
          <div className="flex items-center justify-between gap-2">
            <p className="text-xs text-text-muted">Carrier mode</p>
            {carriersQ.data ? (
              <EvidenceModeBadge
                simulated={carriersQ.data.simulated ?? carriersQ.data.mode === 'simulator'}
                compact
              />
            ) : null}
          </div>
          <p className="mt-2 font-mono text-2xl text-accent">
            {carriersQ.data?.mode ?? '—'}
          </p>
          <p className="mt-1 text-xs text-text-muted">
            Upstream: <span className="font-mono">{carriersQ.data?.upstream_status ?? '—'}</span>
          </p>
        </div>

        <div className="rounded-geo border border-border bg-surface p-4">
          <p className="text-xs text-text-muted">Devices enrolled</p>
          <p className="mt-2 font-mono text-2xl text-text">
            {devicesQ.data ? String(devicesQ.data.devices.length) : '—'}
          </p>
          <p className="mt-1 text-xs text-text-muted">
            {devicesQ.data ? `${activeDevices} active` : 'Unavailable'}
          </p>
        </div>

        <div className="rounded-geo border border-border bg-surface p-4">
          <p className="text-xs text-text-muted">Audit chain</p>
          <p className={`mt-2 font-mono text-2xl ${statusTextClass(auditQ.data?.chain_status)}`}>
            {auditQ.data?.chain_status ?? '—'}
          </p>
          <p className="mt-1 text-xs text-text-muted">
            {auditQ.data
              ? `${auditQ.data.events.length} recent event${auditQ.data.events.length === 1 ? '' : 's'}`
              : 'Unavailable'}
          </p>
        </div>
      </div>

      {components.length > 0 ? (
        <section
          aria-label="Live service probes"
          className="mt-4 rounded-geo border border-border bg-surface p-4"
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-sm font-semibold text-text">Live service probes</h2>
            <Link
              to={ADMIN_ROUTES.health}
              className="inline-flex min-h-11 items-center text-xs font-medium text-accent underline-offset-2 hover:underline"
            >
              Inspect health probes
            </Link>
          </div>
          <ul className="mt-3 grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
            {components.map((component) => (
              <li
                key={component.name}
                className="flex flex-wrap items-center justify-between gap-2 rounded-geo border border-border bg-bg/50 px-3 py-2 text-xs"
              >
                <div className="flex flex-wrap items-center gap-1.5">
                  <span className="geo-mono text-text">{component.name}</span>
                  {component.simulated ? (
                    <span className="geo-mono rounded-md border border-warning/40 bg-warning/15 px-1.5 py-0.5 text-[10px] font-medium text-warning">
                      Simulated
                    </span>
                  ) : null}
                </div>
                <span className={`geo-mono font-medium ${statusTextClass(component.status)}`}>
                  {component.status}
                  {typeof component.latency_ms === 'number'
                    ? ` · ${Math.round(component.latency_ms)} ms`
                    : ''}
                </span>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      {carriersQ.data ? (
        <section
          aria-label="Carrier status"
          className="mt-4 rounded-geo border border-border bg-surface p-4 text-sm"
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-sm font-semibold text-text">Carrier integration</h2>
            <Link
              to={ADMIN_ROUTES.carriers}
              className="inline-flex min-h-11 items-center text-xs font-medium text-accent underline-offset-2 hover:underline"
            >
              Carrier details
            </Link>
          </div>
          <p className="mt-1 text-xs text-text-muted">{carriersQ.data.label_policy}</p>
        </section>
      ) : null}

      {healthQ.data ? (
        <p className="mt-4 text-xs text-text-muted">
          Checked {formatTimestamp(healthQ.data.checked_at)}
          {healthQ.data.version ? ` · ${healthQ.data.version}` : ''}
        </p>
      ) : null}
    </AdminDemoPage>
  );
}
