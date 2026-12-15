import { AdminDemoPage } from './AdminDemoPage';

const deps = [
  { name: 'core-api', status: 'healthy' },
  { name: 'ingest-gateway', status: 'healthy' },
  { name: 'camara-bridge', status: 'healthy' },
  { name: 'postgres', status: 'healthy' },
  { name: 'redis', status: 'healthy' },
  { name: 'camara-simulator', status: 'simulated' },
];

export function HealthPage() {
  return (
    <AdminDemoPage title="Health" description="Service readiness and dependency health.">
      <ul className="divide-y divide-border rounded-geo border border-border bg-surface">
        {deps.map((d) => (
          <li key={d.name} className="flex justify-between px-4 py-3 text-sm">
            <span className="font-mono text-text">{d.name}</span>
            <span className="text-success">{d.status}</span>
          </li>
        ))}
      </ul>
    </AdminDemoPage>
  );
}
