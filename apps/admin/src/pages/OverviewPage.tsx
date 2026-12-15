import { DemoPage } from '../components/DemoPage';

export function OverviewPage() {
  return (
    <DemoPage title="Overview" description="Privileged control-plane status.">
      <div className="grid gap-3 sm:grid-cols-3">
        {[
          { label: 'Active sessions', value: '2' },
          { label: 'Devices enrolled', value: '3' },
          { label: 'Audit events (24h)', value: '128' },
        ].map((c) => (
          <div key={c.label} className="rounded-geo border border-border bg-surface p-4">
            <p className="text-xs text-text-muted">{c.label}</p>
            <p className="mt-2 font-mono text-2xl text-text">{c.value}</p>
          </div>
        ))}
      </div>
    </DemoPage>
  );
}
