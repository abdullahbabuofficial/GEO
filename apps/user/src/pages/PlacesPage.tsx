import { Link, useNavigate } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState } from '@geo/api-client';
import { APP_ROUTES, placeDetailPath } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function PlacesPage() {
  const navigate = useNavigate();
  const placesQ = useQuery({
    queryKey: ['geofences'],
    queryFn: () => api.geofences.list(),
  });
  const places = placesQ.data?.geofences ?? [];
  const derivedState = deriveViewState([placesQ], placesQ.isSuccess && places.length === 0);

  return (
    <DemoPage
      title="Places"
      description="Geofences and named places for presence alerts."
      emptyTitle="No places defined"
      emptyDescription="Create a geofence to monitor arrivals and exits."
      emptyActionLabel="New place"
      onEmptyAction={() => navigate(APP_ROUTES.placesNew)}
      derivedState={derivedState}
      onRetry={() => void placesQ.refetch()}
    >
      <div className="mb-3">
        <Button asChild>
          <Link to={APP_ROUTES.placesNew}>New place</Link>
        </Button>
      </div>
      <ul className="space-y-2">
        {places.map((p) => (
          <li key={p.id}>
            <Link
              to={placeDetailPath(p.id)}
              className="flex min-h-11 items-center justify-between rounded-geo border border-border bg-surface px-4 py-3 transition hover:border-accent/40"
            >
              <div>
                <p className="font-medium text-text">{p.name}</p>
                <p className="text-xs capitalize text-text-muted">
                  {p.radius_m != null ? `circle · ${p.radius_m}m` : 'polygon'} ·{' '}
                  {p.enabled ? 'enabled' : 'disabled'}
                </p>
              </div>
              <span className="geo-mono text-xs text-accent-2">
                {p.triggers.join('/')}
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </DemoPage>
  );
}
