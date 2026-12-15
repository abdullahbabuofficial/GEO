/**
 * GEO Sentinel API client.
 * Source of truth: contracts/openapi/openapi.yaml
 * Prefer credentials: 'include' for cookie sessions.
 */

import type { DeviceEnrollConfirmRequest, DeviceEnrollStartResponse } from './enroll';

export {
  enrollmentConfirmBody,
  mapEnrollmentStart,
  type DeviceEnrollConfirmRequest,
  type DeviceEnrollStartResponse,
  type EnrollmentView,
} from './enroll';

export type Platform = 'android' | 'ios' | 'web' | 'simulator';
export type DeviceStatus = 'pending' | 'active' | 'revoked';
export type TripStatus = 'recording' | 'paused' | 'stopped';
export type AlertSeverity = 'info' | 'warning' | 'critical';
export type AlertKind = 'geofence_enter' | 'geofence_exit' | 'trust' | 'system';
export type ThemePreference = 'dark' | 'light' | 'system';
export type GeofenceTrigger = 'enter' | 'exit';

export type ApiErrorCode =
  | 'unauthorized'
  | 'forbidden'
  | 'step_up_required'
  | 'validation_error'
  | 'not_found'
  | 'conflict'
  | 'rate_limited'
  | 'idempotency_conflict'
  | 'setup_disabled'
  | 'upstream_error'
  | 'internal_error'
  | 'http_error'
  | 'network_error';

/** Wire error shape from OpenAPI `ApiError` (or legacy string `{"error":"…"}`). */
export interface ApiErrorBody {
  error:
    | string
    | {
        code: ApiErrorCode | string;
        message: string;
        details?: Record<string, unknown>;
        request_id?: string;
      };
}

/**
 * QueryClient-friendly error: instanceof Error, with HTTP + API metadata.
 * Use `isApiClientError(err)` in query/mutation onError handlers.
 */
export class ApiClientError extends Error {
  readonly name = 'ApiClientError';
  readonly status: number;
  readonly code: ApiErrorCode | string;
  readonly details?: Record<string, unknown>;
  readonly requestId?: string;
  readonly body?: ApiErrorBody;

  constructor(
    status: number,
    code: ApiErrorCode | string,
    message: string,
    opts?: { details?: Record<string, unknown>; requestId?: string; body?: ApiErrorBody },
  ) {
    super(message);
    this.status = status;
    this.code = code;
    this.details = opts?.details;
    this.requestId = opts?.requestId;
    this.body = opts?.body;
  }
}

export function isApiClientError(err: unknown): err is ApiClientError {
  return err instanceof ApiClientError;
}

export interface AuthMeResponse {
  owner_id: string;
  display_name: string;
  setup_completed: boolean;
  step_up_active: boolean;
  step_up_expires_at?: string;
  theme_preference: ThemePreference;
  settings?: Record<string, unknown>;
  session_id?: string;
  authenticated?: boolean;
}

export interface AuthProfileUpdateRequest {
  display_name?: string;
  theme_preference?: ThemePreference;
  settings?: Record<string, unknown>;
}

export interface AuthCredential {
  id: string;
  friendly_name: string;
  created_at: string;
  last_used_at?: string;
}

export interface AuthSession {
  id: string;
  created_at: string;
  expires_at: string;
  step_up_active: boolean;
  step_up_expires_at?: string;
  current?: boolean;
}

export type ConsentPurpose =
  | 'live_tracking'
  | 'trip_recording'
  | 'camara_enrichment'
  | 'notifications'
  | 'notifications_geofence'
  | 'notifications_trust'
  | 'notifications_offline'
  | 'notifications_sim';

export interface Consent {
  id?: string;
  purpose: ConsentPurpose | string;
  granted: boolean;
  version: string;
  granted_at?: string;
  revoked_at?: string;
}

