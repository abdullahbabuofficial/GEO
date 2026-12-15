import { useEffect, useMemo, useRef } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, deriveViewState } from '@geo/api-client';
import { APP_ROUTES } from '@geo/config';
import {
  Button,
  EmptyState,
  ErrorState,
  LoadingSkeleton,
  PartialBanner,
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
  StateSwitcher,
  type ViewState,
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

function readThemeColor(name: string, fallback: string): string {
  if (typeof document === 'undefined') return fallback;
  const value = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  return value || fallback;
}

function paintLiveLayer(
  map: Map,
  lon: number,
  lat: number,
  accuracyM: number,
  sourceId = 'accuracy',
  stale = false,
) {
  const accent = readThemeColor('--accent', '#38bdf8');
  const markerColor = stale
    ? readThemeColor('--text-muted', '#a4b3c7')
    : readThemeColor('--accent-2', '#14b8a6');
  const circle = accuracyCircle(lon, lat, accuracyM);
  const existing = map.getSource(sourceId) as { setData?: (d: unknown) => void } | undefined;
  if (existing?.setData) {
    existing.setData(circle);
    if (map.getLayer(`${sourceId}-fill`)) {
      map.setPaintProperty(`${sourceId}-fill`, 'fill-color', accent);
    }
    if (map.getLayer(`${sourceId}-line`)) {
      map.setPaintProperty(`${sourceId}-line`, 'line-color', accent);
    }
  } else if (!map.getSource(sourceId)) {
    map.addSource(sourceId, { type: 'geojson', data: circle });
    map.addLayer({
      id: `${sourceId}-fill`,
      type: 'fill',
      source: sourceId,
      paint: { 'fill-color': accent, 'fill-opacity': 0.15 },
    });
    map.addLayer({
      id: `${sourceId}-line`,
      type: 'line',
      source: sourceId,
      paint: { 'line-color': accent, 'line-width': 1.5 },
    });
    addMarker(map, [lon, lat], { color: markerColor });
  }
}

function MapLegend() {
  return (
    <ul
      aria-label="Map legend"
      className="pointer-events-none absolute bottom-3 left-3 z-10 flex max-w-[calc(100%-1.5rem)] flex-wrap gap-x-3 gap-y-1 rounded-geo border border-border bg-surface/95 px-3 py-2 text-xs text-text shadow-float"
    >
      <li className="flex items-center gap-1.5">
        <span className="h-2.5 w-2.5 shrink-0 rounded-full bg-accent-2" aria-hidden />
        Live
      </li>
      <li className="flex items-center gap-1.5">
        <span className="h-2.5 w-2.5 shrink-0 rounded-full bg-text-muted" aria-hidden />
        Stale
      </li>
      <li className="flex items-center gap-1.5">
        <span className="h-2.5 w-2.5 shrink-0 rounded-full border border-accent bg-accent/20" aria-hidden />
        Accuracy
      </li>
      <li className="flex items-center gap-1.5">
        <span className="h-2.5 w-3 shrink-0 rounded-sm border-2 border-accent" aria-hidden />
        Geofence
      </li>
    </ul>
  );
}

export function MapPage() {
  const { state: urlState, setState } = useViewState();
  const [params] = useSearchParams();
  const mapRef = useRef<MapViewHandle>(null);
  const { mapSheetOpen, setMapSheetOpen } = useUiStore();
  const loc = useBrowserLocation();
  const qc = useQueryClient();

  const liveQ = useQuery({
    queryKey: ['locations', 'live'],
    queryFn: () => api.locations.live(),
    refetchInterval: 10_000,
  });
  const devicesQ = useQuery({
    queryKey: ['devices'],
    queryFn: () => api.devices.list(),
  });

  const devices = devicesQ.data?.devices ?? [];
  const livePoints = liveQ.data?.points ?? [];
  const primaryDevice = devices.find((d) => d.status === 'active') ?? devices[0];

  const startMut = useMutation({
    mutationFn: (record: boolean) => {
      if (!primaryDevice) throw new Error('No enrolled device');
      return api.sessions.start({ device_id: primaryDevice.id, record });
    },
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['locations', 'live'] }),
  });
  const pauseMut = useMutation({
    mutationFn: () => {
      if (!primaryDevice) throw new Error('No enrolled device');
      return api.sessions.pause({ device_id: primaryDevice.id });
    },
  });
  const stopMut = useMutation({
    mutationFn: () => {
      if (!primaryDevice) throw new Error('No enrolled device');
      return api.sessions.stop({ device_id: primaryDevice.id });
    },
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['locations', 'live'] }),
  });

  const remote = livePoints[0];
  const emptyCenter: [number, number] = [0, 0];
  const lon = loc.fix?.longitude ?? remote?.longitude ?? emptyCenter[0];
  const lat = loc.fix?.latitude ?? remote?.latitude ?? emptyCenter[1];
  const hasAnyFix = Boolean(loc.fix || remote);

  const queryState = deriveViewState(
    [liveQ, devicesQ],
    liveQ.isSuccess && devicesQ.isSuccess && !hasAnyFix && devices.length === 0,
  ) as ViewState;

  const hasOverride = params.has('state');
  const showSwitcher = hasOverride || params.get('demo') === '1';
  const state = hasOverride ? urlState : queryState;
  const showCanvas = state === 'empty' || state === 'active' || state === 'partial';
  const recording = loc.isRecording || startMut.data?.recording === true;

  const paint = (map: Map) => {
    if (loc.fix) {
      paintLiveLayer(map, loc.fix.longitude, loc.fix.latitude, loc.fix.accuracy, 'this-device');
    }
    livePoints.forEach((p, i) => {
      paintLiveLayer(map, p.longitude, p.latitude, p.accuracy_m ?? 40, `live-${i}`, p.stale);
    });
  };

  useEffect(() => {
    const map = mapRef.current?.getMap?.();
    if (!map) return;
    if (loc.fix) {
      paintLiveLayer(map, loc.fix.longitude, loc.fix.latitude, loc.fix.accuracy, 'this-device');
      map.flyTo({
        center: [loc.fix.longitude, loc.fix.latitude],
        zoom: 13,
        essential: true,
      });
    }
    livePoints.forEach((p, i) => {
      paintLiveLayer(map, p.longitude, p.latitude, p.accuracy_m ?? 40, `live-${i}`, p.stale);
    });
  }, [loc.fix, livePoints]);

  const deviceRows = useMemo(() => {
    const byId = new globalThis.Map(livePoints.map((p) => [p.device_id, p]));
    return devices.map((d) => ({
      device: d,
      live: byId.get(d.id),
    }));
  }, [devices, livePoints]);

  const zoomBy = (delta: number) => {
    const map = mapRef.current?.getMap();
    if (!map) return;
    map.zoomTo(map.getZoom() + delta);
  };

  return (
    <div className="relative flex h-[calc(100dvh-3.5rem-4rem)] flex-col lg:h-full">
      {recording ? (
        <div
          className="shrink-0 bg-critical px-3 py-2 text-center text-xs font-medium text-bg"
          role="status"
          aria-live="polite"
        >
          Recording trip — coordinates will be stored until you stop
        </div>
      ) : null}

      {state === 'loading' ? <LoadingSkeleton className="p-6" rows={8} label="Loading map" /> : null}

      {state === 'error' ? (
        <ErrorState
          className="m-4"
          description="Map telemetry feed failed."
          onRetry={() => {
            void liveQ.refetch();
            void devicesQ.refetch();
          }}
        />
      ) : null}

      {showCanvas ? (
        <>
          <div className="relative z-[45] shrink-0 border-b border-border bg-surface/95 px-3 py-3 backdrop-blur">
            <div className="flex flex-col gap-3 lg:flex-row lg:items-end lg:justify-between">
              <div className="min-w-0 flex-1 space-y-2">
                {state === 'empty' ? (
                  <EmptyState
                    className="gap-1 p-3"
                    title="No live positions"
                    description="Start tracking on an enrolled device to populate the map."
                  />
                ) : null}
                {devices.length === 0 ? (
                  <Link
                    to={APP_ROUTES.enroll}
                    className="inline-flex min-h-11 items-center text-sm font-medium text-accent underline"
                  >
                    Enroll a device
                  </Link>
                ) : null}
                <div className="text-xs">
                  <p className="font-medium text-text">Live layer · {loc.mode}</p>
                  <p className="text-text-muted">TTL ≤ 90s · volatile · browser foreground only</p>
                  {loc.fix ? (
                    <p className="geo-mono mt-1 text-accent">
                      ±{Math.round(loc.fix.accuracy)}m (this device)
                    </p>
                  ) : null}
                  {remote ? (
                    <p className="geo-mono mt-1 text-accent-2">
                      API live · {livePoints.length} point{livePoints.length === 1 ? '' : 's'}
                    </p>
                  ) : null}
                  {loc.error ? <p className="mt-1 text-critical">{loc.error}</p> : null}
                  {loc.permission === 'denied' ? (
                    <p className="mt-1 text-warning">
                      Permission denied — enable location for this site.
                    </p>
                  ) : null}
                </div>
              </div>

              <div className="flex flex-col items-start gap-2 lg:items-end">
                <div role="group" aria-label="Tracking" className="flex flex-wrap gap-2">
                  <Button
                    className="min-h-11"
                    size="sm"
                    onClick={() => {
                      loc.startLive();
                      if (primaryDevice) startMut.mutate(false);
                    }}
                  >
                    Start live
                  </Button>
                  <Button
                    className="min-h-11"
                    variant="secondary"
                    size="sm"
                    onClick={() => {
                      loc.pause();
                      if (primaryDevice) pauseMut.mutate();
                    }}
                  >
                    Pause
                  </Button>
                  <Button
                    className="min-h-11"
                    variant="secondary"
                    size="sm"
                    onClick={() => {
                      loc.startRecording();
                      if (primaryDevice) startMut.mutate(true);
                    }}
                  >
                    Record trip
                  </Button>
                  <Button
                    className="min-h-11"
                    variant="danger"
                    size="sm"
                    onClick={() => {
                      loc.stop();
                      if (primaryDevice) stopMut.mutate();
                    }}
                  >
                    Stop
                  </Button>
                  <Button
                    className="min-h-11"
                    variant="secondary"
                    size="sm"
                    aria-expanded={mapSheetOpen}
                    aria-haspopup="dialog"
                    onClick={() => setMapSheetOpen(true)}
                  >
                    Devices
                  </Button>
                </div>
                <div role="group" aria-label="Map tools" className="flex flex-wrap gap-2">
                  <Button className="min-h-11" variant="secondary" size="sm" onClick={() => zoomBy(1)}>
                    Zoom in
                  </Button>
                  <Button className="min-h-11" variant="secondary" size="sm" onClick={() => zoomBy(-1)}>
                    Zoom out
                  </Button>
                  <Button
                    className="min-h-11"
                    variant="secondary"
                    size="sm"
                    onClick={() => mapRef.current?.flyTo([lon, lat], 14)}
                  >
                    Recenter
                  </Button>
                </div>
              </div>
            </div>
          </div>

          <div className="relative min-h-[12rem] flex-1">
            {state === 'partial' ? (
              <PartialBanner
                className="absolute left-3 right-3 top-3 z-20 lg:right-16"
                description="Showing browser and/or partial API fixes. Some feeds failed."
              />
            ) : null}
            <LazyMapView
              ref={mapRef}
              className="absolute inset-0"
              center={[lon, lat]}
              zoom={hasAnyFix ? 12 : 2}
              onReady={paint}
            />
            <MapLegend />
          </div>

          <Sheet open={mapSheetOpen} onOpenChange={setMapSheetOpen}>
            {/* Stay below the action dock so Start live is not covered. */}
            <SheetContent
              side="bottom"
              className="overflow-y-auto lg:left-auto lg:right-0 lg:w-[24rem] lg:rounded-none"
              style={{ maxHeight: 'min(18rem, calc(100dvh - 26rem))' }}
            >
              <SheetTitle>Tracked devices</SheetTitle>
              <SheetDescription>
                Browser agents cannot background-track like native apps. Use Android/iOS agents for that.
              </SheetDescription>
              <ul className="mt-4 space-y-2">
                {deviceRows.map(({ device: d, live }) => (
                  <li
                    key={d.id}
                    className="flex min-h-11 items-center justify-between rounded-geo border border-border bg-surface-elevated px-3 py-2 text-sm"
                  >
                    <div>
                      <p className="font-medium text-text">{d.label}</p>
                      <p className="text-xs text-text-muted">
                        {d.status}
                        {live ? ` · ${live.stale ? 'stale' : 'live'}` : ' · no live fix'}
                      </p>
                    </div>
                    <span className="geo-mono text-xs text-accent">
                      {live?.accuracy_m != null ? `±${Math.round(live.accuracy_m)}m` : '—'}
                    </span>
                  </li>
                ))}
                {deviceRows.length === 0 ? (
                  <li className="text-sm text-text-muted">No enrolled devices yet.</li>
                ) : null}
              </ul>
            </SheetContent>
          </Sheet>
        </>
      ) : null}

      {showSwitcher ? <StateSwitcher value={state} onChange={setState} /> : null}
    </div>
  );
}
