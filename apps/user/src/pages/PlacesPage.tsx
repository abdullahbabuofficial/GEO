import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { api, deriveViewState } from '@geo/api-client';
import { APP_ROUTES, placeDetailPath } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function PlacesPage() {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const placesQ = useQuery({
    queryKey: ['geofences'],
    queryFn: () => api.geofences.list(),
  });
  const places = placesQ.data?.geofences ?? [];
  const derivedState = deriveViewState([placesQ], placesQ.isSuccess && places.length === 0);
  const resolvedState = params.get('state') ?? derivedState;
  const showHeaderAction = resolvedState === 'active' || resolvedState === 'partial';

  return (
    <DemoPage
      title="Places"
      description="Geofences and named places for presence alerts."
      headerActions={
        showHeaderAction ? (
          <Button asChild size="md" className="min-h-11">
            <Link to={APP_ROUTES.placesNew}>New place</Link>
          </Button>
        ) : undefined
      }
      emptyTitle="No places defined"
      emptyDescription="Create a geofence to monitor arrivals and exits."
      emptyActionLabel="New place"
      onEmptyAction={() => navigate(APP_ROUTES.placesNew)}
      derivedState={derivedState}
      onRetry={() => void placesQ.refetch()}
    >
      <ul className="space-y-2">
        {places.map((p) => (
          <li key={p.id}>
            <Link
              to={placeDetailPath(p.id)}
              className="group flex min-h-11 items-center justify-between gap-3 rounded-geo border border-border bg-surface px-4 py-3 transition hover:border-accent/40"
            >
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2">
                  <p className="truncate font-medium text-text">{p.name}</p>
                  <span
                    className={`inline-flex shrink-0 items-center rounded-full px-2 py-0.5 text-xs font-medium ${
                      p.enabled
                        ? 'bg-success/15 text-success'
                        : 'bg-surface-elevated text-text-muted'
                    }`}
                  >
                    {p.enabled ? 'Enabled' : 'Disabled'}
                  </span>
                </div>
                <p className="mt-0.5 text-xs tabular-nums text-text-muted">
                  {p.radius_m != null ? `Circle · ${p.radius_m} m` : 'Polygon'}
                </p>
              </div>
              <div className="flex shrink-0 items-center gap-2.5">
                <span className="geo-mono text-xs text-accent-2">
                  {p.triggers.join('/')}
                </span>
                <span
                  aria-hidden="true"
                  className="text-sm text-text-muted transition group-hover:translate-x-0.5 group-hover:text-accent"
                >
                  →
                </span>
              </div>
            </Link>
          </li>
        ))}
      </ul>
    </DemoPage>
  );
}
