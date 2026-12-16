import { Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isAuthBarrierError,
  isOfflineError,
  isServiceUnavailable,
  isStepUpRequired,
  isUnauthorizedError,
} from '@geo/api-client';
import { ADMIN_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { EvidenceModeBadge } from '../components/EvidenceModeBadge';
import { formatRelativeMinutes, formatTimestamp } from '../lib/adminFormat';
import { summarizeServiceHealth } from '../lib/healthSummary';
import { AdminDemoPage } from './AdminDemoPage';

function statusTextClass(status?: string): string {
  if (status === 'ok' || status === 'verified') return 'text-success';
  if (status === 'degraded' || status === 'unverified') return 'text-warning';
  if (status === 'down' || status === 'integrity_failed' || status === 'broken') {
    return 'text-critical';
  }
  return 'text-text';
}

function statusBadgeClass(status?: string): string {
  if (status === 'ok' || status === 'verified') {
    return 'geo-mono inline-flex shrink-0 items-center whitespace-nowrap rounded-md bg-success/15 px-2 py-0.5 text-[11px] font-medium text-success';
  }
  if (status === 'degraded' || status === 'unverified') {
    return 'geo-mono inline-flex shrink-0 items-center whitespace-nowrap rounded-md bg-warning/15 px-2 py-0.5 text-[11px] font-medium text-warning';
  }
  return 'geo-mono inline-flex shrink-0 items-center whitespace-nowrap rounded-md bg-critical/15 px-2 py-0.5 text-[11px] font-medium text-critical';
}

const OPERATIONAL_SECTIONS = [
  {
    label: 'Subscriptions',
    description: 'CAMARA webhooks & triggers',
    to: ADMIN_ROUTES.subscriptions,
  },
  {
    label: 'Events',
    description: 'Redacted CloudEvents stream',
    to: ADMIN_ROUTES.events,
  },
  {
    label: 'Backups',
    description: 'Encrypted archive inventory',
    to: ADMIN_ROUTES.backups,
  },
  {
    label: 'Config',
    description: 'Retention, TTL & secret flags',
    to: ADMIN_ROUTES.config,
  },
] as const;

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
  const stepUpRequired = errors.some((err) => isStepUpRequired(err));
  const unauthorized = !stepUpRequired && errors.some((err) => isUnauthorizedError(err));
  const authBarrier = errors.some((err) => isAuthBarrierError(err));
  const serviceUnavailable = errors.some((err) => isServiceUnavailable(err));
  const offline = errors.some((err) => isOfflineError(err));

  // Prefer a full auth/step-up error over "partial" when some feeds (e.g. devices)
  // succeed without step-up while admin routes return 403.
  const derivedState = authBarrier
    ? 'error'
    : deriveViewState([healthQ, carriersQ, devicesQ, auditQ], false);

  const isAnyFetching =
    healthQ.isFetching || carriersQ.isFetching || devicesQ.isFetching || auditQ.isFetching;

  const refreshAll = () => {
    void healthQ.refetch();
    void carriersQ.refetch();
    void devicesQ.refetch();
    void auditQ.refetch();
  };

  const components = healthQ.data?.components ?? [];
  const healthSummary = healthQ.data
    ? summarizeServiceHealth(healthQ.data.status, components)
    : null;
  const activeDevices = devicesQ.data?.devices.filter((d) => d.status === 'active').length ?? 0;
  const checkedRelative = formatRelativeMinutes(healthQ.data?.checked_at);

  const errorTitle = unauthorized
    ? 'Session expired'
    : authBarrier
      ? 'Verification required'
      : serviceUnavailable
        ? 'Service unavailable'
        : offline
          ? 'You are offline'
          : undefined;

  const errorDescription = unauthorized
    ? 'Your sign-in session expired or is missing. Sign in with your passkey to continue.'
    : authBarrier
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
      onRetry={refreshAll}
      partialDescription="Some live feeds failed — showing available status only."
      headerActions={
        <Button
          variant="secondary"
          size="md"
          className="min-h-11"
          disabled={isAnyFetching}
          onClick={refreshAll}
        >
          {isAnyFetching ? 'Refreshing…' : 'Refresh'}
        </Button>
      }
    >
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <Link
          to={ADMIN_ROUTES.health}
          className="group flex min-h-11 min-w-0 flex-col justify-between rounded-geo border border-border bg-surface p-4 transition hover:border-accent/40"
        >
          <div>
            <p className="text-xs font-medium text-text-muted">System health</p>
            <p
              className={`geo-mono mt-2 break-words text-2xl font-semibold tabular-nums ${statusTextClass(healthSummary?.status)}`}
            >
              {healthSummary?.status ?? '—'}
            </p>
          </div>
          <div className="mt-3 flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1 text-xs">
            <span className="tabular-nums text-text-muted">
              {healthSummary?.detail ?? 'No probes yet'}
            </span>
            <span className="shrink-0 font-medium text-accent">
              Inspect <span aria-hidden="true">→</span>
            </span>
          </div>
        </Link>

        <Link
          to={ADMIN_ROUTES.carriers}
          className="group flex min-h-11 min-w-0 flex-col justify-between rounded-geo border border-border bg-surface p-4 transition hover:border-accent/40"
        >
          <div>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="text-xs font-medium text-text-muted">Carrier mode</p>
              {carriersQ.data ? (
                <EvidenceModeBadge
                  simulated={carriersQ.data.simulated ?? carriersQ.data.mode === 'simulator'}
                  compact
                />
              ) : null}
            </div>
            <p className="geo-mono mt-2 break-words text-2xl font-semibold tabular-nums text-accent">
              {carriersQ.data?.mode ?? '—'}
            </p>
          </div>
          <div className="mt-3 flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1 text-xs">
            <span className="text-text-muted">
              Upstream:{' '}
              <span className="geo-mono">{carriersQ.data?.upstream_status ?? '—'}</span>
            </span>
            <span className="shrink-0 font-medium text-accent">
              Inspect <span aria-hidden="true">→</span>
            </span>
          </div>
        </Link>

        <Link
          to={ADMIN_ROUTES.metrics}
          className="group flex min-h-11 min-w-0 flex-col justify-between rounded-geo border border-border bg-surface p-4 transition hover:border-accent/40"
        >
          <div>
            <p className="text-xs font-medium text-text-muted">Devices enrolled</p>
            <p className="geo-mono mt-2 break-words text-2xl font-semibold tabular-nums text-text">
              {devicesQ.data ? String(devicesQ.data.devices.length) : '—'}
            </p>
          </div>
          <div className="mt-3 flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1 text-xs">
            <span className="tabular-nums text-text-muted">
              {devicesQ.data ? `${activeDevices} active` : 'Unavailable'}
            </span>
            <span className="shrink-0 font-medium text-accent">
              Inspect <span aria-hidden="true">→</span>
            </span>
          </div>
        </Link>

        <Link
          to={ADMIN_ROUTES.audit}
          className="group flex min-h-11 min-w-0 flex-col justify-between rounded-geo border border-border bg-surface p-4 transition hover:border-accent/40"
        >
          <div>
            <p className="text-xs font-medium text-text-muted">Audit chain</p>
            <p
              className={`geo-mono mt-2 break-words text-2xl font-semibold tabular-nums ${statusTextClass(auditQ.data?.chain_status)}`}
            >
              {auditQ.data?.chain_status ?? '—'}
            </p>
          </div>
          <div className="mt-3 flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1 text-xs">
            <span className="tabular-nums text-text-muted">
              {auditQ.data
                ? `${auditQ.data.events.length} recent event${auditQ.data.events.length === 1 ? '' : 's'}`
                : 'Unavailable'}
            </span>
            <span className="shrink-0 font-medium text-accent">
              Inspect <span aria-hidden="true">→</span>
            </span>
          </div>
        </Link>
      </div>

      {components.length > 0 ? (
        <section
          aria-label="Live service probes"
          className="mt-4 rounded-geo border border-border bg-surface p-4"
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-sm font-semibold text-text">Live service probes</h2>
              <span className="geo-mono text-xs tabular-nums text-text-muted">
                {healthSummary
                  ? `${healthSummary.okCount}/${healthSummary.total} ok`
                  : `${components.length} probes`}
              </span>
            </div>
            <Link
              to={ADMIN_ROUTES.health}
              className="inline-flex min-h-11 items-center text-xs font-medium text-accent underline-offset-2 hover:underline"
            >
              Inspect health probes
            </Link>
          </div>
          <ul className="mt-3 grid grid-cols-1 gap-2.5 sm:grid-cols-2 xl:grid-cols-3">
            {components.map((component) => (
              <li
                key={component.name}
                className="flex flex-wrap items-center justify-between gap-2 rounded-geo border border-border bg-bg/50 px-3 py-2.5 text-xs"
              >
                <div className="flex min-w-0 flex-wrap items-center gap-1.5">
                  <span className="geo-mono break-words font-medium text-text">
                    {component.name}
                  </span>
                  {component.simulated ? <EvidenceModeBadge simulated compact /> : null}
                </div>
                <div className="flex shrink-0 items-center gap-2">
                  <span className={statusBadgeClass(component.status)}>{component.status}</span>
                  {typeof component.latency_ms === 'number' &&
                  Number.isFinite(component.latency_ms) ? (
                    <span className="geo-mono tabular-nums text-text-muted">
                      {Math.round(component.latency_ms)} ms
                    </span>
                  ) : null}
                </div>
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
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-sm font-semibold text-text">Carrier integration</h2>
              <EvidenceModeBadge
                simulated={carriersQ.data.simulated ?? carriersQ.data.mode === 'simulator'}
                compact
              />
            </div>
            <Link
              to={ADMIN_ROUTES.carriers}
              className="inline-flex min-h-11 items-center text-xs font-medium text-accent underline-offset-2 hover:underline"
            >
              Carrier details
            </Link>
          </div>
          <p className="mt-1 break-words text-xs text-text-muted">{carriersQ.data.label_policy}</p>
        </section>
      ) : null}

      <section
        aria-labelledby="overview-sections-heading"
        className="mt-4 rounded-geo border border-border bg-surface p-4"
      >
        <h2 id="overview-sections-heading" className="text-sm font-semibold text-text">
          Operational sections
        </h2>
        <div className="mt-3 grid grid-cols-1 gap-2.5 sm:grid-cols-2 xl:grid-cols-4">
          {OPERATIONAL_SECTIONS.map((section) => (
            <Link
              key={section.to}
              to={section.to}
              className="group flex min-h-11 min-w-0 items-center justify-between gap-2 rounded-geo border border-border bg-bg/50 px-3.5 py-2.5 transition hover:border-accent/40"
            >
              <div className="min-w-0">
                <p className="text-xs font-semibold text-text">{section.label}</p>
                <p className="mt-0.5 break-words text-xs text-text-muted">{section.description}</p>
              </div>
              <span aria-hidden="true" className="shrink-0 text-xs font-medium text-accent">
                →
              </span>
            </Link>
          ))}
        </div>
      </section>

      {healthQ.data ? (
        <p className="mt-4 break-words text-xs tabular-nums text-text-muted">
          Checked {formatTimestamp(healthQ.data.checked_at)}
          {checkedRelative ? ` (${checkedRelative})` : ''}
          {healthQ.data.version ? ` · ${healthQ.data.version}` : ''}
        </p>
      ) : null}
    </AdminDemoPage>
  );
}
