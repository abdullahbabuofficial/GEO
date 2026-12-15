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
          <li
            key={t.id}
            className="flex items-center justify-between rounded-geo border border-border bg-surface px-4 py-3"
          >
            <div>
              <p className="font-medium text-text">{t.device}</p>
              <p className="text-xs text-text-muted">
                {t.distanceKm} km · {t.durationMin} min
              </p>
            </div>
            <span className="geo-mono text-xs capitalize text-accent-2">{t.status}</span>
          </li>
        ))}
      </ul>
    </DemoPage>
  );
}
