import { AdminDemoPage } from './AdminDemoPage';

const rows = [
  { id: '1', action: 'step_up.success', actor: 'owner', at: '04:12:01Z' },
  { id: '2', action: 'device.revoke', actor: 'owner', at: '03:44:18Z' },
  { id: '3', action: 'session.revoke', actor: 'owner', at: '02:01:55Z' },
];

export function AuditPage() {
  return (
    <AdminDemoPage
      title="Audit"
      description="Scaffold sample audit rows — Overview uses live /admin/audit when authenticated."
    >
      <p className="mb-3 text-xs uppercase tracking-wide text-warning">Sample data</p>
      <ul className="divide-y divide-border rounded-geo border border-border bg-surface">
        {rows.map((r) => (
          <li key={r.id} className="flex items-center justify-between px-4 py-3 text-sm">
            <span className="font-mono text-accent">{r.action}</span>
            <span className="text-text-muted">
              {r.actor} · {r.at}
            </span>
          </li>
        ))}
      </ul>
    </AdminDemoPage>
  );
}
