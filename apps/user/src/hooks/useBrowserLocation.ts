import { useCallback, useEffect, useRef, useState } from 'react';
import {
  parseTelemetryAck,
  type ParsedTelemetryAck,
  type TelemetryAck,
} from '@geo/api-client';

export type BrowserFix = {
  latitude: number;
  longitude: number;
  accuracy: number;
  heading: number | null;
  speed: number | null;
  recordedAt: string;
};

export type TrackingMode = 'stopped' | 'live' | 'paused' | 'recording';

/**
 * Foreground browser geolocation agent.
 * Does not queue live-only points offline. Recording mode is explicit.
 * Parses dual-shape `telemetry.ack` / `telemetry.error` payloads (`kind: 'trip'|'live'`
 * and legacy `mode: 'durable'|'volatile'`) and surfaces `consent_denied` cleanly.
 */
export function useBrowserLocation() {
  const [mode, setMode] = useState<TrackingMode>('stopped');
  const [fix, setFix] = useState<BrowserFix | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [consentDenied, setConsentDenied] = useState(false);
  const [lastAck, setLastAck] = useState<ParsedTelemetryAck | null>(null);
  const [permission, setPermission] = useState<PermissionState | 'unknown'>('unknown');
  const watchRef = useRef<number | null>(null);
  const recordingRef = useRef(false);

  const clearWatch = useCallback(() => {
    if (watchRef.current !== null && 'geolocation' in navigator) {
      navigator.geolocation.clearWatch(watchRef.current);
      watchRef.current = null;
    }
  }, []);

  const onPosition = useCallback((pos: GeolocationPosition) => {
    setFix({
      latitude: pos.coords.latitude,
      longitude: pos.coords.longitude,
      accuracy: pos.coords.accuracy,
      heading: pos.coords.heading,
      speed: pos.coords.speed,
      recordedAt: new Date(pos.timestamp).toISOString(),
    });
    setError(null);
  }, []);

  const clearConsentDenied = useCallback(() => {
    setConsentDenied(false);
  }, []);

  const handleTelemetryAck = useCallback(
    (raw: string | TelemetryAck | unknown): ParsedTelemetryAck | null => {
      const parsed = parseTelemetryAck(raw);
      if (!parsed) return null;
      setLastAck(parsed);
      if (parsed.consentDenied) {
        clearWatch();
        recordingRef.current = false;
        setMode('stopped');
        setConsentDenied(true);
        setError(
          'Location consent is disabled. Enable live tracking or trip recording in Privacy settings.',
        );
      } else if (!parsed.accepted) {
        setError(parsed.message ?? parsed.errorCode ?? 'Telemetry frame rejected.');
      } else {
        setConsentDenied(false);
        setError(null);
      }
      return parsed;
    },
    [clearWatch],
  );

  const startLive = useCallback(() => {
    if (!('geolocation' in navigator)) {
      setError('Geolocation API unavailable in this browser.');
      return;
    }
    clearWatch();
    setConsentDenied(false);
    setError(null);
    recordingRef.current = false;
    setMode('live');
    watchRef.current = navigator.geolocation.watchPosition(
      onPosition,
      (err) => setError(err.message),
      { enableHighAccuracy: true, maximumAge: 5_000, timeout: 15_000 },
    );
  }, [clearWatch, onPosition]);

  const startRecording = useCallback(() => {
    setConsentDenied(false);
    setError(null);
    recordingRef.current = true;
    if (mode === 'stopped' || mode === 'paused') startLive();
    setMode('recording');
  }, [mode, startLive]);

  const pause = useCallback(() => {
    clearWatch();
    setMode('paused');
  }, [clearWatch]);

  const stop = useCallback(() => {
    clearWatch();
    recordingRef.current = false;
    setMode('stopped');
    setFix(null);
    setLastAck(null);
  }, [clearWatch]);

  useEffect(() => {
    let cancelled = false;
    if (navigator.permissions?.query) {
      navigator.permissions
        .query({ name: 'geolocation' as PermissionName })
        .then((status) => {
          if (!cancelled) setPermission(status.state);
          status.onchange = () => setPermission(status.state);
        })
        .catch(() => {
          if (!cancelled) setPermission('unknown');
        });
    }
    return () => {
      cancelled = true;
      clearWatch();
    };
  }, [clearWatch]);

  return {
    mode,
    fix,
    error,
    consentDenied,
    lastAck,
    ackKind: lastAck?.accepted ? lastAck.kind : null,
    permission,
    isRecording: mode === 'recording',
    startLive,
    startRecording,
    pause,
    stop,
    clearConsentDenied,
    handleTelemetryAck,
  };
}
