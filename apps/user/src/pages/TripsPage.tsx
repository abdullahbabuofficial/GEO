import { Link } from 'react-router-dom';
import { tripDetailPath } from '@geo/config';
import { DemoPage } from '../components/DemoPage';
import { mockTrips } from '../data/mock';

export function TripsPage() {
  return (
    <DemoPage
      title="Trips"
      description="Durable route history only exists after explicit recording."
      emptyTitle="No recorded trips"
    >
      <ul className="space-y-2">
        {mockTrips.map((t) => (
          <li key={t.id}>
            <Link
              to={tripDetailPath(t.id)}
              className="flex min-h-11 items-center justify-between rounded-geo border border-border bg-surface px-4 py-3 hover:bg-surface-elevated"
            >
              <div>
                <p className="font-medium text-text">{t.device}</p>
                <p className="text-xs text-text-muted">
                  {t.distanceKm} km · {t.durationMin} min
                </p>
              </div>
              <span className="geo-mono text-xs capitalize text-accent-2">{t.status}</span>
            </Link>
          </li>
        ))}
      </ul>
    </DemoPage>
  );
}
