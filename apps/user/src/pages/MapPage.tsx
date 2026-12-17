import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { motion, useReducedMotion } from 'framer-motion';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  api,
  deriveViewState,
  extractConsentPurpose,
  isApiClientError,
  isConsentDenied,
  isServiceUnavailable,
} from '@geo/api-client';
import { APP_ROUTES } from '@geo/config';
import {
  Button,
  EmptyState,
  PartialBanner,
  Sheet,
  SheetContent,
  SheetDescription,
  SheetTitle,
  StateSwitcher,
  StateView,
  useDocumentTitle,
  useTheme,
  type ViewState,
} from '@geo/ui';
import { LazyMapView, type Map, type MapViewHandle } from '@geo/maps/view';
import { accuracyCircle } from '@geo/maps/accuracy';
import { addMarker, type Marker } from '@geo/maps/markers';

import { useViewState } from '../hooks/useViewState';
import { useBrowserLocation } from '../hooks/useBrowserLocation';
import { useLiveStream } from '../hooks/useLiveStream';
import { useUiStore } from '../store/uiStore';

interface MapThemePalette {
  accent: string;
  accent2: string;
  textMuted: string;
}

function readMapThemeColors(): MapThemePalette {
  if (typeof window === 'undefined' || typeof document === 'undefined') {
    return { accent: '', accent2: '', textMuted: '' };
  }
  const styles = getComputedStyle(document.documentElement);
  return {
    accent: styles.getPropertyValue('--accent').trim(),
    accent2: styles.getPropertyValue('--accent-2').trim(),
    textMuted: styles.getPropertyValue('--text-muted').trim(),
  };
}

interface MarkerEntry {
  marker: Marker;
  color: string;
  label: string;
}

function upsertLiveLayer(
  map: Map,
  markers: globalThis.Map<string, MarkerEntry>,
  key: string,
  lon: number,
  lat: number,
  accuracyM: number,
  stale: boolean,
  colors: MapThemePalette,
  label: string,
) {
  const sourceId = `accuracy-${key}`;
  const fillId = `${sourceId}-fill`;
  const lineId = `${sourceId}-line`;
  const circle = accuracyCircle(lon, lat, Math.max(1, accuracyM));
  const accentColor = colors.accent || 'currentColor';
  const markerColor = stale ? colors.textMuted || accentColor : colors.accent2 || accentColor;

  const existing = map.getSource(sourceId) as { setData?: (d: unknown) => void } | undefined;
  if (existing?.setData) {
    existing.setData(circle);
    if (map.getLayer(fillId)) {
      map.setPaintProperty(fillId, 'fill-color', accentColor);
    }
    if (map.getLayer(lineId)) {
      map.setPaintProperty(lineId, 'line-color', accentColor);
    }
  } else if (!map.getSource(sourceId)) {
    map.addSource(sourceId, { type: 'geojson', data: circle });
    map.addLayer({
      id: fillId,
      type: 'fill',
      source: sourceId,
      paint: { 'fill-color': accentColor, 'fill-opacity': 0.15 },
    });
    map.addLayer({
      id: lineId,
      type: 'line',
      source: sourceId,
      paint: { 'line-color': accentColor, 'line-width': 1.5 },
    });
  }

  const existingMarker = markers.get(key);
  if (existingMarker && existingMarker.color === markerColor) {
    existingMarker.marker.setLngLat([lon, lat]);
    if (existingMarker.label !== label) {
      existingMarker.marker.getElement?.()?.setAttribute('aria-label', label);
      existingMarker.label = label;
    }
  } else {
    existingMarker?.marker.remove();
    const marker = addMarker(map, [lon, lat], { color: markerColor, label });
    markers.set(key, { marker, color: markerColor, label });
  }
}

function removeLiveLayer(
  map: Map,
  markers: globalThis.Map<string, MarkerEntry>,
  key: string,
) {
  const existingMarker = markers.get(key);
  if (existingMarker) {
    existingMarker.marker.remove();
    markers.delete(key);
  }
  const sourceId = `accuracy-${key}`;
  const fillId = `${sourceId}-fill`;
  const lineId = `${sourceId}-line`;
  if (map.getLayer(fillId)) map.removeLayer(fillId);
  if (map.getLayer(lineId)) map.removeLayer(lineId);
  if (map.getSource(sourceId)) map.removeSource(sourceId);
}

