/**
 * GEO Sentinel API client types.
 * Source of truth: contracts/openapi/openapi.yaml
 * Regenerate when contracts change — do not invent endpoints here.
 */

export type TrustStatus =
  | "high"
  | "good"
  | "uncertain"
  | "significant"
  | "unknown";

export interface TrustAssessment {
  score: number | null;
  status: TrustStatus;
  coverage: string[];
  reasons: string[];
  evidence: string[];
  rulesetVersion: string;
  at: string;
}

export interface Device {
  id: string;
  name: string;
  platform: "pwa" | "android" | "ios";
  status: "pending" | "active" | "revoked";
  lastSeenAt?: string;
  trust?: TrustAssessment;
}

export interface LiveLocation {
  deviceId: string;
  accuracyMeters?: number;
  heading?: number;
  speedMps?: number;
  recordedAt: string;
  expiresAt: string;
  /** Coordinates omitted from logs; present only over authorized channels */
  latitude: number;
  longitude: number;
}

export interface Geofence {
  id: string;
  name: string;
  type: "circle" | "polygon";
  radiusMeters?: number;
  /** GeoJSON-like coordinates for polygon or [lng,lat] center for circle */
  geometry: unknown;
  camaraSyncStatus?: "unsupported" | "simulated" | "provider" | "error";
}

export interface Trip {
  id: string;
  deviceId: string;
  startedAt: string;
  endedAt?: string;
  pointCount: number;
}

export interface Alert {
  id: string;
  type: string;
  message: string;
  createdAt: string;
  acknowledgedAt?: string;
}

export interface ApiError {
  code: string;
  message: string;
  details?: Record<string, unknown>;
}

const JSON_HEADERS = { "Content-Type": "application/json" };

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: "include",
    ...init,
    headers: { ...JSON_HEADERS, ...init?.headers },
  });
  if (!res.ok) {
    let body: ApiError = { code: "http_error", message: res.statusText };
    try {
      body = (await res.json()) as ApiError;
    } catch {
      /* ignore */
    }
    throw body;
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

export const api = {
  me: () => request<{ id: string; setupCompleted: boolean }>("/api/v1/auth/me"),
  listDevices: () => request<{ items: Device[] }>("/api/v1/devices"),
  getDevice: (id: string) => request<Device>(`/api/v1/devices/${id}`),
  liveLocations: () =>
    request<{ items: LiveLocation[] }>("/api/v1/locations/live"),
  listGeofences: () => request<{ items: Geofence[] }>("/api/v1/geofences"),
  listTrips: () => request<{ items: Trip[] }>("/api/v1/trips"),
  listAlerts: () => request<{ items: Alert[] }>("/api/v1/alerts"),
  ackAlert: (id: string) =>
    request<Alert>(`/api/v1/alerts/${id}/ack`, { method: "POST" }),
  adminHealth: () => request<Record<string, unknown>>("/api/v1/admin/health"),
};