export interface ConsentUpsertRequest {
  purpose: ConsentPurpose | string;
  granted: boolean;
  version: string;
}

export interface AuthSetupStatusResponse {
  setup_required: boolean;
  setup_disabled: boolean;
  /** Mirrored when setup is already complete (unauthenticated `/auth/me`). */
  setup_completed?: boolean;
  authenticated?: boolean;
}

export type AuthMeResult = AuthMeResponse | AuthSetupStatusResponse;

export function isAuthMe(res: AuthMeResult | undefined | null): res is AuthMeResponse {
  return (
    !!res &&
    typeof (res as AuthMeResponse).owner_id === 'string' &&
    (res as AuthMeResponse).owner_id.length > 0
  );
}

/** True when unauthenticated `/auth/me` reports bootstrap already finished. */
export function isSetupCompleted(res: AuthMeResult | undefined): boolean {
  if (!res) return false;
  if (isAuthMe(res)) return Boolean(res.setup_completed);
  return Boolean(res.setup_disabled || res.setup_completed);
}

export function isUnauthorizedError(err: unknown): boolean {
  return isApiClientError(err) && err.status === 401;
}

/** 401, or 403 step-up barrier from admin routes. */
export function isAuthBarrierError(err: unknown): boolean {
  if (!isApiClientError(err)) return false;
  if (err.status === 401) return true;
  if (err.status !== 403) return false;
  if (err.code === 'step_up_required') return true;
  const raw = err.body?.error;
  if (typeof raw === 'string' && raw.includes('step_up')) return true;
  if (raw && typeof raw === 'object' && (raw as { code?: string }).code === 'step_up_required') {
    return true;
  }
  return /step_up/i.test(err.message);
}

/** WebAuthn creation credential. A raw publicKey string is not an attestation. */
export interface AuthAttestation {
  id: string;
  rawId?: string;
  type: string;
  response: {
    clientDataJSON: string;
    attestationObject: string;
  };
}

/** Flat authenticator assertion sent with ceremonyId. Values are base64url. */
export interface AuthAssertion {
  id: string;
  rawId?: string;
  type: string;
  clientDataJSON: string;
  authenticatorData: string;
  signature: string;
  userHandle?: string;
}

export interface AuthCreationOptions {
  ceremonyId: string;
  challenge: string;
  rp: { name: string; id: string };
  user: { id: string; name: string; displayName: string };
  pubKeyCredParams: Array<{ type: string; alg: number }>;
  timeout?: number;
  attestation?: string;
}

export interface AuthSetupRequest {
  bootstrap_token: string;
  display_name: string;
  /** Ceremony id from setupOptions. */
  ceremony_id: string;
  attestation: AuthAttestation;
}

/** Response from POST /auth/setup — includes one-time recovery codes. */
export interface AuthSetupResponse {
  ownerId: string;
  sessionId: string;
  expiresAt: string;
  recoveryCodes: string[];
}

export interface AuthLoginOptionsRequest {
  step_up?: boolean;
}

/**
 * Normalized login begin — core-api returns the WebAuthn options object flat
 * (with `ceremonyId`); older OpenAPI used a wrapper. Client normalizes both.
 */
export interface AuthLoginOptionsResponse {
  options: Record<string, unknown>;
  ceremonyId: string;
  /** @deprecated alias of ceremonyId for older callers */
  session_challenge_id: string;
}

export interface AuthLoginVerifyRequest {
  ceremonyId: string;
  /**
   * Authenticator assertion. The client sends id, rawId, type, clientDataJSON,
   * authenticatorData, and signature. A browser `response` object is flattened.
   */
  assertion: AuthAssertion | Record<string, unknown>;
  sessionId?: string;
  /** @deprecated Not proof. "scaffold" is rejected with 401. */
  credentialId?: string;
  step_up?: boolean;
  /** @deprecated use ceremonyId */
  session_challenge_id?: string;
}

export interface AuthRecoveryRequest {
  code: string;
}

