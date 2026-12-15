import { SamplePreviewBanner } from '../components/SamplePreviewBanner';
import { AdminDemoPage } from './AdminDemoPage';

export function SubscriptionsPage() {
  return (
    <AdminDemoPage
      title="Subscriptions"
      description="Preview of carrier geofence and location verification subscriptions."
    >
      <SamplePreviewBanner detail="Rows below are static preview placeholders, not live carrier subscription state." />
      <div className="overflow-x-auto rounded-geo border border-border bg-surface">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-border bg-surface-elevated/60 text-xs uppercase tracking-wide text-text-muted">
            <tr>
              <th className="px-4 py-2.5 font-medium">ID</th>
              <th className="px-4 py-2.5 font-medium">Shape</th>
              <th className="px-4 py-2.5 font-medium">Status</th>
              <th className="px-4 py-2.5 font-medium">Mode</th>
            </tr>
          </thead>
          <tbody>
            <tr className="border-t border-border">
              <td className="px-4 py-3 font-mono">sub_home</td>
              <td className="px-4 py-3">circle</td>
              <td className="px-4 py-3 text-success">active</td>
              <td className="px-4 py-3 text-warning">simulated</td>
            </tr>
          </tbody>
        </table>
      </div>
    </AdminDemoPage>
  );
}
