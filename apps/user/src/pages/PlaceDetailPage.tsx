import { Link, useNavigate, useParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, deriveViewState } from '@geo/api-client';
import { APP_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function PlaceDetailPage() {
  const { id: placeId = '' } = useParams();
  const navigate = useNavigate();
  const qc = useQueryClient();

  const placeQ = useQuery({
    queryKey: ['geofences', placeId],
    queryFn: () => api.geofences.get(placeId),
    enabled: Boolean(placeId),
  });

  const deleteMut = useMutation({
    mutationFn: () => api.geofences.delete(placeId),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ['geofences'] });
      navigate(APP_ROUTES.places);
    },
  });

  const place = placeQ.data;
  const derivedState = deriveViewState([placeQ], placeQ.isSuccess && !place);

  return (
    <DemoPage
      title={place?.name ?? 'Place'}
      description={place ? `Place ${place.id}` : undefined}
      derivedState={derivedState}
      onRetry={() => void placeQ.refetch()}
      emptyTitle="Place not found"
    >
      {place ? (
        <div className="space-y-4">
          <dl className="grid gap-3 rounded-geo border border-border bg-surface p-4 sm:grid-cols-2">
            <div>
              <dt className="text-xs text-text-muted">Type</dt>
              <dd className="mt-1 capitalize text-text">
                {place.radius_m != null ? 'circle' : 'polygon'}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Radius</dt>
              <dd className="mt-1 font-mono text-text">
                {place.radius_m != null ? `${place.radius_m} m` : '—'}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Center</dt>
              <dd className="mt-1 font-mono text-text">
                {place.center
                  ? `${place.center.latitude.toFixed(5)}, ${place.center.longitude.toFixed(5)}`
                  : '—'}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Triggers</dt>
              <dd className="mt-1 font-mono text-accent-2">{place.triggers.join(', ')}</dd>
            </div>
          </dl>
          <div className="flex flex-wrap gap-2">
            <Button asChild variant="secondary">
              <Link to={APP_ROUTES.places}>Back to places</Link>
            </Button>
            <Button
              variant="danger"
              disabled={deleteMut.isPending}
              onClick={() => deleteMut.mutate()}
            >
              Delete place
            </Button>
          </div>
        </div>
      ) : null}
    </DemoPage>
  );
}
