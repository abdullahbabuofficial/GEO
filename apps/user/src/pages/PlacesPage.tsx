import { Link } from 'react-router-dom';
import { APP_ROUTES, placeDetailPath } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';
import { mockPlaces } from '../data/mock';

export function PlacesPage() {
  return (
    <DemoPage
      title="Places"
      description="Geofences and named places for presence alerts."
      emptyTitle="No places defined"
      emptyDescription="Create a geofence to monitor arrivals and exits."
    >
      <div className="mb-3">
        <Button asChild>
          <Link to={APP_ROUTES.placesNew}>New place</Link>
        </Button>
      </div>
      <ul className="space-y-2">
        {mockPlaces.map((p) => (
          <li key={p.id}>
            <Link
              to={placeDetailPath(p.id)}
              className="flex min-h-11 items-center justify-between rounded-geo border border-border bg-surface px-4 py-3 transition hover:border-accent/40"
            >
              <div>
                <p className="font-medium text-text">{p.name}</p>
                <p className="text-xs capitalize text-text-muted">
                  {p.type} · {p.radiusM}m
                </p>
              </div>
              <span className="geo-mono text-xs text-accent-2">{p.devicesInside} inside</span>
            </Link>
          </li>
        ))}
      </ul>
    </DemoPage>
  );
}
