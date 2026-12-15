import { AdminDemoPage } from './AdminDemoPage';

export function ConfigPage() {
  return (
    <AdminDemoPage title="Config" description="Validated private system configuration (secrets redacted).">
      <pre className="overflow-x-auto rounded-geo border border-border bg-bg p-4 font-mono text-xs text-text-muted">
        {`GEO_ENV=development
LIVE_LOCATION_TTL_SECONDS=90
CAMARA_MODE=simulator
REGISTRATION=disabled`}
      </pre>
    </AdminDemoPage>
  );
}
