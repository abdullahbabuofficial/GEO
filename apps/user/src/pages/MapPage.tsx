import { useEffect, useRef } from 'react';
import {
  Button,
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
  StateSwitcher,
  StateView,
} from '@geo/ui';
import {
  LazyMapView,
  accuracyCircle,
  addMarker,
  type Map,
  type MapViewHandle,
} from '@geo/maps';

import { useViewState } from '../hooks/useViewState';
import { useBrowserLocation } from '../hooks/useBrowserLocation';
import { useUiStore } from '../store/uiStore';
import { mockDevices, mockLivePoint } from '../data/mock';

function paintLiveLayer(map: Map, lon: number, lat: number, accuracyM: number) {
  const sourceId = 'accuracy';
  const circle = accuracyCircle(lon, lat, accuracyM);
  const existing = map.getSource(sourceId) as { setData?: (d: unknown) => void } | undefined;
  if (existing?.setData) {
    existing.setData(circle);
  } else if (!map.getSource(sourceId)) {
    map.addSource(sourceId, { type: 'geojson', data: circle });
    map.addLayer({
      id: 'accuracy-fill',
      type: 'fill',
      source: sourceId,
      paint: { 'fill-color': '#38BDF8', 'fill-opacity': 0.15 },
    });
    map.addLayer({
      id: 'accuracy-line',
      type: 'line',
      source: sourceId,
      paint: { 'line-color': '#38BDF8', 'line-width': 1.5 },
    });
    addMarker(map, [lon, lat], { color: '#14B8A6' });
  }
  map.flyTo({ center: [lon, lat], zoom: 13, essential: true });
}

export function MapPage() {
  const { state, setState } = useViewState();
  const mapRef = useRef<MapViewHandle>(null);
  const { mapSheetOpen, setMapSheetOpen } = useUiStore();
  const loc = useBrowserLocation();

  const lon = loc.fix?.longitude ?? mockLivePoint.lon;
  const lat = loc.fix?.latitude ?? mockLivePoint.lat;
  const accuracy = loc.fix?.accuracy ?? mockLivePoint.accuracyM;

  useEffect(() => {
    const map = mapRef.current?.getMap?.();
    if (map && loc.fix) paintLiveLayer(map, lon, lat, accuracy);
  }, [loc.fix, lon, lat, accuracy]);

  return (
    <div className="relative h-[calc(100dvh-3.5rem-4rem)] lg:h-full">
      {loc.isRecording ? (
        <div
          className="absolute left-0 right-0 top-0 z-30 bg-critical px-3 py-2 text-center text-xs font-medium text-bg"
          role="status"
          aria-live="polite"
        >
          Recording trip — coordinates will be stored until you stop
        </div>
      ) : null}

      <StateView
        state={state}
        loadingProps={{ className: 'p-6', rows: 8 }}
        emptyProps={{
          className: 'm-4',
          title: 'No live positions',
          description: 'Start tracking on an enrolled device to populate the map.',
        }}
        errorProps={{
          className: 'm-4',
          description: 'Map telemetry feed failed.',
          onRetry: () => setState('active'),
        }}
        partialProps={{
          className: 'absolute left-3 right-3 top-3 z-20',
          description: 'Showing last known fix. Carrier corroboration pending.',
        }}
      >
        {(state === 'active' || state === 'partial') && (
          <LazyMapView
            ref={mapRef}
            className="absolute inset-0"
            center={[lon, lat]}
            zoom={12}
            onReady={(map) => paintLiveLayer(map, lon, lat, accuracy)}
          />
        )}

        <div className="pointer-events-none absolute left-3 top-3 z-10 flex flex-col gap-2">
          <div className="pointer-events-auto rounded-geo border border-border bg-surface/90 px-3 py-2 text-xs shadow-float backdrop-blur">
            <p className="font-medium text-text">Live layer · {loc.mode}</p>
            <p className="text-text-muted">TTL ≤ 90s · volatile · browser foreground only</p>
            {loc.fix ? (
              <p className="geo-mono mt-1 text-accent">±{Math.round(loc.fix.accuracy)}m</p>
            ) : null}
            {loc.error ? <p className="mt-1 text-critical">{loc.error}</p> : null}
            {loc.permission === 'denied' ? (
              <p className="mt-1 text-warning">Permission denied — enable location for this site.</p>
            ) : null}
          </div>
        </div>

        <div className="pointer-events-none absolute bottom-28 left-3 right-3 z-10 flex flex-wrap justify-center gap-2 lg:bottom-6">
          <Button className="pointer-events-auto min-h-11 shadow-float" size="sm" onClick={loc.startLive}>
            Start live
          </Button>
          <Button
            className="pointer-events-auto min-h-11 shadow-float"
            variant="secondary"
            size="sm"
            onClick={loc.pause}
          >
            Pause
          </Button>
          <Button
            className="pointer-events-auto min-h-11 shadow-float"
            variant="secondary"
            size="sm"
            onClick={loc.startRecording}
          >
            Record trip
          </Button>
          <Button
            className="pointer-events-auto min-h-11 shadow-float"
            variant="danger"
            size="sm"
            onClick={loc.stop}
          >
            Stop
          </Button>
        </div>

        <div className="pointer-events-none absolute bottom-28 right-3 z-10 flex flex-col gap-2 lg:bottom-6">
          <Button
            className="pointer-events-auto shadow-float"
            variant="secondary"
            size="sm"
            onClick={() => setMapSheetOpen(true)}
          >
            Devices
          </Button>
          <Button
            className="pointer-events-auto shadow-float"
            variant="primary"
            size="sm"
            onClick={() => mapRef.current?.flyTo([lon, lat], 14)}
          >
            Recenter
          </Button>
        </div>

        <Sheet open={mapSheetOpen} onOpenChange={setMapSheetOpen}>
          <SheetContent side="bottom" className="lg:left-auto lg:right-0 lg:w-[24rem] lg:rounded-none">
            <SheetTitle>Tracked devices</SheetTitle>
            <SheetDescription>
              Browser agents cannot background-track like native apps. Use Android/iOS agents for that.
            </SheetDescription>
            <ul className="mt-4 space-y-2">
              {mockDevices.map((d) => (
                <li
                  key={d.id}
                  className="flex min-h-11 items-center justify-between rounded-geo border border-border bg-surface-elevated px-3 py-2 text-sm"
                >
                  <div>
                    <p className="font-medium text-text">{d.name}</p>
                    <p className="text-xs text-text-muted">
                      {d.status} · {d.lastSeen}
                    </p>
                  </div>
                  <span className="geo-mono text-xs text-accent">
                    {d.accuracyM ? `±${d.accuracyM}m` : '—'}
                  </span>
                </li>
              ))}
            </ul>
          </SheetContent>
        </Sheet>
      </StateView>

      <StateSwitcher value={state} onChange={setState} />
    </div>
  );
}
