import { useEffect, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isApiClientError,
  isServiceUnavailable,
} from '@geo/api-client';
import { LazyMapView, type Map, type MapViewHandle } from '@geo/maps/view';
import { addMarker } from '@geo/maps/markers';
import { APP_ROUTES } from '@geo/config';
import {
  Button,
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

function readRouteAccentColor(): string {
  if (typeof window === 'undefined' || typeof document === 'undefined') return '';
  return getComputedStyle(document.documentElement).getPropertyValue('--accent-2').trim();
}

function shortId(id: string): string {
  return id.length > 8 ? `${id.slice(0, 8)}…` : id;
}

function formatDistance(m?: number): string {
  if (m == null) return '—';
  if (m < 1000) return `${Math.round(m)} m`;
  return `${(m / 1000).toFixed(1)} km`;
}

function formatRetention(iso?: string): string {
  if (!iso) return '—';
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? iso : date.toLocaleDateString();
}

function tripStatusBadgeClass(status: string): string {
  if (status === 'recording') return 'bg-critical/15 text-critical';
  if (status === 'paused') return 'bg-warning/15 text-warning';
  return 'bg-accent-2/10 text-accent-2';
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
    addMarker(map, [first.longitude, first.latitude], {
      color: routeColor,
      label: 'Trip start location',
    });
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
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false);
  const deleteTriggerRef = useRef<HTMLButtonElement>(null);
  const [deleteError, setDeleteError] = useState<string | null>(null);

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
      setDeleteError(null);
      setConfirmDeleteOpen(false);
      await qc.invalidateQueries({ queryKey: ['trips'] });
      navigate(APP_ROUTES.trips);
    },
    onError: (err) => {
      setDeleteError(
        isServiceUnavailable(err)
          ? 'Service unavailable. Try again shortly.'
          : isApiClientError(err)
            ? err.message
            : 'Could not delete trip.',
      );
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
          ? `Interactive route for trip ${trip.id.slice(0, 8)} — points exist only because recording was explicit.`
          : tripId
            ? `Trip ${tripId.slice(0, 8)}`
            : undefined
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
        <div className="relative h-56 bg-surface-elevated">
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
        {trip ? (
          <dl className="grid gap-3 border-t border-border bg-surface p-4 sm:grid-cols-2 lg:grid-cols-4">
            <div>
              <dt className="text-xs text-text-muted">Status</dt>
              <dd className="mt-1">
                <span
                  className={`geo-mono inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium capitalize ${tripStatusBadgeClass(trip.status)}`}
                >
                  {trip.status}
                </span>
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Points</dt>
              <dd className="geo-mono mt-1 text-sm font-medium tabular-nums text-text">
                {trip.point_count}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Distance</dt>
              <dd className="geo-mono mt-1 text-sm font-medium tabular-nums text-text">
                {formatDistance(trip.distance_m)}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Retention until</dt>
              <dd className="geo-mono mt-1 text-sm font-medium tabular-nums text-text">
                {formatRetention(trip.retention_until)}
              </dd>
            </div>
          </dl>
        ) : null}
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-border bg-surface px-4 py-3">
          <Button asChild variant="secondary" size="md" className="min-h-11">
            <Link to={APP_ROUTES.trips}>Back to trips</Link>
          </Button>
          <Button
            ref={deleteTriggerRef}
            variant="danger"
            size="md"
            className="min-h-11"
            disabled={deleteMut.isPending}
            onClick={() => {
              setDeleteError(null);
              setConfirmDeleteOpen(true);
            }}
          >
            Delete trip
          </Button>
        </div>
      </div>

      <Dialog
        open={confirmDeleteOpen}
        onOpenChange={(open) => {
          if (!open && !deleteMut.isPending) {
            setConfirmDeleteOpen(false);
            setDeleteError(null);
          }
        }}
      >
        <DialogContent
          onCloseAutoFocus={(event) => {
            const trigger = deleteTriggerRef.current;
            if (trigger && trigger.isConnected && !trigger.disabled) {
              event.preventDefault();
              trigger.focus();
            }
          }}
        >
          <DialogHeader>
            <DialogTitle>Delete recorded trip?</DialogTitle>
            <DialogDescription>
              All stored route points for trip{' '}
              <span className="geo-mono font-medium text-text">
                {shortId(trip?.id ?? tripId)}
              </span>{' '}
              will be permanently removed and cannot be recovered.
            </DialogDescription>
          </DialogHeader>

          {deleteError ? (
            <div
              role="alert"
              aria-live="assertive"
              className="mb-4 rounded-geo border border-critical/40 bg-critical/10 px-3 py-2 text-xs text-critical"
            >
              {deleteError}
            </div>
          ) : null}

          <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
            <Button
              variant="secondary"
              size="md"
              className="min-h-11"
              disabled={deleteMut.isPending}
              onClick={() => {
                setConfirmDeleteOpen(false);
                setDeleteError(null);
              }}
            >
              Cancel
            </Button>
            <Button
              variant="danger"
              size="md"
              className="min-h-11"
              disabled={deleteMut.isPending}
              onClick={() => {
                setDeleteError(null);
                deleteMut.mutate();
              }}
            >
              {deleteMut.isPending ? 'Deleting…' : 'Confirm delete'}
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </DemoPage>
  );
}
