import { useEffect, useMemo, useRef } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api, deriveViewState, isSimulatedLivePoint } from '@geo/api-client';
import {
  Button,
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
  StateSwitcher,
  StateView,
  type ViewState,
} from '@geo/ui';
import {
  LazyMapView,
  accuracyCircle,
  addMarker,
  type Map,
  type MapViewHandle,
} from '@geo/maps';
import { useSearchParams } from 'react-router-dom';

import { useViewState } from '../hooks/useViewState';
import { useBrowserLocation } from '../hooks/useBrowserLocation';
import { useUiStore } from '../store/uiStore';

function paintLiveLayer(map: Map, lon: number, lat: number, accuracyM: number, sourceId = 'accuracy') {
  const circle = accuracyCircle(lon, lat, accuracyM);
  const existing = map.getSource(sourceId) as { setData?: (d: unknown) => void } | undefined;
  if (existing?.setData) {
    existing.setData(circle);
  } else if (!map.getSource(sourceId)) {
    map.addSource(sourceId, { type: 'geojson', data: circle });
    map.addLayer({
      id: `${sourceId}-fill`,
      type: 'fill',
      source: sourceId,
      paint: { 'fill-color': '#38BDF8', 'fill-opacity': 0.15 },
    });
    map.addLayer({
      id: `${sourceId}-line`,
      type: 'line',
      source: sourceId,
      paint: { 'line-color': '#38BDF8', 'line-width': 1.5 },
    });
    addMarker(map, [lon, lat], { color: '#14B8A6' });
  }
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
  const simulatedLive = livePoints.some((p) => isSimulatedLivePoint(p));
  const lon = loc.fix?.longitude ?? remote?.longitude ?? 0;
  const lat = loc.fix?.latitude ?? remote?.latitude ?? 20;
  const accuracy = loc.fix?.accuracy ?? remote?.accuracy_m ?? 50;
  const hasAnyFix = Boolean(loc.fix || remote);

  const queryState = deriveViewState(
    [liveQ, devicesQ],
    liveQ.isSuccess && devicesQ.isSuccess && !hasAnyFix && devices.length === 0,
  ) as ViewState;

  const state = params.has('state') ? urlState : queryState;
  const recording =
    loc.isRecording || startMut.data?.recording === true;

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
      paintLiveLayer(map, p.longitude, p.latitude, p.accuracy_m ?? 40, `live-${i}`);
    });
  }, [loc.fix, livePoints]);

  const deviceRows = useMemo(() => {
    const byId = new globalThis.Map(livePoints.map((p) => [p.device_id, p]));
    return devices.map((d) => ({
      device: d,
      live: byId.get(d.id),
    }));
  }, [devices, livePoints]);

  return (
    <div className="relative h-[calc(100dvh-3.5rem-4rem)] lg:h-full">
      {recording ? (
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
          onRetry: () => {
            void liveQ.refetch();
            void devicesQ.refetch();
          },
        }}
        partialProps={{
          className: 'absolute left-3 right-3 top-3 z-20',
          description: 'Showing browser and/or partial API fixes. Some feeds failed.',
        }}
      >
        {(state === 'active' || state === 'partial') && (
          <LazyMapView
            ref={mapRef}
            className="absolute inset-0"
            center={[lon, lat]}
            zoom={hasAnyFix ? 12 : 2}
            onReady={(map) => {
              if (loc.fix) {
                paintLiveLayer(
                  map,
                  loc.fix.longitude,
                  loc.fix.latitude,
                  loc.fix.accuracy,
                  'this-device',
                );
              }
              livePoints.forEach((p, i) => {
                paintLiveLayer(map, p.longitude, p.latitude, p.accuracy_m ?? 40, `live-${i}`);
              });
            }}
          />
        )}

        <div className="pointer-events-none absolute left-3 top-3 z-10 flex flex-col gap-2">
          <div className="pointer-events-auto rounded-geo border border-border bg-surface/90 px-3 py-2 text-xs shadow-float backdrop-blur">
            <p className="font-medium text-text">Live layer · {loc.mode}</p>
            <p className="text-text-muted">TTL ≤ 90s · volatile · browser foreground only</p>
            {simulatedLive ? (
              <p className="mt-1 font-medium text-warning" data-testid="simulated-badge">
                Simulated
              </p>
            ) : null}
            {loc.fix ? (
              <p className="geo-mono mt-1 text-accent">±{Math.round(loc.fix.accuracy)}m (this device)</p>
            ) : null}
            {remote ? (
              <p className="geo-mono mt-1 text-accent-2">
                API live · {livePoints.length} point{livePoints.length === 1 ? '' : 's'}
              </p>
            ) : null}
            {loc.error ? <p className="mt-1 text-critical">{loc.error}</p> : null}
            {loc.permission === 'denied' ? (
              <p className="mt-1 text-warning">Permission denied — enable location for this site.</p>
            ) : null}
          </div>
        </div>

        <div className="pointer-events-none absolute bottom-28 left-3 right-3 z-10 flex flex-wrap justify-center gap-2 lg:bottom-6">
          <Button
            className="pointer-events-auto min-h-11 shadow-float"
            size="sm"
            onClick={() => {
              loc.startLive();
              if (primaryDevice) startMut.mutate(false);
            }}
          >
            Start live
          </Button>
          <Button
            className="pointer-events-auto min-h-11 shadow-float"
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
            className="pointer-events-auto min-h-11 shadow-float"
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
            className="pointer-events-auto min-h-11 shadow-float"
            variant="danger"
            size="sm"
            onClick={() => {
              loc.stop();
              if (primaryDevice) stopMut.mutate();
            }}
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
      </StateView>

      <StateSwitcher value={state} onChange={setState} />
    </div>
  );
}