export interface Device {
  id: string;
  owner_id: string;
  label: string;
  platform: Platform;
  status: DeviceStatus;
  last_seen_at?: string;
  created_at: string;
  revoked_at?: string;
  /** Present when core-api embeds advisory trust (optional extension). */
  trust?: TrustAssessment;
}

export interface DeviceEnrollStartRequest {
  label: string;
  platform: Platform;
}

export interface TrackingSessionStartRequest {
  device_id: string;
  record: boolean;
}

export interface TrackingSessionDeviceRequest {
  device_id: string;
}

export interface TrackingSessionResponse {
  device_id: string;
  live: boolean;
  recording: boolean;
  trip_id?: string;
  started_at: string;
}

export interface LiveLocationPoint {
  device_id: string;
  recorded_at: string;
  received_at: string;
  latitude: number;
  longitude: number;
  accuracy_m?: number;
  speed_mps?: number;
  heading_deg?: number;
  altitude_m?: number;
  stale: boolean;
  expires_at: string;
}

export interface LiveLocationResponse {
  generated_at: string;
  points: LiveLocationPoint[];
}

export interface GeofenceCenter {
  latitude: number;
  longitude: number;
}

export interface GeofenceGeometry {
  type: 'Polygon';
  coordinates: number[][][];
}

export interface Geofence {
  id: string;
  owner_id: string;
  name: string;
  description?: string;
  geometry: GeofenceGeometry;
  center?: GeofenceCenter;
  radius_m?: number;
  triggers: GeofenceTrigger[];
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface GeofenceCreateRequest {
  name: string;
  description?: string;
  geometry: GeofenceGeometry | Record<string, unknown>;
  center?: GeofenceCenter;
  radius_m?: number;
  triggers: GeofenceTrigger[];
  enabled: boolean;
}

export interface Trip {
  id: string;
  owner_id: string;
  device_id: string;
  status: TripStatus;
  started_at: string;
  ended_at?: string;
  distance_m?: number;
  point_count: number;
  retention_until: string;
  created_at: string;
}

export interface TripPoint {
  time: string;
  trip_id: string;
  device_id: string;
  latitude: number;
  longitude: number;
  accuracy_m?: number;
  speed_mps?: number;
  heading_deg?: number;
  altitude_m?: number;
  recorded_at: string;
  received_at: string;
}

export interface TripPointsResponse {
  trip_id: string;
  points: TripPoint[];
  next_cursor?: string;
}

export interface Alert {
  id: string;
  owner_id: string;
  device_id?: string;
  geofence_id?: string;
  kind: AlertKind;
  severity: AlertSeverity;
  title: string;
  body: string;
  payload?: Record<string, unknown>;
  created_at: string;
  acked_at?: string;
  dismissed_at?: string;
}

export interface TrustSignal {
  source: 'device_gnss' | 'camara' | 'heuristics';
  mode: 'simulator' | 'provider' | 'none';
  label: 'Simulated' | 'Provider' | 'Device';
  score: number;
  summary: string;
  observed_at: string;
}

export interface TrustAssessment {
  device_id: string;
  assessed_at: string;
  aggregate_score: number;
  confidence: 'low' | 'medium' | 'high';
  signals: TrustSignal[];
  caveats: string[];
}

export interface AdminHealthComponent {
  name:
    | 'core-api'
    | 'ingest-gateway'
    | 'camara-bridge'
    | 'postgres'
    | 'redis'
    | 'camara-upstream';
  status: 'ok' | 'degraded' | 'down';
  latency_ms?: number;
  detail?: string;
}

export interface AdminHealth {
  status: 'ok' | 'degraded' | 'down';
  checked_at: string;
  components: AdminHealthComponent[];
  version?: string;
}

export interface AdminCarriers {
  mode: 'simulator' | 'provider';
  label_policy: string;
  upstream_status?: 'ok' | 'degraded' | 'down' | 'unset';
}

export interface AdminMetrics {
  window_start: string;
  window_end: string;
  ingest_points_per_sec?: number;
  live_ws_clients?: number;
  alert_rate_per_hour?: number;
  webhook_failures?: number;
}

export interface CamaraSubscription {
  id: string;
  owner_id: string;
  device_id: string;
  external_id?: string;
  event_type?: string;
  status: 'active' | 'paused' | 'revoked';
  mode: 'simulator' | 'provider';
  created_at: string;
  updated_at: string;
}

export interface AdminCamaraEvent {
  event_id: string;
  received_at: string;
  event_type: string;
  subscription_id?: string;
  duplicate: boolean;
  mode?: 'simulator' | 'provider';
}

export interface AdminAuditEvent {
  id: number;
  at: string;
  actor: string;
  action: string;
  resource_type?: string;
  resource_id?: string;
  prev_hash?: string;
  row_hash: string;
}

export interface AdminAuditPage {
  events: AdminAuditEvent[];
  next_cursor?: string;
  chain_status: 'ok' | 'broken' | 'unverified';
}

export interface BackupObject {
  id: string;
  created_at: string;
  status: 'pending' | 'ready' | 'failed' | 'expired';
  size_bytes?: number;
  retention_until: string;
  verified_at?: string;
}

export interface AdminConfig {
  live_location_ttl_seconds: number;
  trip_retention_days: number;
  audit_retention_days: number;
  backup_retention_days: number;
  camara_mode: 'simulator' | 'provider';
  secrets_configured?: Record<string, boolean>;
}

export type ApiClientOptions = {
  /** Base URL prefix; default '' (same-origin / Vite proxy). */
  baseUrl?: string;
  /** Override fetch (tests). */
  fetch?: typeof fetch;
  /** Provide CSRF token; default reads `geo_csrf` cookie. */
  getCsrfToken?: () => string | undefined;
};

function readCookie(name: string): string | undefined {
  if (typeof document === 'undefined') return undefined;
  const match = document.cookie.match(new RegExp(`(?:^|; )${name}=([^;]*)`));
  return match ? decodeURIComponent(match[1]) : undefined;
}

function newIdempotencyKey(): string {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) {
    return crypto.randomUUID();
  }
  return `idem_${Date.now()}_${Math.random().toString(36).slice(2, 10)}`;
}

