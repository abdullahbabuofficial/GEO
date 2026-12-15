import { useEffect, useRef } from 'react';
import { useParams, useNavigate } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, deriveViewState } from '@geo/api-client';
import { LazyMapView, type Map, type MapViewHandle } from '@geo/maps/view';
import { addMarker } from '@geo/maps/markers';
import { APP_ROUTES } from '@geo/config';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

function readRouteAccentColor(): string {
  if (typeof window === 'undefined' || typeof document === 'undefined') return '';
  return getComputedStyle(document.documentElement).getPropertyValue('--accent-2').trim();
}

function paintRoute(map: Map, points: { longitude: number; latitude: number }[]) {
  if (points.length === 0) return;
  const sourceId = 'trip-route';
  const routeColor = readRouteAccentColor() || 'currentColor';
  const data = {
    type: 'Feature' as const,
    properties: {},
    geometry: {
      type: 'LineString' as const,
      coordinates: points.map((p) => [p.longitude, p.latitude]),
    },
  };
  const existing = map.getSource(sourceId) as { setData?: (d: unknown) => void } | undefined;
  if (existing?.setData) {
    existing.setData(data);
  } else if (!map.getSource(sourceId)) {
    map.addSource(sourceId, { type: 'geojson', data });
    map.addLayer({
      id: 'trip-route-line',
      type: 'line',
      source: sourceId,
      paint: { 'line-color': routeColor, 'line-width': 3 },
    });
    const first = points[0];
    addMarker(map, [first.longitude, first.latitude], { color: routeColor });
  }
  const bounds = points.reduce(
    (b, p) => {
      b[0] = Math.min(b[0], p.longitude);
      b[1] = Math.min(b[1], p.latitude);
      b[2] = Math.max(b[2], p.longitude);
      b[3] = Math.max(b[3], p.latitude);
      return b;
    },
    [points[0].longitude, points[0].latitude, points[0].longitude, points[0].latitude] as [
      number,
      number,
      number,
      number,
    ],
  );
  map.fitBounds(
    [
      [bounds[0], bounds[1]],
      [bounds[2], bounds[3]],
    ],
    { padding: 48, maxZoom: 15 },
  );
}

export function TripDetailPage() {
  const { id: tripId = '' } = useParams();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const mapRef = useRef<MapViewHandle>(null);

  const tripQ = useQuery({
    queryKey: ['trips', tripId],
    queryFn: () => api.trips.get(tripId),
    enabled: Boolean(tripId),
  });
  const pointsQ = useQuery({
    queryKey: ['trips', tripId, 'points'],
    queryFn: () => api.trips.points(tripId),
    enabled: Boolean(tripId),
  });

  const deleteMut = useMutation({
    mutationFn: () => api.trips.delete(tripId),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ['trips'] });
      navigate(APP_ROUTES.trips);
    },
  });

  const trip = tripQ.data;
  const points = pointsQ.data?.points ?? [];
  const derivedState = deriveViewState([tripQ, pointsQ], tripQ.isSuccess && !trip);

  useEffect(() => {
    const map = mapRef.current?.getMap?.();
    if (map && points.length) paintRoute(map, points);
  }, [points]);

  return (
    <DemoPage
      title="Trip playback"
      description={
        trip
          ? `Interactive route for trip ${trip.id}. Points exist only because recording was explicit.`
          : `Trip ${tripId}`
      }
      emptyTitle="Trip not found"
      emptyDescription="This journey was deleted or never recorded."
      derivedState={derivedState}
      onRetry={() => {
        void tripQ.refetch();
        void pointsQ.refetch();
      }}
      partialDescription="Trip metadata loaded; points feed failed or is empty."
    >
      <div className="overflow-hidden rounded-geo border border-border">
        <div className="relative h-56 bg-[linear-gradient(135deg,#101827,#172235)]">
          {points.length > 0 ? (
            <LazyMapView
              ref={mapRef}
              className="absolute inset-0"
              center={[points[0].longitude, points[0].latitude]}
              zoom={12}
              onReady={(map) => paintRoute(map, points)}
            />
          ) : (
            <div className="flex h-full items-center justify-center text-sm text-text-muted">
              No points yet
            </div>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2 border-t border-border bg-surface p-4">
          {trip ? (
            <p className="mr-auto text-sm text-text-muted">
              {trip.status} · {trip.point_count} pts
              {trip.distance_m != null ? ` · ${(trip.distance_m / 1000).toFixed(1)} km` : ''}
            </p>
          ) : null}
          <Button
            variant="danger"
            disabled={deleteMut.isPending}
            onClick={() => deleteMut.mutate()}
          >
            Delete trip
          </Button>
        </div>
      </div>
    </DemoPage>
  );
}
