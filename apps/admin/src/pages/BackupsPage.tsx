import { AdminDemoPage } from './AdminDemoPage';

export function BackupsPage() {
  return (
    <AdminDemoPage
      title="Backups"
      description="Scaffold placeholder — wire to verified backup drills before trusting this surface."
    >
      <p className="mb-3 text-xs uppercase tracking-wide text-warning">Sample data</p>
      <p className="text-sm text-text">
        Last verified restore drill: <span className="font-mono text-text-muted">not run in this build</span>
      </p>
    </AdminDemoPage>
  );
}
