import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState, isAuthBarrierError } from '@geo/api-client';
import { Button } from '@geo/ui';
import { EvidenceModeBadge } from '../components/EvidenceModeBadge';
import { classifyAdminError } from '../lib/adminFormat';
import { AdminDemoPage } from './AdminDemoPage';

export function ConfigPage() {
  const configQ = useQuery({
    queryKey: ['admin', 'config'],
    queryFn: () => api.admin.config(),
    retry: (count, err) => !isAuthBarrierError(err) && count < 2,
  });

  const data = configQ.data;
  const derivedState = deriveViewState([configQ], configQ.isSuccess && !data);

  const errorInfo = classifyAdminError(configQ.error, {
    authDescription:
      'Runtime configuration requires an authenticated owner session with a fresh hardware passkey verification.',
    fallbackDescription: 'Could not load runtime configuration. Try again shortly.',
  });

  const secretEntries = Object.entries(data?.secrets_configured ?? {}).sort(([a], [b]) =>
    a.localeCompare(b),
  );
  const encryptionActive = data?.field_encryption_active === true;
  const encryptionConfigured = data?.field_encryption_configured === true;

  return (
    <AdminDemoPage
      title="Config"
      description="Live read-only runtime retention policy, CAMARA mode, encryption status, and secret presence indicators."
      derivedState={derivedState}
      errorTitle={errorInfo.title}
      errorDescription={errorInfo.description}
      emptyTitle="No runtime configuration reported"
      emptyDescription="The control-plane configuration endpoint returned an empty response."
      onRetry={() => void configQ.refetch()}
      headerActions={
        <Button
          variant="secondary"
          size="md"
          className="min-h-11"
          disabled={configQ.isFetching}
          onClick={() => void configQ.refetch()}
        >
          {configQ.isFetching ? 'Refreshing…' : 'Refresh'}
        </Button>
      }
    >
      {data ? (
        <div className="space-y-4">
          <section
            aria-labelledby="config-policy-heading"
            className="rounded-geo border border-border bg-surface p-4"
          >
            <h2 id="config-policy-heading" className="text-sm font-semibold text-text">
              Retention &amp; telemetry policy
            </h2>
            <dl className="mt-3 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              <div className="rounded-geo border border-border bg-bg/50 p-3">
                <dt className="text-xs text-text-muted">Live location TTL</dt>
                <dd className="geo-mono mt-1 text-lg font-semibold text-accent-2">
                  {data.live_location_ttl_seconds}s
                </dd>
                <p className="mt-0.5 text-[11px] text-text-muted">
                  Redis-only volatile presence (max 90s; never persisted to Postgres)
                </p>
              </div>

              <div className="rounded-geo border border-border bg-bg/50 p-3">
                <dt className="text-xs text-text-muted">Trip retention</dt>
                <dd className="geo-mono mt-1 text-lg font-semibold text-text">
                  {data.trip_retention_days} day{data.trip_retention_days === 1 ? '' : 's'}
                </dd>
                <p className="mt-0.5 text-[11px] text-text-muted">
                  Opt-in recorded trips automatic purge window
                </p>
              </div>

              <div className="rounded-geo border border-border bg-bg/50 p-3">
                <dt className="text-xs text-text-muted">Audit log retention</dt>
                <dd className="geo-mono mt-1 text-lg font-semibold text-text">
                  {data.audit_retention_days} day{data.audit_retention_days === 1 ? '' : 's'}
                </dd>
                <p className="mt-0.5 text-[11px] text-text-muted">
                  Hash-chained security audit trail
                </p>
              </div>

              <div className="rounded-geo border border-border bg-bg/50 p-3">
                <dt className="text-xs text-text-muted">Backup retention</dt>
                <dd className="geo-mono mt-1 text-lg font-semibold text-text">
                  {data.backup_retention_days} day{data.backup_retention_days === 1 ? '' : 's'}
                </dd>
                <p className="mt-0.5 text-[11px] text-text-muted">
                  Encrypted archive retention window
                </p>
              </div>

              <div className="rounded-geo border border-border bg-bg/50 p-3 sm:col-span-2">
                <dt className="text-xs text-text-muted">CAMARA mode</dt>
                <dd className="mt-1 flex flex-wrap items-center gap-2">
                  <span className="geo-mono text-lg font-semibold text-accent">
                    {data.camara_mode}
                  </span>
                  <EvidenceModeBadge simulated={data.camara_mode !== 'provider'} />
                </dd>
                <p className="mt-0.5 text-[11px] text-text-muted">
                  Simulated carrier evidence is always visibly distinguished from live Provider
                  evidence.
                </p>
              </div>
            </dl>
          </section>

          <section
            aria-labelledby="config-encryption-heading"
            className="rounded-geo border border-border bg-surface p-4"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 id="config-encryption-heading" className="text-sm font-semibold text-text">
                Field-level encryption
              </h2>
              <span
                className={
                  encryptionActive
                    ? 'geo-mono inline-flex items-center rounded-md bg-success/15 px-2 py-0.5 text-xs font-medium text-success'
                    : 'geo-mono inline-flex items-center rounded-md bg-warning/15 px-2 py-0.5 text-xs font-medium text-warning'
                }
              >
                {encryptionActive
                  ? 'Active'
                  : encryptionConfigured
                    ? 'Configured (inactive)'
                    : 'Not active'}
              </span>
            </div>
            <p className="mt-2 text-xs text-text-muted">
              {encryptionActive
                ? 'Application-level field encryption is configured and actively encrypting protected columns.'
                : encryptionConfigured
                  ? 'Field encryption configuration is present, but active runtime encryption is currently disabled.'
                  : 'Application-level field encryption is not active in this runtime (field_encryption_configured=false, field_encryption_active=false).'}
            </p>
          </section>

          <section
            aria-labelledby="config-secrets-heading"
            className="rounded-geo border border-border bg-surface p-4"
          >
            <h2 id="config-secrets-heading" className="text-sm font-semibold text-text">
              Secrets configured (read-only)
            </h2>
            <p className="mt-1 text-xs text-text-muted">
              Boolean presence indicators only — secret values are never returned by the API or
              displayed here.
            </p>

            {secretEntries.length === 0 ? (
              <p className="mt-3 text-xs text-text-muted">No secret presence flags reported.</p>
            ) : (
              <ul className="mt-3 divide-y divide-border rounded-geo border border-border bg-bg/40">
                {secretEntries.map(([name, isConfigured]) => {
                  const configured = Boolean(isConfigured);
                  return (
                    <li
                      key={name}
                      className="flex flex-wrap items-center justify-between gap-2 px-3 py-2.5 text-xs"
                    >
                      <span className="geo-mono font-medium text-text">{name}</span>
                      <span
                        className={
                          configured
                            ? 'geo-mono inline-flex items-center rounded-md bg-success/15 px-2 py-0.5 font-medium text-success'
                            : 'geo-mono inline-flex items-center rounded-md bg-warning/15 px-2 py-0.5 font-medium text-warning'
                        }
                      >
                        {configured ? 'Configured' : 'Not set'}
                      </span>
                    </li>
                  );
                })}
              </ul>
            )}
          </section>
        </div>
      ) : null}
    </AdminDemoPage>
  );
}
