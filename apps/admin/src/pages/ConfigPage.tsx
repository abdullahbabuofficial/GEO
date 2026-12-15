import { AdminDemoPage } from './AdminDemoPage';

export function ConfigPage() {
  return (
    <AdminDemoPage
      title="Config"
      description="Scaffold sample of non-secret flags — not a live config dump."
    >
      <p className="mb-3 text-xs uppercase tracking-wide text-warning">Sample data</p>
      <pre className="overflow-x-auto rounded-geo border border-border bg-bg p-4 font-mono text-xs text-text-muted">
        {`GEO_ENV=development
LIVE_LOCATION_TTL_SECONDS=90
CAMARA_MODE=simulator
REGISTRATION=disabled`}
      </pre>
    </AdminDemoPage>
  );
}
