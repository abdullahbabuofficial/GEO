import { Link } from 'react-router-dom';
import { deviceDetailPath } from '@geo/config';
import { DemoPage } from '../components/DemoPage';
import { mockDevices } from '../data/mock';

export function DevicesPage() {
  return (
    <DemoPage
      title="Devices"
      description="Authorized tracking endpoints. Enrollment requires on-device confirmation."
      emptyTitle="No enrolled devices"
    >
      <ul className="space-y-2">
        {mockDevices.map((d) => (
          <li key={d.id}>
            <Link
              to={deviceDetailPath(d.id)}
              className="flex items-center justify-between rounded-geo border border-border bg-surface px-4 py-3 transition hover:border-accent/40"
            >
              <div>
                <p className="font-medium text-text">{d.name}</p>
                <p className="text-xs text-text-muted">
                  {d.status} · last seen {d.lastSeen}
                </p>
              </div>
              <span className="geo-mono text-xs text-accent">
                conf {(d.confidence * 100).toFixed(0)}%
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </DemoPage>
  );
}
