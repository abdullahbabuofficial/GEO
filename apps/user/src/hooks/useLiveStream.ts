import { useCallback, useEffect, useRef, useState } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import {
  connectLiveSocket,
  extractLiveCoordinates,
  type Alert,
  type AlertEvent,
  type AlertKind,
  type AlertSeverity,
  type LiveLocationPoint,
  type LiveLocationResponse,
  type LiveSocketStatus,
  type LiveUpdateEvent,
} from '@geo/api-client';
import { useToast } from '@geo/ui';

export interface LiveUpdatePulse {
  deviceId: string;
  seq: number;
}

export interface LiveStreamState {
  status: LiveSocketStatus;
  serverTtlSeconds: number | null;
  recentAlert: AlertEvent | null;
  lastLiveUpdate: LiveUpdatePulse | null;
  dismissAlert: () => void;
}

function applyLiveUpdate(
  prev: LiveLocationResponse | undefined,
  evt: LiveUpdateEvent,
  ttlSeconds: number,
): LiveLocationResponse {
  const nowIso = evt.server_time ?? evt.updated_at ?? new Date().toISOString();
  const points = prev?.points ? [...prev.points] : [];
  const idx = points.findIndex((p) => p.device_id === evt.device_id);

  if (evt.event === 'clear') {
    if (idx >= 0) points.splice(idx, 1);
    return { generated_at: nowIso, points };
  }

  if (evt.event === 'stale') {
    if (idx >= 0) {
      points[idx] = { ...points[idx], stale: true };
    }
    return { generated_at: nowIso, points };
  }

  const coords = extractLiveCoordinates(evt);
  if (!coords) {
    return prev ?? { generated_at: nowIso, points };
  }

  const fallbackExpiry = new Date(Date.now() + Math.min(ttlSeconds, 90) * 1000).toISOString();
  const nextPoint: LiveLocationPoint = {
    device_id: evt.device_id,
    latitude: coords.latitude,
    longitude: coords.longitude,
    recorded_at: evt.recorded_at ?? evt.observed_at ?? nowIso,
    received_at: nowIso,
    accuracy_m: evt.accuracy_m,
    speed_mps: evt.speed_mps,
    heading_deg: evt.heading_deg,
    altitude_m: evt.altitude_m,
    stale: Boolean(evt.stale),
    expires_at: evt.expires_at ?? fallbackExpiry,
  };

  if (idx >= 0) {
    points[idx] = nextPoint;
  } else {
    points.push(nextPoint);
  }

  return { generated_at: nowIso, points };
}

function formatAlertSummary(evt: AlertEvent): string {
  if (evt.title) return evt.title;
  const place = evt.geofence_name ? ` (${evt.geofence_name})` : '';
  switch (evt.kind) {
    case 'geofence_enter':
      return `Entered geofence${place}`;
    case 'geofence_exit':
      return `Exited geofence${place}`;
    case 'trust':
      return 'Location confidence advisory update';
    default:
      return `System alert${place}`;
  }
}

function normalizeAlertKind(kind: string): AlertKind {
  if (
    kind === 'geofence_enter' ||
    kind === 'geofence_exit' ||
    kind === 'trust' ||
    kind === 'system'
  ) {
    return kind;
  }
  return 'system';
}

function normalizeAlertSeverity(severity: string): AlertSeverity {
  if (severity === 'info' || severity === 'warning' || severity === 'critical') {
    return severity;
  }
  return 'info';
}

function alertEventToAlert(evt: AlertEvent): Alert {
  const kind = normalizeAlertKind(evt.kind);
  const severity = normalizeAlertSeverity(evt.severity);
  const createdAt = evt.created_at ?? evt.server_time ?? new Date().toISOString();
  const title = formatAlertSummary(evt);
  const body = evt.geofence_name
    ? `Place: ${evt.geofence_name}`
    : kind === 'trust'
      ? 'Location confidence advisory update'
      : 'Live alert event';

  return {
    id: evt.alert_id,
    owner_id: '',
    device_id: evt.device_id,
    geofence_id: evt.geofence_id,
    kind,
    severity,
    title,
    body,
    created_at: createdAt,
  };
}

function mergeAlertIntoCache(
  prev: { alerts: Alert[] } | undefined,
  evt: AlertEvent,
): { alerts: Alert[] } {
  const incoming = alertEventToAlert(evt);
  const current = prev?.alerts ? [...prev.alerts] : [];
  const existingIdx = current.findIndex((item) => item.id === incoming.id);
  if (existingIdx >= 0) {
    current[existingIdx] = {
      ...current[existingIdx],
      ...incoming,
    };
    return { alerts: current };
  }
  return { alerts: [incoming, ...current] };
}

/**
 * Subscribe to same-origin `/ws/v1/live` using browser session cookies.
 * Handles `live.hello`, `live.update` (both latitude/longitude and legacy lat/lon),
 * and `alert.event` (merges directly into `['alerts']` cache + toast + live banner),
 * while safely ignoring unknown message types. Live coordinates stay strictly in memory.
 */
export function useLiveStream(enabled = true): LiveStreamState {
  const qc = useQueryClient();
  const toast = useToast();
  const toastRef = useRef(toast);
  toastRef.current = toast;

  const [status, setStatus] = useState<LiveSocketStatus>('disconnected');
  const [serverTtlSeconds, setServerTtlSeconds] = useState<number | null>(null);
  const ttlRef = useRef<number>(90);
  const pulseSeqRef = useRef<number>(0);
  const [recentAlert, setRecentAlert] = useState<AlertEvent | null>(null);
  const [lastLiveUpdate, setLastLiveUpdate] = useState<LiveUpdatePulse | null>(null);

  const dismissAlert = useCallback(() => {
    setRecentAlert(null);
  }, []);

  useEffect(() => {
    if (!enabled) {
      setStatus('disconnected');
      return;
    }

    const disconnect = connectLiveSocket({
      onStatusChange: (next) => {
        setStatus(next);
      },
      onHello: (hello) => {
        const clamped = Math.min(Math.max(1, hello.ttl_seconds || 90), 90);
        ttlRef.current = clamped;
        setServerTtlSeconds(clamped);
      },
      onLiveUpdate: (evt) => {
        qc.setQueryData<LiveLocationResponse>(['locations', 'live'], (prev) =>
          applyLiveUpdate(prev, evt, ttlRef.current),
        );
        if (evt.event !== 'clear') {
          pulseSeqRef.current += 1;
          setLastLiveUpdate({ deviceId: evt.device_id, seq: pulseSeqRef.current });
        }
      },
      onAlert: (evt) => {
        setRecentAlert(evt);
        qc.setQueryData<{ alerts: Alert[] }>(['alerts'], (prev) =>
          mergeAlertIntoCache(prev, evt),
        );
        const tone = evt.severity === 'critical' ? 'critical' : 'default';
        toastRef.current.push({
          title: formatAlertSummary(evt),
          description: evt.geofence_name
            ? `Place: ${evt.geofence_name} · severity: ${evt.severity}`
            : `Severity: ${evt.severity}`,
          tone,
        });
      },
    });

    return () => {
      disconnect();
    };
  }, [enabled, qc]);

  return {
    status,
    serverTtlSeconds,
    recentAlert,
    lastLiveUpdate,
    dismissAlert,
  };
}