function triggerMarkerPulse(marker: Marker | undefined, suppressMotion: boolean) {
  if (!marker || suppressMotion) return;
  if (
    typeof window !== 'undefined' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  ) {
    return;
  }
  const el = marker.getElement?.();
  if (!el) return;
  el.classList.remove('geo-live-marker-pulse');
  // Force reflow so a subsequent live.update retriggers the single-shot pulse cleanly.
  void el.offsetWidth;
  el.classList.add('geo-live-marker-pulse');
}

type SessionFeedback =
  | { kind: 'consent_denied'; purpose: string }
  | { kind: 'service_unavailable'; message: string }
  | { kind: 'error'; message: string };

export function MapPage() {
  useDocumentTitle('Live map');
  const { state: urlState, setState } = useViewState();
  const [params] = useSearchParams();
  const { resolved: resolvedTheme, reducedMotion } = useTheme();
  const framerReduced = useReducedMotion();
  const suppressMotion = reducedMotion || Boolean(framerReduced);

  const mapRef = useRef<MapViewHandle>(null);
  const markersRef = useRef<globalThis.Map<string, MarkerEntry>>(new globalThis.Map());
  const { mapSheetOpen, setMapSheetOpen } = useUiStore();
  const loc = useBrowserLocation();
  const liveStream = useLiveStream(true);
  const qc = useQueryClient();
  const [sessionFeedback, setSessionFeedback] = useState<SessionFeedback | null>(null);
  const [mapReadyTick, setMapReadyTick] = useState(0);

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
    onSuccess: () => {
      setSessionFeedback(null);
      void qc.invalidateQueries({ queryKey: ['locations', 'live'] });
      void qc.invalidateQueries({ queryKey: ['trips'] });
    },
    onError: (err, record) => {
      loc.stop();
      if (isConsentDenied(err)) {
        setSessionFeedback({
          kind: 'consent_denied',
          purpose: extractConsentPurpose(err) ?? (record ? 'trip_recording' : 'live_tracking'),
        });
        return;
      }
      if (isServiceUnavailable(err)) {
        setSessionFeedback({
          kind: 'service_unavailable',
          message: 'Service unavailable. Try again shortly.',
        });
        return;
      }
      setSessionFeedback({
        kind: 'error',
        message: isApiClientError(err) ? err.message : 'Could not start tracking session.',
      });
    },
  });

  const pauseMut = useMutation({
    mutationFn: () => {
      if (!primaryDevice) throw new Error('No enrolled device');
      return api.sessions.pause({ device_id: primaryDevice.id });
    },
    onSuccess: () => {
      startMut.reset();
    },
    onError: (err) => {
      setSessionFeedback({
        kind: isServiceUnavailable(err) ? 'service_unavailable' : 'error',
        message: isServiceUnavailable(err)
          ? 'Service unavailable. Try again shortly.'
          : isApiClientError(err)
            ? err.message
            : 'Could not pause tracking session.',
      });
    },
  });

  const stopMut = useMutation({
    mutationFn: () => {
      if (!primaryDevice) throw new Error('No enrolled device');
      return api.sessions.stop({ device_id: primaryDevice.id });
    },
    onSuccess: () => {
      startMut.reset();
      setSessionFeedback(null);
      void qc.invalidateQueries({ queryKey: ['locations', 'live'] });
      void qc.invalidateQueries({ queryKey: ['trips'] });
    },
    onError: (err) => {
      setSessionFeedback({
        kind: isServiceUnavailable(err) ? 'service_unavailable' : 'error',
        message: isServiceUnavailable(err)
          ? 'Service unavailable. Try again shortly.'
          : isApiClientError(err)
            ? err.message
            : 'Could not stop tracking session.',
      });
    },
  });

  const remote = livePoints[0];
  const emptyCenter: [number, number] = [0, 0];
  const lon = loc.fix?.longitude ?? remote?.longitude ?? emptyCenter[0];
  const lat = loc.fix?.latitude ?? remote?.latitude ?? emptyCenter[1];
  const hasAnyFix = Boolean(loc.fix || remote);

  // Classify consent_denied before deriveViewState turns it into a generic error state (UXP-09).
  const liveQueryConsentDenied = liveQ.isError && isConsentDenied(liveQ.error);
  const liveQueryForState = liveQueryConsentDenied
    ? { ...liveQ, isError: false, isSuccess: true }
    : liveQ;

  const queryState = deriveViewState(
    [liveQueryForState, devicesQ],
    !liveQ.isPending &&
      !devicesQ.isPending &&
      !hasAnyFix &&
      (devices.length === 0 || liveQueryConsentDenied),
  ) as ViewState;

  const showSwitcher = params.has('state') || params.get('demo') === '1';
  const state = params.has('state') ? urlState : queryState;
  const recording = loc.isRecording || startMut.data?.recording === true;
  const showConsentBanner =
    sessionFeedback?.kind === 'consent_denied' || loc.consentDenied || liveQueryConsentDenied;
  const requiredPurpose =
    sessionFeedback?.kind === 'consent_denied'
      ? sessionFeedback.purpose
      : liveQueryConsentDenied
        ? (extractConsentPurpose(liveQ.error) ?? 'live_tracking')
        : 'live_tracking';

  const syncMapLayers = useCallback(
    (map: Map) => {
      const colors = readMapThemeColors();
      const activeKeys = new Set<string>();
      const deviceNameById = new globalThis.Map(devices.map((d) => [d.id, d.label]));

      if (loc.fix) {
        activeKeys.add('this-device');
        upsertLiveLayer(
          map,
          markersRef.current,
          'this-device',
          loc.fix.longitude,
          loc.fix.latitude,
          loc.fix.accuracy,
          false,
          colors,
          'Live location marker for this browser',
        );
      }

      for (const point of livePoints) {
        const key = `device-${point.device_id}`;
        activeKeys.add(key);
        const deviceName =
          deviceNameById.get(point.device_id) ?? `device ${point.device_id.slice(0, 8)}`;
        upsertLiveLayer(
          map,
          markersRef.current,
          key,
          point.longitude,
          point.latitude,
          point.accuracy_m ?? 40,
          point.stale,
          colors,
          `${point.stale ? 'Stale' : 'Live'} location marker for ${deviceName}`,
        );
      }

      for (const key of Array.from(markersRef.current.keys())) {
        if (!activeKeys.has(key)) {
          removeLiveLayer(map, markersRef.current, key);
        }
      }
    },
    [loc.fix, livePoints, devices],
  );

  useEffect(() => {
    const map = mapRef.current?.getMap?.();
    if (!map) return;
    if (!map.isStyleLoaded?.()) return;
    syncMapLayers(map);
  }, [syncMapLayers, resolvedTheme, mapReadyTick]);

  useEffect(() => {
    const map = mapRef.current?.getMap?.();
    if (!map || !loc.fix) return;
    map.flyTo({
      center: [loc.fix.longitude, loc.fix.latitude],
      zoom: 13,
      essential: true,
    });
  }, [loc.fix]);

  useEffect(() => {
    const map = mapRef.current?.getMap?.();
    if (!map || loc.fix || !hasAnyFix) return;
    const center = map.getCenter();
    const stillAtEmptyView =
      map.getZoom() <= 2.5 && Math.abs(center.lng) < 0.01 && Math.abs(center.lat) < 0.01;
    if (!stillAtEmptyView) return;
    map.flyTo({
      center: [lon, lat],
      zoom: 13,
      essential: true,
    });
  }, [hasAnyFix, lon, lat, loc.fix, mapReadyTick]);

  // UXP-10: single subtle marker opacity pulse on live.update arrival (suppressed under reduced motion).
  useEffect(() => {
    if (!liveStream.lastLiveUpdate) return;
    const entry = markersRef.current.get(`device-${liveStream.lastLiveUpdate.deviceId}`);
    triggerMarkerPulse(entry?.marker, suppressMotion);
  }, [liveStream.lastLiveUpdate, suppressMotion]);

  // Clean up marker references when map view unmounts (loading/error states).
  useEffect(() => {
    if (state !== 'active' && state !== 'partial' && state !== 'empty') {
      for (const { marker } of markersRef.current.values()) {
        marker.remove();
      }
      markersRef.current.clear();
    }
  }, [state]);

  const deviceRows = useMemo(() => {
    const byId = new globalThis.Map(livePoints.map((p) => [p.device_id, p]));
    return devices.map((d) => ({
      device: d,
      live: byId.get(d.id),
    }));
  }, [devices, livePoints]);

  const wsLabel =
    liveStream.status === 'connected'
      ? 'stream connected'
      : liveStream.status === 'connecting'
        ? 'stream connecting…'
        : 'stream reconnecting';

  const ttlDisplay = liveStream.serverTtlSeconds ?? 90;

  return (
    <div className="relative flex h-[calc(100dvh-3.5rem-4rem)] flex-col lg:h-full">
      {recording ? (
        <div
          className="shrink-0 bg-critical px-3 py-2 text-center text-xs font-medium text-on-accent"
          role="status"
          aria-live="polite"
        >
          Recording trip — coordinates will be stored until you stop
        </div>
      ) : null}

      {/* Docked tracking action bar — always visible (empty, error, consent-denied, active, partial) and never obscured by the Devices sheet */}
      <div className="z-20 shrink-0 border-b border-border bg-surface/95 px-3 py-2 backdrop-blur lg:pr-[23rem]">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="min-w-0">
            <div className="flex flex-wrap items-baseline gap-2">
              <h1 className="text-base font-semibold tracking-tight text-text">Live map</h1>
              <span className="text-xs text-text-muted">
                {loc.mode} ·{' '}
                <span
                  className={
                    liveStream.status === 'connected' ? 'text-success' : 'text-warning'
                  }
                >
                  {wsLabel}
                </span>
              </span>
            </div>
            <p className="text-xs text-text-muted">
              TTL ≤ {ttlDisplay}s · volatile · browser foreground only
              {loc.fix ? ` · ±${Math.round(loc.fix.accuracy)}m` : ''}
              {remote
                ? ` · ${livePoints.length} live point${livePoints.length === 1 ? '' : 's'}`
                : ''}
            </p>
          </div>

          <div
            className="flex flex-wrap items-center gap-2"
            role="toolbar"
            aria-label="Tracking controls"
          >
            <Button
              className="min-h-11"
              size="sm"
              disabled={startMut.isPending}
              onClick={() => {
                setSessionFeedback(null);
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
              disabled={pauseMut.isPending}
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
              disabled={startMut.isPending}
              onClick={() => {
                setSessionFeedback(null);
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
              disabled={stopMut.isPending}
              onClick={() => {
                loc.stop();
                if (primaryDevice) stopMut.mutate();
              }}
            >
              Stop
            </Button>
            {devices.length === 0 ? (
              <Button asChild variant="outline" size="sm" className="min-h-11">
                <Link to={APP_ROUTES.enroll}>Enroll a device</Link>
              </Button>
            ) : null}
            <Button
              className="min-h-11"
              variant="secondary"
              size="sm"
              aria-expanded={mapSheetOpen}
              onClick={() => setMapSheetOpen(!mapSheetOpen)}
            >
              Devices
            </Button>
          </div>
        </div>

        {loc.ackKind ? (
          <p className="geo-mono mt-1 text-xs text-text-muted">
            Last ack: {loc.ackKind === 'trip' ? 'trip (durable)' : loc.ackKind}
          </p>
        ) : null}
        {loc.error && !showConsentBanner ? (
          <p role="alert" aria-live="assertive" className="mt-1 text-xs text-critical">
            {loc.error}
          </p>
        ) : null}
        {loc.permission === 'denied' ? (
          <p role="status" aria-live="polite" className="mt-1 text-xs text-warning">
            Permission denied — enable location for this site.
          </p>
        ) : null}

        {showConsentBanner ? (
          <div
            role="alert"
            aria-live="assertive"
            className="mt-2 rounded-geo border border-warning/50 bg-bg/95 px-3 py-3 text-xs"
          >
            <p className="font-semibold text-warning">
              Consent required ({requiredPurpose})
            </p>
            <p className="mt-1 text-text">
              {requiredPurpose === 'trip_recording'
                ? 'Trip recording is disabled. Enable trip_recording (and live_tracking) in Privacy settings before recording.'
                : `Consent for ${requiredPurpose} is turned off. Enable ${requiredPurpose} in Privacy settings to continue.`}
            </p>
            <div className="mt-2 flex flex-wrap items-center gap-2">
              <Button asChild size="sm" variant="secondary" className="min-h-11">
                <Link to={APP_ROUTES.privacy}>Open Privacy settings</Link>
              </Button>
              <Button
                size="sm"
                variant="ghost"
                className="min-h-11"
                onClick={() => {
                  setSessionFeedback(null);
                  loc.clearConsentDenied();
                }}
              >
                Dismiss
              </Button>
            </div>
          </div>
        ) : sessionFeedback ? (
          <div
            role="alert"
            aria-live="assertive"
            className="mt-2 flex items-center justify-between gap-2 rounded-geo border border-critical/50 bg-bg/95 px-3 py-2 text-xs text-critical"
          >
            <p>{sessionFeedback.message}</p>
            <button
              type="button"
              onClick={() => setSessionFeedback(null)}
              className="min-h-11 min-w-11 shrink-0 rounded-geo text-text-muted hover:text-text"
              aria-label="Dismiss error"
            >
              ×
            </button>
          </div>
        ) : null}

        {liveStream.recentAlert ? (
          <motion.div
            key={liveStream.recentAlert.alert_id}
            initial={suppressMotion ? false : { opacity: 0, y: -6 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.25 }}
            role="status"
            aria-live="polite"
            className={
              liveStream.recentAlert.severity === 'critical'
                ? 'mt-2 rounded-geo border border-critical/50 bg-bg/95 px-3 py-2.5 text-xs'
                : 'mt-2 rounded-geo border border-accent/40 bg-bg/95 px-3 py-2.5 text-xs'
            }
          >
            <div className="flex items-start justify-between gap-2">
              <div>
                <p className="font-semibold text-text">
                  {liveStream.recentAlert.title ??
                    (liveStream.recentAlert.geofence_name
                      ? `Alert: ${liveStream.recentAlert.geofence_name}`
                      : `Alert (${liveStream.recentAlert.kind})`)}
                </p>
                <p className="mt-0.5 text-text-muted">
                  {liveStream.recentAlert.kind} · {liveStream.recentAlert.severity}
                  {liveStream.recentAlert.geofence_name
                    ? ` · ${liveStream.recentAlert.geofence_name}`
                    : ''}
                </p>
                <Link
                  to={APP_ROUTES.alerts}
                  className="mt-1 inline-flex min-h-11 items-center text-accent underline-offset-2 hover:underline"
                >
                  View alerts
                </Link>
              </div>
              <Button
                size="sm"
                variant="ghost"
                className="min-h-11 min-w-11 px-2"
                onClick={liveStream.dismissAlert}
                aria-label="Dismiss alert notification"
              >
                ×
              </Button>
            </div>
          </motion.div>
        ) : null}
      </div>

      {/* Main map canvas & five-state region. The basemap stays mounted in the
          empty state so keyboard map tools and the canvas remain available. */}
      <div className="relative min-h-0 flex-1 overflow-hidden">
        {(state === 'active' || state === 'partial' || state === 'empty') && (
          <LazyMapView
            ref={mapRef}
            className="absolute inset-0"
            center={[lon, lat]}
            zoom={hasAnyFix ? 12 : 2}
            onReady={(map) => {
              syncMapLayers(map);
              setMapReadyTick((t) => t + 1);
            }}
          />
        )}
        {state === 'loading' || state === 'error' ? (
          <StateView
            state={state}
            loadingProps={{ className: 'p-6', rows: 8 }}
            errorProps={{
              className: 'm-4',
              description: isServiceUnavailable(liveQ.error)
                ? 'Service unavailable. Try again shortly.'
                : 'Map telemetry feed failed.',
              onRetry: () => {
                void liveQ.refetch();
                void devicesQ.refetch();
              },
            }}
          >
            {null}
          </StateView>
        ) : null}
        {state === 'empty' ? (
          <EmptyState
            className="pointer-events-none absolute left-4 right-4 top-4 z-10 max-w-2xl"
            title="No live positions"
            description="Start live tracking above or enroll a device to see live positions on the map."
          />
        ) : null}
        {state === 'partial' ? (
          <PartialBanner
            className="absolute left-3 right-3 top-3 z-20"
            description="Showing browser and/or partial API fixes. Some feeds failed."
          />
        ) : null}

        {/* Bottom-start contrast-safe Map Legend */}
        <aside
          aria-label="Map legend"
          className="pointer-events-auto absolute bottom-3 left-3 z-10 max-w-[calc(100%-8.5rem)] rounded-geo border border-border bg-surface/95 px-3 py-2 text-xs text-text shadow-float backdrop-blur"
        >
          <ul className="flex flex-wrap items-center gap-x-3 gap-y-1.5">
            <li className="flex items-center gap-1.5">
              <span
                className="inline-block h-2.5 w-2.5 shrink-0 rounded-full"
                style={{ backgroundColor: 'var(--accent-2)' }}
                aria-hidden
              />
              <span>Live</span>
            </li>
            <li className="flex items-center gap-1.5">
              <span
                className="inline-block h-2.5 w-2.5 shrink-0 rounded-full"
                style={{ backgroundColor: 'var(--text-muted)' }}
                aria-hidden
              />
              <span>Stale</span>
            </li>
            <li className="flex items-center gap-1.5">
              <span
                className="inline-block h-3 w-3 shrink-0 rounded-full border"
                style={{
                  borderColor: 'var(--accent)',
                  backgroundColor: 'color-mix(in srgb, var(--accent) 20%, transparent)',
                }}
                aria-hidden
              />
              <span>Accuracy</span>
            </li>
            <li className="flex items-center gap-1.5">
              <span
                className="inline-block h-3 w-3 shrink-0 rounded-sm border-2"
                style={{ borderColor: 'var(--accent)' }}
                aria-hidden
              />
              <span>Geofence</span>
            </li>
          </ul>
        </aside>

        {/* Named keyboard-accessible map controls in tab order */}
        <div
          role="group"
          aria-label="Map controls"
          className={
            mapSheetOpen
              ? 'pointer-events-none absolute bottom-3 right-3 z-10 flex flex-col gap-2 lg:right-[23rem]'
              : 'pointer-events-none absolute bottom-3 right-3 z-10 flex flex-col gap-2'
          }
        >
          <Button
            className="pointer-events-auto min-h-11 shadow-float"
            variant="secondary"
            size="sm"
            onClick={() => mapRef.current?.getMap?.()?.zoomIn()}
          >
            Zoom in
          </Button>
          <Button
            className="pointer-events-auto min-h-11 shadow-float"
            variant="secondary"
            size="sm"
            onClick={() => mapRef.current?.getMap?.()?.zoomOut()}
          >
            Zoom out
          </Button>
          <Button
            className="pointer-events-auto min-h-11 shadow-float"
            variant="primary"
            size="sm"
            onClick={() => {
              const map = mapRef.current?.getMap?.();
              const targetZoom = hasAnyFix ? 14 : 2;
              if (map) {
                map.flyTo({ center: [lon, lat], zoom: targetZoom, essential: true });
              } else {
                mapRef.current?.flyTo([lon, lat], targetZoom);
              }
            }}
          >
            Recenter
          </Button>
        </div>
      </div>

      {/* Non-modal Devices sheet: visible Close button + Escape dismissal, never overlaps tracking controls */}
      <Sheet modal={false} open={mapSheetOpen} onOpenChange={setMapSheetOpen}>
        <SheetContent
          side="bottom"
          className="max-h-[42dvh] lg:inset-y-0 lg:left-auto lg:right-0 lg:top-0 lg:max-h-none lg:w-[22rem] lg:rounded-none lg:border-l lg:border-t-0"
        >
          <SheetTitle>Tracked devices</SheetTitle>
          <SheetDescription>
            Browser agents cannot background-track like native apps. Use Android/iOS agents for
            that.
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
              <li className="space-y-2 text-sm text-text-muted">
                <p>No enrolled devices yet.</p>
                <Button asChild size="sm" variant="secondary" className="min-h-11">
                  <Link to={APP_ROUTES.enroll}>Enroll a device</Link>
                </Button>
              </li>
            ) : null}
          </ul>
        </SheetContent>
      </Sheet>

      {showSwitcher ? <StateSwitcher value={state} onChange={setState} /> : null}
    </div>
  );
}
