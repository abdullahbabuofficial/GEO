import { SamplePreviewBanner } from '../components/SamplePreviewBanner';
import { AdminDemoPage } from './AdminDemoPage';

export function EventsPage() {
  return (
    <AdminDemoPage
      title="Events"
      description="Preview of carrier webhook and integration event diagnostics."
    >
      <SamplePreviewBanner detail="Entries below are static preview placeholders, not live integration events." />
      <ul className="space-y-2 text-sm">
        <li className="rounded-geo border border-border bg-surface px-3 py-2">
          <span className="font-mono text-text-muted">evt_01</span> · geofence.enter · deduped=false ·
          simulated
        </li>
        <li className="rounded-geo border border-border bg-surface px-3 py-2">
          <span className="font-mono text-text-muted">evt_02</span> · location.verify · agreement=true ·
          simulated
        </li>
      </ul>
    </AdminDemoPage>
  );
}
