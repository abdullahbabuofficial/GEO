import { useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { api, circleToPolygon, isApiClientError } from '@geo/api-client';
import { APP_ROUTES, placeDetailPath } from '@geo/config';
import { LazyMapView, type Map, type MapViewHandle } from '@geo/maps/view';
import { GeofenceDraw } from '@geo/maps/draw';
import { Button } from '@geo/ui';
import { DemoPage } from '../components/DemoPage';

export function PlaceEditorPage() {
  const navigate = useNavigate();
  const qc = useQueryClient();
  const mapRef = useRef<MapViewHandle>(null);
  const [mapInstance, setMapInstance] = useState<Map | null>(null);
  const [name, setName] = useState('Home');
  const [radiusM, setRadiusM] = useState(150);
  const [coords, setCoords] = useState('');
  const [formError, setFormError] = useState<string | null>(null);
  const saveLock = useRef(false);
  const [saveLocked, setSaveLocked] = useState(false);

  const createMut = useMutation({
    mutationFn: async () => {
      const parts = coords.split(',').map((s) => s.trim());
      const lat = Number(parts[0]);
      const lng = Number(parts[1]);
      if (!Number.isFinite(lat) || !Number.isFinite(lng)) {
        throw new Error('Enter center as "latitude, longitude".');
      }
      if (!(radiusM >= 1)) {
        throw new Error('Radius must be at least 1 meter.');
      }
      return api.geofences.create({
        name: name.trim() || 'Untitled',
        geometry: circleToPolygon(lat, lng, radiusM),
        center: { latitude: lat, longitude: lng },
        radius_m: radiusM,
        triggers: ['enter', 'exit'],
        enabled: true,
      });
    },
    onSuccess: async (place) => {
      await qc.invalidateQueries({ queryKey: ['geofences'] });
      navigate(placeDetailPath(place.id));
    },
    onError: (err) => {
      if (isApiClientError(err)) setFormError(err.message);
      else if (err instanceof Error) setFormError(err.message);
      else setFormError('Failed to create place');
    },
  });

  return (
    <DemoPage
      title="New place"
      description="Draw a circle on the map or enter a center point and radius to create a geofence."
      emptyTitle="Editor unavailable"
      emptyDescription="Map drawing tools failed to load."
      derivedState="active"
      hideSwitcher
    >
      <div className="overflow-hidden rounded-geo border border-border bg-bg">
        <div className="relative h-64 bg-surface-elevated">
          <LazyMapView
            ref={mapRef}
            className="absolute inset-0"
            center={[0, 0]}
            zoom={2}
            onReady={(map) => setMapInstance(map)}
          />
          <GeofenceDraw
            map={mapInstance}
            onCircleComplete={(draft) => {
              setCoords(`${draft.latitude.toFixed(6)}, ${draft.longitude.toFixed(6)}`);
              setRadiusM(draft.radiusMeters);
            }}
          />
          <p className="pointer-events-none absolute bottom-2 left-2 right-2 rounded-geo border border-border bg-surface/90 px-3 py-1.5 text-center text-xs text-text backdrop-blur">
            Click map to draw a circle · values sync into the form below
          </p>
        </div>
        <div className="space-y-3 border-t border-border bg-surface p-4">
          <label className="block text-sm">
            <span className="text-text-muted">Name</span>
            <input
              className="mt-1 min-h-11 w-full rounded-geo border border-border bg-bg px-3 py-2 text-text"
              value={name}
              onChange={(e) => setName(e.target.value)}
              aria-label="Place name"
            />
          </label>
          <label className="block text-sm">
            <span className="text-text-muted">Radius (m) for circle</span>
            <input
              type="number"
              min={1}
              className="mt-1 min-h-11 w-full rounded-geo border border-border bg-bg px-3 py-2 font-mono tabular-nums text-text"
              value={radiusM}
              onChange={(e) => setRadiusM(Number(e.target.value))}
              aria-label="Radius meters"
            />
          </label>
          <label className="block text-sm">
            <span className="text-text-muted">Center lat, lng</span>
            <input
              className="mt-1 min-h-11 w-full rounded-geo border border-border bg-bg px-3 py-2 font-mono tabular-nums text-text"
              value={coords}
              onChange={(e) => setCoords(e.target.value)}
              placeholder="latitude, longitude"
              aria-label="Center coordinates"
            />
          </label>
          {formError ? (
            <p role="alert" aria-live="assertive" className="text-sm text-critical">
              {formError}
            </p>
          ) : null}
          <div className="flex flex-wrap gap-2">
            <Button
              size="md"
              className="min-h-11"
              disabled={createMut.isPending || saveLocked}
              aria-busy={createMut.isPending || saveLocked}
              onClick={() => {
                if (saveLock.current || createMut.isPending) return;
                saveLock.current = true;
                setSaveLocked(true);
                setFormError(null);
                createMut.mutate(undefined, {
                  onSettled: () => {
                    saveLock.current = false;
                    setSaveLocked(false);
                  },
                });
              }}
            >
              {createMut.isPending || saveLocked ? 'Saving…' : 'Save place'}
            </Button>
            <Button asChild variant="secondary" size="md" className="min-h-11">
              <Link to={APP_ROUTES.places}>Cancel</Link>
            </Button>
          </div>
        </div>
      </div>
    </DemoPage>
  );
}
