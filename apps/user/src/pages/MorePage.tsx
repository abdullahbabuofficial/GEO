import { Link } from 'react-router-dom';
import { APP_ROUTES, resolveAdminURL } from '@geo/config';
import { DemoPage } from '../components/DemoPage';

type NavGroup = {
  id: string;
  title: string;
  items: { to: string; label: string; subtitle: string }[];
};

const GROUPS: NavGroup[] = [
  {
    id: 'more-monitoring',
    title: 'Monitoring & devices',
    items: [
      {
        to: APP_ROUTES.alerts,
        label: 'Alerts',
        subtitle: 'Geofence, confidence, and system event feed.',
      },
      {
        to: APP_ROUTES.trust,
        label: 'Location trust',
        subtitle: 'Advisory confidence scores and labeled carrier evidence.',
      },
      {
        to: APP_ROUTES.trips,
        label: 'Recorded trips',
        subtitle: 'Opt-in recorded routes and point retention windows.',
      },
      {
        to: APP_ROUTES.enroll,
        label: 'Enroll device',
        subtitle: 'Authorize a new endpoint with on-device confirmation.',
      },
    ],
  },
  {
    id: 'more-preferences',
    title: 'Preferences & security',
    items: [
      {
        to: APP_ROUTES.notifications,
        label: 'Notifications',
        subtitle: 'Coordinate-free private alert channel consents.',
      },
      {
        to: APP_ROUTES.privacy,
        label: 'Privacy',
        subtitle: 'Manage live TTL, trip recording, and carrier consents.',
      },
      {
        to: APP_ROUTES.security,
        label: 'Security',
        subtitle: 'Passkeys, active sessions, and FIDO2 step-up status.',
      },
      {
        to: APP_ROUTES.settings,
        label: 'Settings',
        subtitle: 'Display name, alert email, quiet hours, and theme.',
      },
      {
        to: APP_ROUTES.offline,
        label: 'Offline guidance',
        subtitle: 'What continues locally and what pauses while offline.',
      },
    ],
  },
];

export function MorePage() {
  return (
    <DemoPage
      title="More"
      description="Privacy, security, and operational tools for this owner-only platform."
      emptyTitle="Nothing here"
      emptyDescription="Additional tools appear after setup."
    >
      <div className="space-y-6">
        {GROUPS.map((group) => (
          <section key={group.id} aria-labelledby={group.id}>
            <h2
              id={group.id}
              className="mb-2 text-xs font-semibold uppercase tracking-wider text-text-muted"
            >
              {group.title}
            </h2>
            <ul className="divide-y divide-border rounded-geo border border-border bg-surface">
              {group.items.map((item) => (
                <li key={item.to}>
                  <Link
                    to={item.to}
                    className="flex min-h-11 items-center justify-between gap-4 px-4 py-3 transition hover:bg-surface-elevated"
                  >
                    <span className="min-w-0">
                      <span className="block text-sm font-medium text-text">{item.label}</span>
                      <span className="mt-0.5 block text-xs text-text-muted">{item.subtitle}</span>
                    </span>
                    <span aria-hidden="true" className="shrink-0 text-sm text-text-muted">
                      →
                    </span>
                  </Link>
                </li>
              ))}
            </ul>
          </section>
        ))}
        <section aria-labelledby="more-admin">
          <h2
            id="more-admin"
            className="mb-2 text-xs font-semibold uppercase tracking-wider text-text-muted"
          >
            Administration
          </h2>
          <ul className="divide-y divide-border rounded-geo border border-border bg-surface">
            <li>
              <a
                href={resolveAdminURL()}
                className="flex min-h-11 items-center justify-between gap-4 px-4 py-3 transition hover:bg-surface-elevated"
              >
                <span className="min-w-0">
                  <span className="block text-sm font-medium text-text">Admin console</span>
                  <span className="mt-0.5 block text-xs text-text-muted">
                    Control-plane health, carriers, audit log, and backups.
                  </span>
                </span>
                <span className="geo-mono shrink-0 text-xs text-text-muted">
                  Requires step-up ↗
                </span>
              </a>
            </li>
          </ul>
        </section>
      </div>
    </DemoPage>
  );
}

