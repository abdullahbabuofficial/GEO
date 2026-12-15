import { DemoPage } from '../components/DemoPage';
import { mockAlerts } from '../data/mock';

export function AlertsPage() {
  return (
    <DemoPage title="Alerts" description="Geofence and confidence events." emptyTitle="No alerts">
      <ul className="divide-y divide-border rounded-geo border border-border bg-surface">
        {mockAlerts.map((a) => (
          <li key={a.id} className="px-4 py-3">
            <div className="flex items-center justify-between gap-3">
              <p className="font-medium text-text">{a.title}</p>
              <span
                className={
                  a.severity === 'critical' ? 'text-xs text-critical' : 'text-xs text-warning'
                }
              >
                {a.severity}
              </span>
            </div>
            <p className="text-sm text-text-muted">
              {a.device} · {a.at}
            </p>
          </li>
        ))}
      </ul>
    </DemoPage>
  );
}
