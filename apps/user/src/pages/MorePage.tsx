import { Link } from 'react-router-dom';
import { APP_ROUTES, resolveAdminURL } from '@geo/config';
import { DemoPage } from '../components/DemoPage';

const links = [
  { to: APP_ROUTES.enroll, label: 'Enroll device' },
  { to: APP_ROUTES.trust, label: 'Location trust' },
  { to: APP_ROUTES.trips, label: 'Recorded trips' },
  { to: APP_ROUTES.notifications, label: 'Notifications' },
  { to: APP_ROUTES.settings, label: 'Settings' },
  { to: APP_ROUTES.privacy, label: 'Privacy' },
  { to: APP_ROUTES.security, label: 'Security' },
  { to: APP_ROUTES.offline, label: 'Offline guidance' },
];

export function MorePage() {
  return (
    <DemoPage
      title="More"
      description="Privacy, security, and operational tools for this owner-only platform."
      emptyTitle="Nothing here"
      emptyDescription="Additional tools appear after setup."
    >
      <ul className="divide-y divide-border rounded-geo border border-border bg-surface">
        {links.map((l) => (
          <li key={l.to}>
            <Link
              to={l.to}
              className="flex min-h-11 items-center px-4 py-3 text-sm text-text hover:bg-surface-elevated"
            >
              {l.label}
            </Link>
          </li>
        ))}
        <li>
          <a
            href={resolveAdminURL()}
            className="flex min-h-11 items-center justify-between gap-3 px-4 py-3 text-sm text-text hover:bg-surface-elevated"
          >
            <span>Admin console</span>
            <span className="geo-mono text-xs text-text-muted">Requires step-up ↗</span>
          </a>
        </li>
      </ul>
    </DemoPage>
  );
}
