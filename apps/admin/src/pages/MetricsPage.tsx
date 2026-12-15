import { AdminDemoPage } from './AdminDemoPage';

export function MetricsPage() {
  return (
    <AdminDemoPage
      title="Metrics"
      description="Scaffold sample figures only — not live Prometheus data. Wire to /admin/metrics when dashboards ship."
    >
      <p className="mb-3 text-xs uppercase tracking-wide text-warning">Sample data</p>
      <div className="grid gap-3 sm:grid-cols-3">
        {[
          ['Ingest p95', '180ms'],
          ['Updates/s', '12'],
          ['Error rate', '0.0%'],
        ].map(([k, v]) => (
          <div key={k} className="rounded-geo border border-border bg-surface p-4">
            <p className="text-xs text-text-muted">{k}</p>
            <p className="mt-2 font-mono text-2xl text-accent">{v}</p>
          </div>
        ))}
      </div>
    </AdminDemoPage>
  );
}
