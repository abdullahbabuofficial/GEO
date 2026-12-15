import { Link } from 'react-router-dom';
import { APP_ROUTES } from '@geo/config';
import { DemoPage } from '../components/DemoPage';

const links = [
  { to: APP_ROUTES.alerts, label: 'Alerts' },
  { to: APP_ROUTES.trips, label: 'Trips' },
  { to: APP_ROUTES.settings, label: 'Settings' },
  { to: APP_ROUTES.privacy, label: 'Privacy' },
  { to: APP_ROUTES.offline, label: 'Offline notice' },
];

export function MorePage() {
  return (
    <DemoPage title="More" description="Secondary destinations and account controls.">
      <ul className="overflow-hidden rounded-geo border border-border bg-surface">
        {links.map((l) => (
          <li key={l.to} className="border-b border-border last:border-b-0">
            <Link
              to={l.to}
              className="flex items-center justify-between px-4 py-3 text-sm text-text transition hover:bg-surface-elevated"
            >
              {l.label}
              <span className="text-text-muted">→</span>
            </Link>
          </li>
        ))}
      </ul>
    </DemoPage>
  );
}
