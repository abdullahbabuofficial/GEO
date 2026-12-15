import { SamplePreviewBanner } from '../components/SamplePreviewBanner';
import { AdminDemoPage } from './AdminDemoPage';

export function BackupsPage() {
  return (
    <AdminDemoPage
      title="Backups"
      description="Preview of backup inventory and restore verification records."
    >
      <SamplePreviewBanner detail="This screen shows preview placeholder state until verified backup drills are connected." />
      <div className="rounded-geo border border-border bg-surface p-4 text-sm text-text">
        Last verified restore drill:{' '}
        <span className="font-mono text-text-muted">not run in this build</span>
      </div>
    </AdminDemoPage>
  );
}
