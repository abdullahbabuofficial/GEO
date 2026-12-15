import { DemoPage } from '../components/DemoPage';

export function SystemPage() {
  return (
    <DemoPage title="System" description="Service health snapshot (mock).">
      <dl className="grid gap-3 sm:grid-cols-2">
        {[
          ['core-api', 'ok'],
          ['ingest-gateway', 'ok'],
          ['camara-bridge', 'degraded'],
          ['redis live store', 'ok'],
        ].map(([k, v]) => (
          <div key={k} className="rounded-geo border border-border bg-surface p-4">
            <dt className="text-xs text-text-muted">{k}</dt>
            <dd
              className={
                v === 'ok' ? 'mt-1 font-mono text-success' : 'mt-1 font-mono text-warning'
              }
            >
              {v}
            </dd>
          </div>
        ))}
      </dl>
    </DemoPage>
  );
}
