import { AdminDemoPage } from './AdminDemoPage';

export function BackupsPage() {
  return (
    <AdminDemoPage title="Backups" description="Encrypted backup verification (excludes Redis live state).">
      <p className="text-sm text-text">
        Last verified restore drill: <span className="font-mono text-success">OK</span> · retention 7 days
      </p>
    </AdminDemoPage>
  );
}
