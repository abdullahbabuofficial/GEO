import { AdminDemoPage } from './AdminDemoPage';

export function MetricsPage() {
  return (
    <AdminDemoPage title="Metrics" description="Ingestion throughput, latency, and errors (no location labels).">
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