function asRecord(value: unknown): Record<string, unknown> | undefined {
  if (value && typeof value === 'object' && !Array.isArray(value)) {
    return value as Record<string, unknown>;
  }
  return undefined;
}

function stringField(obj: Record<string, unknown> | undefined, key: string): string {
  const value = obj?.[key];
  return typeof value === 'string' ? value : '';
}

/** Translate standard base64 to unpadded base64url. Already-url-safe input is unchanged. */
function toBase64URL(value: string): string {
  return value.trim().replace(/=+$/g, '').replace(/\+/g, '-').replace(/\//g, '_');
}

/**
 * Flatten a browser PublicKeyCredential assertion, or pass through the contract shape.
 * Returns undefined when the payload has no signature material (the server then 401s).
 */
function normalizeAssertion(
  assertion: AuthAssertion | Record<string, unknown> | undefined,
): AuthAssertion | undefined {
  const raw = asRecord(assertion);
  if (!raw) return undefined;
  const response = asRecord(raw.response);
  const id = stringField(raw, 'id') || stringField(raw, 'rawId');
  const clientDataJSON = stringField(response, 'clientDataJSON') || stringField(raw, 'clientDataJSON');
  const authenticatorData =
    stringField(response, 'authenticatorData') || stringField(raw, 'authenticatorData');
  const signature = stringField(response, 'signature') || stringField(raw, 'signature');
  const userHandle = stringField(response, 'userHandle') || stringField(raw, 'userHandle');
  if (!id || !clientDataJSON || !authenticatorData || !signature) return undefined;
  const type = stringField(raw, 'type') || 'public-key';
  const rawId = stringField(raw, 'rawId') || id;
  return {
    id: toBase64URL(id),
    rawId: toBase64URL(rawId),
    type,
    clientDataJSON: toBase64URL(clientDataJSON),
    authenticatorData: toBase64URL(authenticatorData),
    signature: toBase64URL(signature),
    ...(userHandle ? { userHandle: toBase64URL(userHandle) } : {}),
  };
}

function normalizeList<T>(
  raw: Record<string, unknown>,
  keys: string[],
): T[] {
  for (const key of keys) {
    const value = raw[key];
    if (Array.isArray(value)) return value as T[];
  }
  return [];
}

type RequestOpts = RequestInit & {
  /** Skip JSON Content-Type (e.g. empty body). */
  json?: unknown;
  /** Attach Idempotency-Key (mutations). */
  idempotent?: boolean;
  /** Attach CSRF header (cookie-authenticated mutations). */
  csrf?: boolean;
};

export function createApiClient(options: ApiClientOptions = {}) {
  const baseUrl = options.baseUrl ?? '';
  const doFetch = options.fetch ?? fetch;
  const getCsrf = options.getCsrfToken ?? (() => readCookie('geo_csrf'));

  async function request<T>(path: string, init: RequestOpts = {}): Promise<T> {
    const headers = new Headers(init.headers);
    if (init.json !== undefined) {
      headers.set('Content-Type', 'application/json');
    } else if (init.body && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json');
    }
    if (init.idempotent) {
      headers.set('Idempotency-Key', headers.get('Idempotency-Key') ?? newIdempotencyKey());
    }
    if (init.csrf) {
      const token = getCsrf();
      if (token) headers.set('X-CSRF-Token', token);
    }

    let res: Response;
    try {
      res = await doFetch(`${baseUrl}${path}`, {
        credentials: 'include',
        ...init,
        headers,
        body: init.json !== undefined ? JSON.stringify(init.json) : init.body,
      });
    } catch (err) {
      throw new ApiClientError(0, 'network_error', err instanceof Error ? err.message : 'Network error');
    }

    if (!res.ok) {
      let body: ApiErrorBody | undefined;
      let code: ApiErrorCode | string = 'http_error';
      let message = res.statusText || `HTTP ${res.status}`;
      let details: Record<string, unknown> | undefined;
      let requestId: string | undefined;
      try {
        body = (await res.json()) as ApiErrorBody;
        if (typeof body?.error === 'string') {
          code = body.error;
          message = body.error;
        } else if (body?.error && typeof body.error === 'object') {
          code = body.error.code ?? code;
          message = body.error.message ?? message;
          details = body.error.details;
          requestId = body.error.request_id;
        }
      } catch {
        /* non-JSON error body */
      }
      throw new ApiClientError(res.status, code, message, { details, requestId, body });
    }

    if (res.status === 204) return undefined as T;
    const text = await res.text();
    if (!text) return undefined as T;
    return JSON.parse(text) as T;
  }

  return {
    auth: {
      me: () => request<AuthMeResult>('/api/v1/auth/me'),
      setupOptions: (body?: { display_name?: string }) =>
        request<AuthCreationOptions>('/api/v1/auth/setup/options', {
          method: 'POST',
          json: body ?? {},
          idempotent: true,
          csrf: true,
        }),
      setup: (body: AuthSetupRequest) =>
        request<AuthSetupResponse>('/api/v1/auth/setup', {
          method: 'POST',
          json: body,
          idempotent: true,
          csrf: true,
        }),
      loginBegin: async (body?: AuthLoginOptionsRequest) => {
        const raw = await request<Record<string, unknown>>('/api/v1/auth/login/options', {
          method: 'POST',
          json: body ?? {},
          idempotent: true,
          csrf: true,
        });
        const wrapped = raw.options && typeof raw.options === 'object' ? (raw.options as Record<string, unknown>) : null;
        const options = wrapped ?? raw;
        const ceremonyId = String(
          raw.ceremonyId ??
            raw.session_challenge_id ??
            options.ceremonyId ??
            options.session_challenge_id ??
            '',
        );
        return {
          options,
          ceremonyId,
          session_challenge_id: ceremonyId,
        } satisfies AuthLoginOptionsResponse;
      },
      loginFinish: (body: AuthLoginVerifyRequest) => {
        const ceremonyId = body.ceremonyId || body.session_challenge_id || '';
        const assertion = normalizeAssertion(body.assertion);
        return request<{ sessionId: string; expiresAt: string; stepUp?: boolean }>(
          '/api/v1/auth/login/verify',
          {
            method: 'POST',
            json: {
              ceremonyId,
              ...(assertion ? { assertion } : {}),
              ...(body.sessionId ? { sessionId: body.sessionId } : {}),
            },
            idempotent: true,
            csrf: true,
          },
        );
      },
      logout: () =>
        request<void>('/api/v1/auth/logout', {
          method: 'POST',
          idempotent: true,
          csrf: true,
        }),
      recovery: (body: AuthRecoveryRequest) =>
        request<AuthMeResponse>('/api/v1/auth/recovery', {
          method: 'POST',
          json: body,
          idempotent: true,
          csrf: true,
        }),
      updateProfile: (body: AuthProfileUpdateRequest) =>
        request<AuthMeResponse>('/api/v1/auth/me', {
          method: 'PATCH',
          json: body,
          idempotent: true,
          csrf: true,
        }),
      credentials: async () => {
        const raw = await request<Record<string, unknown>>('/api/v1/auth/credentials');
        return { credentials: normalizeList<AuthCredential>(raw, ['credentials', 'items']) };
      },
      registerBegin: () =>
        request<AuthCreationOptions>('/api/v1/auth/register/options', {
          method: 'POST',
          json: {},
          idempotent: true,
          csrf: true,
        }),
      registerFinish: (body: {
        ceremonyId: string;
        friendlyName?: string;
        id: string;
        rawId?: string;
        type: string;
        response: { clientDataJSON: string; attestationObject: string };
      }) =>
        request<{ id: string; friendlyName: string }>('/api/v1/auth/register/verify', {
          method: 'POST',
          json: body,
          idempotent: true,
          csrf: true,
        }),
      sessions: async () => {
        const raw = await request<Record<string, unknown>>('/api/v1/sessions');
        return { sessions: normalizeList<AuthSession>(raw, ['sessions', 'items']) };
      },
      revokeSession: (sessionId: string) =>
        request<{ status: string }>(`/api/v1/sessions/${sessionId}`, {
          method: 'DELETE',
          idempotent: true,
          csrf: true,
        }),
    },

    consents: {
      list: async () => {
        const raw = await request<Record<string, unknown>>('/api/v1/consents');
        return { consents: normalizeList<Consent>(raw, ['consents', 'items']) };
      },
      upsert: (body: ConsentUpsertRequest) =>
        request<Consent>('/api/v1/consents', {
          method: 'PUT',
          json: body,
          idempotent: true,
          csrf: true,
        }),
      revoke: (purpose: string) =>
        request<void>(`/api/v1/consents/${encodeURIComponent(purpose)}`, {
          method: 'DELETE',
          idempotent: true,
          csrf: true,
        }),
    },

    devices: {
      list: async () => {
        const raw = await request<Record<string, unknown>>('/api/v1/devices');
        return { devices: normalizeList<Device>(raw, ['devices', 'items']) };
      },
      get: (deviceId: string) => request<Device>(`/api/v1/devices/${deviceId}`),
      enrollStart: (body: DeviceEnrollStartRequest) =>
        request<DeviceEnrollStartResponse>('/api/v1/devices/enroll/start', {
          method: 'POST',
          json: body,
          idempotent: true,
          csrf: true,
        }),
      enrollConfirm: (body: DeviceEnrollConfirmRequest) =>
        request<Device>('/api/v1/devices/enroll/confirm', {
          method: 'POST',
          json: body,
          idempotent: true,
          csrf: true,
        }),
      revoke: (deviceId: string) =>
        request<void>(`/api/v1/devices/${deviceId}/revoke`, {
          method: 'POST',
          idempotent: true,
          csrf: true,
        }),
    },

    geofences: {
      list: async () => {
        const raw = await request<Record<string, unknown>>('/api/v1/geofences');
        return { geofences: normalizeList<Geofence>(raw, ['geofences', 'items']) };
      },
      create: (body: GeofenceCreateRequest) =>
        request<Geofence>('/api/v1/geofences', {
          method: 'POST',
          json: body,
          idempotent: true,
          csrf: true,
        }),
      get: (geofenceId: string) => request<Geofence>(`/api/v1/geofences/${geofenceId}`),
      delete: (geofenceId: string) =>
        request<void>(`/api/v1/geofences/${geofenceId}`, {
          method: 'DELETE',
          idempotent: true,
          csrf: true,
        }),
    },

    trips: {
      list: async (params?: { device_id?: string; cursor?: string; limit?: number }) => {
        const q = new URLSearchParams();
        if (params?.device_id) q.set('device_id', params.device_id);
        if (params?.cursor) q.set('cursor', params.cursor);
        if (params?.limit) q.set('limit', String(params.limit));
        const qs = q.toString();
        const raw = await request<Record<string, unknown>>(
          `/api/v1/trips${qs ? `?${qs}` : ''}`,
        );
        return {
          trips: normalizeList<Trip>(raw, ['trips', 'items']),
          next_cursor: typeof raw.next_cursor === 'string' ? raw.next_cursor : undefined,
        };
      },
      get: (tripId: string) => request<Trip>(`/api/v1/trips/${tripId}`),
      delete: (tripId: string) =>
        request<void>(`/api/v1/trips/${tripId}`, {
          method: 'DELETE',
          idempotent: true,
          csrf: true,
        }),
      points: (tripId: string, params?: { cursor?: string; limit?: number }) => {
        const q = new URLSearchParams();
        if (params?.cursor) q.set('cursor', params.cursor);
        if (params?.limit) q.set('limit', String(params.limit));
        const qs = q.toString();
        return request<TripPointsResponse>(
          `/api/v1/trips/${tripId}/points${qs ? `?${qs}` : ''}`,
        );
      },
    },

    alerts: {
      list: async (params?: { include_dismissed?: boolean }) => {
        const q = new URLSearchParams();
        if (params?.include_dismissed) q.set('include_dismissed', 'true');
        const qs = q.toString();
        const raw = await request<Record<string, unknown>>(
          `/api/v1/alerts${qs ? `?${qs}` : ''}`,
        );
        return { alerts: normalizeList<Alert>(raw, ['alerts', 'items']) };
      },
      ack: (alertId: string) =>
        request<Alert>(`/api/v1/alerts/${alertId}/ack`, {
          method: 'POST',
          idempotent: true,
          csrf: true,
        }),
    },

    locations: {
      live: () => request<LiveLocationResponse>('/api/v1/locations/live'),
    },

    sessions: {
      start: (body: TrackingSessionStartRequest) =>
        request<TrackingSessionResponse>('/api/v1/sessions/start', {
          method: 'POST',
          json: body,
          idempotent: true,
          csrf: true,
        }),
      pause: (body: TrackingSessionDeviceRequest) =>
        request<TrackingSessionResponse>('/api/v1/sessions/pause', {
          method: 'POST',
          json: body,
          idempotent: true,
          csrf: true,
        }),
      stop: (body: TrackingSessionDeviceRequest) =>
        request<TrackingSessionResponse>('/api/v1/sessions/stop', {
          method: 'POST',
          json: body,
          idempotent: true,
          csrf: true,
        }),
    },

    admin: {
      health: () => request<AdminHealth>('/api/v1/admin/health'),
      carriers: () => request<AdminCarriers>('/api/v1/admin/carriers'),
      metrics: () => request<AdminMetrics>('/api/v1/admin/metrics'),
      subscriptions: async () => {
        const raw = await request<Record<string, unknown>>('/api/v1/admin/subscriptions');
        return {
          subscriptions: normalizeList<CamaraSubscription>(raw, [
            'subscriptions',
            'items',
          ]),
        };
      },
      events: async () => {
        const raw = await request<Record<string, unknown>>('/api/v1/admin/events');
        return {
          events: normalizeList<AdminCamaraEvent>(raw, ['events', 'items']),
        };
      },
      audit: () => request<AdminAuditPage>('/api/v1/admin/audit'),
      backups: async () => {
        const raw = await request<Record<string, unknown>>('/api/v1/admin/backups');
        return {
          backups: normalizeList<BackupObject>(raw, ['backups', 'items']),
        };
      },
      config: () => request<AdminConfig>('/api/v1/admin/config'),
    },
  };
}

/** Default same-origin client (Vite proxies `/api` → core-api). */
export const api = createApiClient();

/** @deprecated Prefer nested `api.*` namespaces; kept for gradual migration. */
export const legacyApi = {
  me: api.auth.me,
  listDevices: api.devices.list,
  getDevice: api.devices.get,
  liveLocations: api.locations.live,
  listGeofences: api.geofences.list,
  listTrips: api.trips.list,
  listAlerts: api.alerts.list,
  ackAlert: api.alerts.ack,
  adminHealth: api.admin.health,
};

/**
 * Approximate a circle as a GeoJSON Polygon (closed ring) for GeofenceCreateRequest.
 */
export function circleToPolygon(
  latitude: number,
  longitude: number,
  radiusMeters: number,
  steps = 64,
): GeofenceGeometry {
  const coords: number[][] = [];
  const latRad = (latitude * Math.PI) / 180;
  const metersPerDegLat = 111_320;
  const metersPerDegLng = 111_320 * Math.cos(latRad);
  for (let i = 0; i <= steps; i++) {
    const theta = (2 * Math.PI * i) / steps;
    const dLat = (radiusMeters * Math.sin(theta)) / metersPerDegLat;
    const dLng = (radiusMeters * Math.cos(theta)) / metersPerDegLng;
    coords.push([longitude + dLng, latitude + dLat]);
  }
  return { type: 'Polygon', coordinates: [coords] };
}

/** Minimal query-result shape for five-state UI derivation. */
export type QueryLike = {
  isPending?: boolean;
  isLoading?: boolean;
  isError: boolean;
  isSuccess?: boolean;
  fetchStatus?: string;
};

/**
 * Map TanStack Query results → loading | empty | error | active | partial.
 * `partial` when at least one query failed and at least one succeeded.
 */
export function deriveViewState(
  queries: QueryLike[],
  isEmpty: boolean,
): 'loading' | 'empty' | 'error' | 'active' | 'partial' {
  if (queries.length === 0) return isEmpty ? 'empty' : 'active';
  const pending = queries.filter((q) => q.isPending || q.isLoading);
  const errored = queries.filter((q) => q.isError);
  const ok = queries.filter((q) => !q.isError && !(q.isPending || q.isLoading));

  if (pending.length === queries.length) return 'loading';
  if (errored.length === queries.length) return 'error';
  if (errored.length > 0 && ok.length > 0) return 'partial';
  if (pending.length > 0 && ok.length === 0 && errored.length > 0) return 'partial';
  if (isEmpty) return 'empty';
  return 'active';
}
