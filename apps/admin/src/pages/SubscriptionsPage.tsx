import { AdminDemoPage } from './AdminDemoPage';

export function SubscriptionsPage() {
  return (
    <AdminDemoPage title="Subscriptions" description="Network geofence subscription lifecycle.">
      <table className="w-full text-left text-sm">
        <thead className="text-text-muted">
          <tr>
            <th className="p-2">ID</th>
            <th className="p-2">Shape</th>
            <th className="p-2">Status</th>
            <th className="p-2">Mode</th>
          </tr>
        </thead>
        <tbody>
          <tr className="border-t border-border">
            <td className="p-2 font-mono">sub_home</td>
            <td className="p-2">circle</td>
            <td className="p-2 text-success">active</td>
            <td className="p-2 text-accent">simulated</td>
          </tr>
        </tbody>
      </table>
    </AdminDemoPage>
  );
}
