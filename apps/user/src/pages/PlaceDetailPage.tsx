import { useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  isApiClientError,
  isServiceUnavailable,
} from '@geo/api-client';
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

function shortId(id: string): string {
  return id.length > 8 ? `${id.slice(0, 8)}…` : id;
}

export function PlaceDetailPage() {
  const { id: placeId = '' } = useParams();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [confirmDeleteOpen, setConfirmDeleteOpen] = useState(false);
  const deleteTriggerRef = useRef<HTMLButtonElement>(null);
  const [deleteError, setDeleteError] = useState<string | null>(null);

  const placeQ = useQuery({
    queryKey: ['geofences', placeId],
    queryFn: () => api.geofences.get(placeId),
    enabled: Boolean(placeId),
  });

  const deleteMut = useMutation({
    mutationFn: () => api.geofences.delete(placeId),
    onSuccess: async () => {
      setDeleteError(null);
      setConfirmDeleteOpen(false);
      await qc.invalidateQueries({ queryKey: ['geofences'] });
      navigate(APP_ROUTES.places);
    },
    onError: (err) => {
      setDeleteError(
        isServiceUnavailable(err)
          ? 'Service unavailable. Try again shortly.'
          : isApiClientError(err)
            ? err.message
            : 'Could not delete place.',
      );
    },
  });

  const place = placeQ.data;
  const derivedState = deriveViewState([placeQ], placeQ.isSuccess && !place);

  return (
    <DemoPage
      title={place?.name ?? 'Place'}
      description={place ? `Place ${shortId(place.id)}` : undefined}
      derivedState={derivedState}
      onRetry={() => void placeQ.refetch()}
      emptyTitle="Place not found"
    >
      {place ? (
        <div className="space-y-4">
          <dl className="grid gap-3 rounded-geo border border-border bg-surface p-4 sm:grid-cols-2">
            <div>
              <dt className="text-xs text-text-muted">Status</dt>
              <dd className="mt-1">
                <span
                  className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium ${
                    place.enabled
                      ? 'bg-success/15 text-success'
                      : 'bg-surface-elevated text-text-muted'
                  }`}
                >
                  {place.enabled ? 'Enabled' : 'Disabled'}
                </span>
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Type</dt>
              <dd className="mt-1 capitalize text-text">
                {place.radius_m != null ? 'circle' : 'polygon'}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Radius</dt>
              <dd className="geo-mono mt-1 tabular-nums text-text">
                {place.radius_m != null ? `${place.radius_m} m` : '—'}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Center</dt>
              <dd className="geo-mono mt-1 tabular-nums text-text">
                {place.center
                  ? `${place.center.latitude.toFixed(5)}, ${place.center.longitude.toFixed(5)}`
                  : '—'}
              </dd>
            </div>
            <div>
              <dt className="text-xs text-text-muted">Triggers</dt>
              <dd className="geo-mono mt-1 text-accent-2">{place.triggers.join(', ')}</dd>
            </div>
            <div className="sm:col-span-2">
              <dt className="text-xs text-text-muted">Place ID</dt>
              <dd className="geo-mono mt-1 break-all text-xs text-text">{place.id}</dd>
            </div>
          </dl>
          <div className="flex flex-wrap gap-2">
            <Button asChild variant="secondary" size="md" className="min-h-11">
              <Link to={APP_ROUTES.places}>Back to places</Link>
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
              Delete place
            </Button>
          </div>
        </div>
      ) : null}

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
            <DialogTitle>Delete place?</DialogTitle>
            <DialogDescription>
              Permanently remove{' '}
              <span className="font-medium text-text">{place?.name ?? 'this place'}</span>.
              Arrival and exit alerts for this geofence will stop immediately.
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
