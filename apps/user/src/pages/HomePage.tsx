import { Link } from 'react-router-dom';
import { APP_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';
import { mockAlerts, mockDevices } from '../data/mock';

export function HomePage() {
  const online = mockDevices.filter((d) => d.status === 'online').length;

  return (
    <DemoPage
      title="Home"
      description="Live posture for enrolled devices. Coordinates remain volatile unless you start a trip."
      emptyTitle="No devices enrolled"
      emptyDescription="Confirm enrollment on a tracking device to begin monitoring."
    >
      <div className="grid gap-4 md:grid-cols-3">
        <div className="rounded-geo border border-border bg-surface p-4">
          <p className="text-xs uppercase tracking-wide text-text-muted">Online</p>
          <p className="mt-2 font-mono text-3xl text-accent">{online}</p>
        </div>
        <div className="rounded-geo border border-border bg-surface p-4">
          <p className="text-xs uppercase tracking-wide text-text-muted">Enrolled</p>
          <p className="mt-2 font-mono text-3xl text-text">{mockDevices.length}</p>
        </div>
        <div className="rounded-geo border border-border bg-surface p-4">
          <p className="text-xs uppercase tracking-wide text-text-muted">Open alerts</p>
          <p className="mt-2 font-mono text-3xl text-warning">{mockAlerts.length}</p>
        </div>
      </div>

      <section className="mt-2">
        <div className="mb-2 flex items-center justify-between">
          <h2 className="text-sm font-semibold text-text">Recent alerts</h2>
          <Button asChild variant="ghost" size="sm">
            <Link to={APP_ROUTES.alerts}>View all</Link>
          </Button>
        </div>
        <ul className="divide-y divide-border rounded-geo border border-border bg-surface">
          {mockAlerts.map((a) => (
            <li key={a.id} className="flex items-center justify-between gap-3 px-4 py-3 text-sm">
              <div>
                <p className="font-medium text-text">{a.title}</p>
                <p className="text-text-muted">{a.device}</p>
              </div>
              <span className="geo-mono text-xs text-text-muted">{a.at}</span>
            </li>
          ))}
        </ul>
      </section>
    </DemoPage>
  );
}
