/**
 * GEO Sentinel API client.
 * Source of truth: contracts/openapi/openapi.yaml
 * Prefer credentials: 'include' for cookie sessions.
 */

import type {
  DeviceEnrollConfirmRequest,
  DeviceEnrollStartResponse,
} from './enroll';

export type {
  DeviceEnrollConfirmRequest,
  DeviceEnrollStartResponse,
  EnrollmentView,
} from './enroll';
export { enrollmentConfirmBody, mapEnrollmentStart } from './enroll';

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
  | 'consent_denied'
  | 'step_up_required'
  | 'validation_error'
  | 'not_found'
  | 'conflict'
  | 'rate_limited'
  | 'idempotency_conflict'
  | 'setup_disabled'
  | 'service_unavailable'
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

export { ApiClientError as ApiError };

export function isApiClientError(err: unknown): err is ApiClientError {
  return err instanceof ApiClientError;
}

function extractBodyErrorCode(err: ApiClientError): string | undefined {
  const raw = err.body?.error;
  if (typeof raw === 'string') return raw;
  if (raw && typeof raw === 'object' && typeof raw.code === 'string') return raw.code;
  return undefined;
}

const CONSENT_PURPOSE_RE =
  /\b(live_tracking|trip_recording|camara_enrichment|notifications_geofence|notifications_trust|notifications_offline|notifications_sim|notifications)\b/;

export function isConsentDenied(err: unknown): boolean {
  if (!isApiClientError(err)) return false;
  if (err.code === 'consent_denied') return true;
  if (err.status !== 403) return false;
  const bodyCode = extractBodyErrorCode(err);
  if (bodyCode === 'consent_denied') return true;
  return /consent_denied/i.test(err.message);
}

/**
 * Extract the denied consent purpose from a `consent_denied` error if present,
 * inspecting `err.details.purpose`, structured error body fields, and message text.
 */
export function extractConsentPurpose(err: unknown): ConsentPurpose | string | undefined {
  if (!isConsentDenied(err) || !isApiClientError(err)) return undefined;
  const fromDetails = err.details?.purpose;
  if (typeof fromDetails === 'string' && fromDetails.trim()) {
    return fromDetails.trim();
  }
  const rawErr = err.body?.error;
  if (rawErr && typeof rawErr === 'object') {
    const obj = rawErr as Record<string, unknown>;
    if (typeof obj.purpose === 'string' && obj.purpose.trim()) {
      return obj.purpose.trim();
    }
    const nestedDetails = obj.details as Record<string, unknown> | undefined;
    if (typeof nestedDetails?.purpose === 'string' && nestedDetails.purpose.trim()) {
      return nestedDetails.purpose.trim();
    }
  }
  const topPurpose = (err.body as Record<string, unknown> | undefined)?.purpose;
  if (typeof topPurpose === 'string' && topPurpose.trim()) {
    return topPurpose.trim();
  }
  const match = CONSENT_PURPOSE_RE.exec(err.message);
  if (match) {
    return match[1] as ConsentPurpose;
  }
  return undefined;
}

const NETWORK_TYPE_ERROR_RE =
  /failed to fetch|fetch failed|network|load failed|offline|internet|socket|econnrefused|enotfound|etimedout/i;

/**
 * Returns true ONLY for offline / transport errors (`ApiClientError` with
 * `status === 0`, or a network `TypeError`). NEVER returns true for HTTP 503.
 */
export function isOfflineError(err: unknown): boolean {
  if (isApiClientError(err)) {
    return err.status === 0;
  }
  if (err instanceof TypeError) {
    return NETWORK_TYPE_ERROR_RE.test(err.message);
  }
  return false;
}

/**
 * Returns true for HTTP 503 or `code === 'service_unavailable'`, NEVER for `status === 0`.
 */
export function isServiceUnavailable(err: unknown): boolean {
  if (!isApiClientError(err)) return false;
  if (err.status === 0) return false;
  return err.status === 503 || err.code === 'service_unavailable';
}

export function isRateLimited(err: unknown): boolean {
  if (!isApiClientError(err)) return false;
  return err.status === 429 || err.code === 'rate_limited';
}

export function isStepUpRequired(err: unknown): boolean {
  if (!isApiClientError(err)) return false;
  if (err.code === 'step_up_required') return true;
  if (err.status !== 403) return false;
  const bodyCode = extractBodyErrorCode(err);
  if (bodyCode === 'step_up_required' || (bodyCode && bodyCode.includes('step_up'))) {
    return true;
  }
  return /step_up/i.test(err.message);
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

export function isSetupRequiredError(err: unknown): boolean {
  if (!isApiClientError(err) || err.status !== 409) return false;
  return err.code === 'setup_required' || /setup_required/i.test(err.message);
}

/** 401, or 403 step-up barrier from admin routes. */
export function isAuthBarrierError(err: unknown): boolean {
  if (!isApiClientError(err)) return false;
  if (err.status === 401) return true;
  return isStepUpRequired(err);
}

// ---------------------------------------------------------------------------
// WebAuthn base64url & serialization helpers (UX-1)
// ---------------------------------------------------------------------------

/** Encode an ArrayBuffer or TypedArray view into unpadded base64url. */
export function bufferToBase64Url(buf: ArrayBuffer | ArrayBufferView): string {
  const bytes =
    buf instanceof ArrayBuffer
      ? new Uint8Array(buf)
      : new Uint8Array(buf.buffer, buf.byteOffset, buf.byteLength);
  let binary = '';
  for (let i = 0; i < bytes.length; i += 1) {
    binary += String.fromCharCode(bytes[i]);
  }
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '');
}

/** Decode an unpadded or padded base64url string into an ArrayBuffer. */
export function base64UrlToBuffer(value: string): ArrayBuffer {
  const normalized = value.replace(/-/g, '+').replace(/_/g, '/');
  const pad = normalized.length % 4 === 0 ? '' : '='.repeat(4 - (normalized.length % 4));
  const binary = atob(normalized + pad);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) {
    bytes[i] = binary.charCodeAt(i);
  }
  return bytes.buffer;
}

export interface WebAuthnAttestationPayload {
  id: string;
  rawId: string;
  type: 'public-key';
  response: {
    clientDataJSON: string;
    attestationObject: string;
    transports?: string[];
  };
}

export interface WebAuthnAssertionPayload {
  id: string;
  rawId: string;
  type: 'public-key';
  response: {
    clientDataJSON: string;
    authenticatorData: string;
    signature: string;
    userHandle: string | null;
  };
}

/** Serialize a PublicKeyCredential from `navigator.credentials.create()` for core-api. */
export function serializeAttestation(cred: PublicKeyCredential): WebAuthnAttestationPayload {
  const resp = cred.response as AuthenticatorAttestationResponse;
  const transports =
    typeof resp.getTransports === 'function' ? resp.getTransports() : undefined;
  return {
    id: cred.id,
    rawId: bufferToBase64Url(cred.rawId),
    type: 'public-key',
    response: {
      clientDataJSON: bufferToBase64Url(resp.clientDataJSON),
      attestationObject: bufferToBase64Url(resp.attestationObject),
      ...(transports && transports.length > 0 ? { transports } : {}),
    },
  };
}

/** Serialize a PublicKeyCredential from `navigator.credentials.get()` for core-api. */
export function serializeAssertion(cred: PublicKeyCredential): WebAuthnAssertionPayload {
  const resp = cred.response as AuthenticatorAssertionResponse;
  return {
    id: cred.id,
    rawId: bufferToBase64Url(cred.rawId),
    type: 'public-key',
    response: {
      clientDataJSON: bufferToBase64Url(resp.clientDataJSON),
      authenticatorData: bufferToBase64Url(resp.authenticatorData),
      signature: bufferToBase64Url(resp.signature),
      userHandle: resp.userHandle ? bufferToBase64Url(resp.userHandle) : null,
    },
  };
}

export interface WebAuthnCreationOptionsJSON {
  ceremonyId: string;
  challenge: string;
  rp: { id: string; name: string };
  user: { id: string; name: string; displayName: string };
  pubKeyCredParams: Array<{ type: 'public-key'; alg: number }>;
  timeout?: number;
  attestation?: AttestationConveyancePreference | string;
  excludeCredentials?: Array<{ type: 'public-key'; id: string; transports?: string[] }>;
  authenticatorSelection?: AuthenticatorSelectionCriteria;
}

/**
 * Convert JSON creation options from core-api into browser-ready
 * `PublicKeyCredentialCreationOptions` with ArrayBuffer fields decoded.
 */
export function prepareCreationOptions(
  raw: WebAuthnCreationOptionsJSON | Record<string, unknown>,
): PublicKeyCredentialCreationOptions {
  const opts = raw as WebAuthnCreationOptionsJSON;
  const challenge =
    typeof opts.challenge === 'string'
      ? base64UrlToBuffer(opts.challenge)
      : (opts.challenge as unknown as BufferSource);
  const userId =
    typeof opts.user?.id === 'string'
      ? base64UrlToBuffer(opts.user.id)
      : (opts.user?.id as unknown as BufferSource);
  const excludeCredentials = Array.isArray(opts.excludeCredentials)
    ? opts.excludeCredentials.map((cred) => ({
        type: 'public-key' as const,
        id: typeof cred.id === 'string' ? base64UrlToBuffer(cred.id) : (cred.id as unknown as BufferSource),
        ...(cred.transports ? { transports: cred.transports as AuthenticatorTransport[] } : {}),
      }))
    : undefined;

  return {
    challenge,
    rp: opts.rp,
    user: {
      id: userId,
      name: opts.user.name,
      displayName: opts.user.displayName,
    },
    pubKeyCredParams: opts.pubKeyCredParams,
    ...(opts.timeout != null ? { timeout: opts.timeout } : {}),
    ...(opts.attestation
      ? { attestation: opts.attestation as AttestationConveyancePreference }
      : {}),
    ...(excludeCredentials ? { excludeCredentials } : {}),
    ...(opts.authenticatorSelection
      ? { authenticatorSelection: opts.authenticatorSelection }
      : {}),
  };
}

/**
 * Convert JSON request options from core-api into browser-ready
 * `PublicKeyCredentialRequestOptions` with ArrayBuffer fields decoded.
 */
export function prepareRequestOptions(
  raw: Record<string, unknown>,
): PublicKeyCredentialRequestOptions {
  const challengeRaw = raw.challenge;
  const challenge =
    typeof challengeRaw === 'string'
      ? base64UrlToBuffer(challengeRaw)
      : (challengeRaw as BufferSource);

  const allowRaw = raw.allowCredentials;
  const allowCredentials = Array.isArray(allowRaw)
    ? allowRaw.map((item) => {
        const c = item as { id: string | BufferSource; transports?: string[] };
        return {
          type: 'public-key' as const,
          id: typeof c.id === 'string' ? base64UrlToBuffer(c.id) : c.id,
          ...(c.transports ? { transports: c.transports as AuthenticatorTransport[] } : {}),
        };
      })
    : undefined;

  return {
    challenge,
    ...(typeof raw.timeout === 'number' ? { timeout: raw.timeout } : {}),
    ...(typeof raw.rpId === 'string' ? { rpId: raw.rpId } : {}),
    ...(allowCredentials ? { allowCredentials } : {}),
    ...(typeof raw.userVerification === 'string'
      ? { userVerification: raw.userVerification as UserVerificationRequirement }
      : {}),
  };
}

export interface AuthSetupOptionsRequest {
  bootstrapToken: string;
  displayName: string;
}

export interface AuthSetupRequest {
  bootstrapToken: string;
  ceremonyId: string;
  displayName: string;
  friendlyName?: string;
  attestation: WebAuthnAttestationPayload;
}

/** Response from POST /auth/setup — includes one-time recovery codes. */
export interface AuthSetupResponse {
  ownerId: string;
  sessionId: string;
  expiresAt: string;
  recoveryCodes: string[];
}

export interface AuthRegisterVerifyRequest {
  ceremonyId: string;
  attestation: WebAuthnAttestationPayload;
  friendlyName?: string;
}

export interface AuthRegisterVerifyResponse {
  id: string;
  friendlyName: string;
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
  assertion: WebAuthnAssertionPayload;
  sessionId?: string;
  step_up?: boolean;
  /** @deprecated use ceremonyId */
  session_challenge_id?: string;
}

export interface AuthLoginVerifyResponse {
  sessionId: string;
  expiresAt: string;
  stepUp: boolean;
  step_up_expires_at?: string;
}

export interface AuthRecoveryRequest {
  code: string;
}

export interface AuthStepUpClearResponse {
  ok: boolean;
  step_up_active: boolean;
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
  checked_at?: string;
  simulated?: boolean;
  detail?: string;
}

export interface AdminHealth {
  status: 'ok' | 'degraded' | 'down';
  checked_at: string;
  components: AdminHealthComponent[];
  version?: string;
}

export type AdminHealthResponse = AdminHealth;

export interface AdminCarriers {
  mode: 'simulator' | 'provider';
  label_policy: string;
  upstream_status: string;
  simulated?: boolean;
  checked_at?: string;
}

export interface AdminMetrics {
  window_start: string;
  window_end: string;
  ingest_points_per_sec: number;
  live_ws_clients: number;
  live_devices_active?: number;
  enrolled_devices_total?: number;
  active_trips_total?: number;
  alert_rate_per_hour: number;
  webhook_events_accepted?: number;
  webhook_failures: number;
  uptime_seconds?: number;
}

export interface AdminSubscription {
  id: string;
  device_id?: string | null;
  provider: string;
  external_id?: string | null;
  event_type: string;
  status: string;
  callback_url?: string | null;
  simulated: boolean;
  created_at: string;
  updated_at?: string;
}

export interface AdminSubscriptionCreateRequest {
  device_id?: string;
  event_type: string;
  callback_url?: string;
  provider?: string;
}

/** @deprecated Use AdminSubscription. */
export type CamaraSubscription = AdminSubscription;

export interface AdminCarrierEvent {
  id: string;
  event_id: string;
  provider: string;
  event_type: string;
  device_id: string;
  simulated: boolean;
  accepted: boolean;
  reason?: string;
  observed_at: string;
  created_at: string;
}

/** @deprecated Use AdminCarrierEvent. */
export type AdminCamaraEvent = AdminCarrierEvent;

export type AdminAuditChainStatus =
  | 'verified'
  | 'empty'
  | 'integrity_failed'
  | 'ok'
  | 'broken'
  | 'unverified';

export interface AdminAuditEvent {
  id: number | string;
  at?: string;
  created_at?: string;
  actor: string;
  action: string;
  resource_type?: string;
  resource_id?: string;
  prev_hash?: string;
  hash?: string;
  row_hash?: string;
  metadata?: Record<string, unknown>;
}

export interface AdminAuditPage {
  events: AdminAuditEvent[];
  next_cursor?: string;
  chain_status: AdminAuditChainStatus;
}

export interface AdminBackupEntry {
  name: string;
  size_bytes: number;
  modified_at: string;
}

export interface AdminBackupsResponse {
  backup_dir_configured?: boolean;
  readable?: boolean;
  retention_days?: number;
  backups: AdminBackupEntry[];
}

/** @deprecated Use AdminBackupEntry. */
export type BackupObject = AdminBackupEntry;

export interface AdminConfigResponse {
  live_location_ttl_seconds: number;
  trip_retention_days: number;
  audit_retention_days: number;
  backup_retention_days: number;
  camara_mode: string;
  field_encryption_configured: boolean;
  field_encryption_active?: boolean;
  secrets_configured: Record<string, boolean>;
}

/** @deprecated Use AdminConfigResponse. */
export type AdminConfig = AdminConfigResponse;

// ---------------------------------------------------------------------------
// Live WebSocket & Dual-Shape Telemetry Types (UX-3, UX-4, UX-10)
// ---------------------------------------------------------------------------

export interface LiveHelloEvent {
  type: 'live.hello';
  server_time: string;
  ttl_seconds: number;
  owner_id?: string;
}

export interface LiveUpdateEvent {
  type: 'live.update';
  device_id: string;
  event?: 'upsert' | 'clear' | 'stale';
  server_time?: string;
  expires_at?: string;
  latitude?: number;
  longitude?: number;
  /** Legacy alias for latitude. */
  lat?: number;
  /** Legacy alias for longitude. */
  lon?: number;
  accuracy_m?: number;
  speed_mps?: number;
  heading_deg?: number;
  altitude_m?: number;
  recorded_at?: string;
  observed_at?: string;
  updated_at?: string;
  stale?: boolean;
  mocked?: boolean;
}

export interface AlertEvent {
  type: 'alert.event';
  alert_id: string;
  kind: AlertKind | string;
  device_id?: string;
  geofence_id?: string;
  geofence_name?: string;
  severity: AlertSeverity | string;
  title?: string;
  server_time?: string;
  created_at?: string;
}

export type LiveSocketEvent = LiveHelloEvent | LiveUpdateEvent | AlertEvent;

export interface TelemetryAck {
  type?: 'telemetry.ack' | 'telemetry.error';
  kind?: 'live' | 'trip';
  device_id?: string;
  seq?: number;
  server_time?: string;
  trip_id?: string;
  idempotency_key?: string;
  /** @deprecated Legacy field during UX-3 transition. */
  ok?: boolean;
  /** @deprecated Legacy field during UX-3 transition. */
  mode?: 'volatile' | 'durable' | 'cleared';
  /** @deprecated Legacy field during UX-3 transition. */
  message?: string;
  /** @deprecated Legacy field during UX-3 transition. */
  error?: string;
  /** Canonical error code on `telemetry.error` frames. */
  code?: string;
}

export interface ParsedTelemetryAck {
  accepted: boolean;
  kind: 'live' | 'trip' | 'cleared' | 'error';
  durable: boolean;
  cleared: boolean;
  consentDenied: boolean;
  errorCode?: string;
  message?: string;
  deviceId?: string;
  tripId?: string;
  seq?: number;
  serverTime?: string;
  raw: TelemetryAck;
}

export type ApiClientOptions = {
  /** Base URL prefix; default '' (same-origin / Vite proxy). */
  baseUrl?: string;
  /** Override fetch (tests). */
  fetch?: typeof fetch;
  /** Provide CSRF token; default reads `__Host-geo_csrf` then falls back to `geo_csrf`. */
  getCsrfToken?: () => string | undefined;
};

function readCookie(name: string): string | undefined {
  if (typeof document === 'undefined' || !document.cookie) return undefined;
  const prefix = `${name}=`;
  const parts = document.cookie.split(';');
  for (const part of parts) {
    const trimmed = part.trim();
    if (trimmed.startsWith(prefix)) {
      const raw = trimmed.slice(prefix.length);
      let decoded: string;
      try {
        decoded = decodeURIComponent(raw);
      } catch {
        decoded = raw;
      }
      if (decoded.trim().length > 0) return decoded;
    }
  }
  return undefined;
}

/** Read CSRF double-submit cookie, preferring `__Host-geo_csrf` (HTTPS prod) over `geo_csrf`. */
export function readCsrfCookie(): string | undefined {
  return readCookie('__Host-geo_csrf') ?? readCookie('geo_csrf');
}

function newIdempotencyKey(): string {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) {
    return crypto.randomUUID();
  }
  return `idem_${Date.now()}_${Math.random().toString(36).slice(2, 10)}`;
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

function normalizeCreationOptions(raw: Record<string, unknown>): WebAuthnCreationOptionsJSON {
  const wrapped =
    raw.options && typeof raw.options === 'object'
      ? (raw.options as Record<string, unknown>)
      : null;
  const base = wrapped ?? raw;
  const ceremonyId = String(
    raw.ceremonyId ??
      raw.ceremony_id ??
      raw.session_challenge_id ??
      base.ceremonyId ??
      base.ceremony_id ??
      '',
  );
  return {
    ...(base as unknown as WebAuthnCreationOptionsJSON),
    ceremonyId,
  };
}

function isMutatingMethod(method?: string): boolean {
  if (!method) return false;
  const upper = method.toUpperCase();
  return upper !== 'GET' && upper !== 'HEAD' && upper !== 'OPTIONS';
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
  const getCsrf = options.getCsrfToken ?? readCsrfCookie;

  async function request<T>(path: string, init: RequestOpts = {}): Promise<T> {
    const { json, idempotent, csrf, ...fetchInit } = init;
    const headers = new Headers(fetchInit.headers);
    if (json !== undefined) {
      headers.set('Content-Type', 'application/json');
    } else if (fetchInit.body && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json');
    }
    if (idempotent) {
      headers.set('Idempotency-Key', headers.get('Idempotency-Key') ?? newIdempotencyKey());
    }
    if (csrf || isMutatingMethod(fetchInit.method)) {
      const token = getCsrf()?.trim();
      if (token && !headers.has('X-CSRF-Token')) {
        headers.set('X-CSRF-Token', token);
      }
    }

    let res: Response;
    try {
      res = await doFetch(`${baseUrl}${path}`, {
        credentials: 'include',
        ...fetchInit,
        headers,
        body: json !== undefined ? JSON.stringify(json) : fetchInit.body,
      });
    } catch (err) {
      throw new ApiClientError(0, 'network_error', err instanceof Error ? err.message : 'Network error');
    }

    if (!res.ok) {
      let body: ApiErrorBody | undefined;
      let code: ApiErrorCode | string =
        res.status === 503
          ? 'service_unavailable'
          : res.status === 429
            ? 'rate_limited'
            : res.status === 401
              ? 'unauthorized'
              : 'http_error';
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
      setupOptions: async (body: AuthSetupOptionsRequest): Promise<WebAuthnCreationOptionsJSON> => {
        const raw = await request<Record<string, unknown>>('/api/v1/auth/setup/options', {
          method: 'POST',
          headers: body.bootstrapToken
            ? { 'X-GEO-Bootstrap-Token': body.bootstrapToken }
            : undefined,
          json: {
            bootstrap_token: body.bootstrapToken,
            display_name: body.displayName,
          },
          idempotent: true,
          csrf: true,
        });
        return normalizeCreationOptions(raw);
      },
      setup: (body: AuthSetupRequest) =>
        request<AuthSetupResponse>('/api/v1/auth/setup', {
          method: 'POST',
          headers: body.bootstrapToken
            ? { 'X-GEO-Bootstrap-Token': body.bootstrapToken }
            : undefined,
          json: {
            bootstrap_token: body.bootstrapToken,
            ceremonyId: body.ceremonyId,
            display_name: body.displayName,
            ...(body.friendlyName ? { friendly_name: body.friendlyName } : {}),
            attestation: body.attestation,
          },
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
        return request<AuthLoginVerifyResponse>('/api/v1/auth/login/verify', {
          method: 'POST',
          json: {
            ceremonyId,
            assertion: body.assertion,
            ...(body.sessionId ? { sessionId: body.sessionId } : {}),
            ...(body.step_up !== undefined ? { step_up: body.step_up } : {}),
          },
          idempotent: true,
          csrf: true,
        });
      },
      logout: () =>
        request<void>('/api/v1/auth/logout', {
          method: 'POST',
          idempotent: true,
          csrf: true,
        }),
      clearStepUp: () =>
        request<AuthStepUpClearResponse>('/api/v1/auth/step-up/clear', {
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
      registerBegin: async (): Promise<WebAuthnCreationOptionsJSON> => {
        const raw = await request<Record<string, unknown>>('/api/v1/auth/register/options', {
          method: 'POST',
          json: {},
          idempotent: true,
          csrf: true,
        });
        return normalizeCreationOptions(raw);
      },
      registerFinish: (body: AuthRegisterVerifyRequest) =>
        request<AuthRegisterVerifyResponse>('/api/v1/auth/register/verify', {
          method: 'POST',
          json: {
            ceremonyId: body.ceremonyId,
            attestation: body.attestation,
            ...(body.friendlyName ? { friendlyName: body.friendlyName } : {}),
          },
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
      // 200 points:[] is a genuine empty set. HTTP 503 code service_unavailable
      // message redis_unavailable means the live store could not be read.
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
          subscriptions: normalizeList<AdminSubscription>(raw, [
            'subscriptions',
            'items',
          ]),
        };
      },
      createSubscription: (body: AdminSubscriptionCreateRequest) =>
        request<AdminSubscription>('/api/v1/admin/subscriptions', {
          method: 'POST',
          json: body,
          idempotent: true,
          csrf: true,
        }),
      deleteSubscription: (id: string) =>
        request<void>(`/api/v1/admin/subscriptions/${encodeURIComponent(id)}`, {
          method: 'DELETE',
          idempotent: true,
          csrf: true,
        }),
      events: async (params?: { limit?: number }) => {
        const q = new URLSearchParams();
        if (params?.limit != null) q.set('limit', String(params.limit));
        const qs = q.toString();
        const raw = await request<Record<string, unknown>>(
          `/api/v1/admin/events${qs ? `?${qs}` : ''}`,
        );
        return {
          events: normalizeList<AdminCarrierEvent>(raw, ['events', 'items']),
        };
      },
      audit: (params?: { limit?: number; cursor?: string }) => {
        const q = new URLSearchParams();
        if (params?.limit != null) q.set('limit', String(params.limit));
        if (params?.cursor) q.set('cursor', params.cursor);
        const qs = q.toString();
        return request<AdminAuditPage>(`/api/v1/admin/audit${qs ? `?${qs}` : ''}`);
      },
      backups: async (): Promise<AdminBackupsResponse> => {
        const raw = await request<Record<string, unknown>>('/api/v1/admin/backups');
        return {
          ...(typeof raw.backup_dir_configured === 'boolean'
            ? { backup_dir_configured: raw.backup_dir_configured }
            : {}),
          ...(typeof raw.readable === 'boolean' ? { readable: raw.readable } : {}),
          ...(typeof raw.retention_days === 'number'
            ? { retention_days: raw.retention_days }
            : {}),
          backups: normalizeList<AdminBackupEntry>(raw, ['backups', 'items']),
        };
      },
      config: () => request<AdminConfigResponse>('/api/v1/admin/config'),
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

// ---------------------------------------------------------------------------
// Live WebSocket & Dual-Shape Telemetry Helpers (UX-3, UX-4, UX-10)
// ---------------------------------------------------------------------------

/**
 * Build a same-origin WebSocket URL for `/ws/v1/live`.
 * Relies exclusively on browser session cookies (`__Host-geo_session` / `geo_session`)
 * sent on the WebSocket HTTP upgrade — never embeds static tokens.
 */
export function resolveLiveWebSocketURL(path = '/ws/v1/live'): string {
  const normalized = path.startsWith('/') ? path : `/${path}`;
  if (typeof window === 'undefined') return normalized;
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  return `${proto}//${window.location.host}${normalized}`;
}

/**
 * Extract coordinates from a `LiveUpdateEvent`, preferring canonical
 * `latitude`/`longitude` and falling back to legacy `lat`/`lon`.
 */
export function extractLiveCoordinates(
  evt: LiveUpdateEvent,
): { latitude: number; longitude: number } | null {
  const latitude = evt.latitude ?? evt.lat;
  const longitude = evt.longitude ?? evt.lon;
  if (
    typeof latitude !== 'number' ||
    typeof longitude !== 'number' ||
    !Number.isFinite(latitude) ||
    !Number.isFinite(longitude)
  ) {
    return null;
  }
  return { latitude, longitude };
}

/**
 * Parse an incoming frame from `/ws/v1/live`.
 * Recognizes `live.hello`, `live.update`, and `alert.event` (plus legacy
 * untyped live snapshots) and safely returns `null` for unknown `type` values.
 */
export function parseLiveSocketMessage(raw: string | unknown): LiveSocketEvent | null {
  let data: unknown = raw;
  if (typeof raw === 'string') {
    try {
      data = JSON.parse(raw);
    } catch {
      return null;
    }
  }
  if (!data || typeof data !== 'object' || Array.isArray(data)) return null;
  const obj = data as Record<string, unknown>;
  const type = typeof obj.type === 'string' ? obj.type : undefined;

  if (type === 'live.hello') {
    return {
      type: 'live.hello',
      server_time: typeof obj.server_time === 'string' ? obj.server_time : new Date().toISOString(),
      ttl_seconds: typeof obj.ttl_seconds === 'number' ? obj.ttl_seconds : 90,
      ...(typeof obj.owner_id === 'string' ? { owner_id: obj.owner_id } : {}),
    };
  }

  if (type === 'live.update') {
    if (typeof obj.device_id !== 'string' || !obj.device_id) return null;
    return {
      ...(obj as unknown as LiveUpdateEvent),
      type: 'live.update',
      device_id: obj.device_id,
    };
  }

  if (type === 'alert.event') {
    if (typeof obj.alert_id !== 'string' || !obj.alert_id) return null;
    return {
      ...(obj as unknown as AlertEvent),
      type: 'alert.event',
      alert_id: obj.alert_id,
      kind: typeof obj.kind === 'string' ? obj.kind : 'system',
      severity: typeof obj.severity === 'string' ? obj.severity : 'info',
    };
  }

  // Transitional support for untyped live snapshots emitted before live.update envelope.
  if (
    obj.type === undefined &&
    typeof obj.device_id === 'string' &&
    obj.device_id &&
    (typeof obj.latitude === 'number' || typeof obj.lat === 'number')
  ) {
    return {
      ...(obj as unknown as LiveUpdateEvent),
      type: 'live.update',
      device_id: obj.device_id,
    };
  }

  // Safely ignore unknown message types.
  return null;
}

/**
 * Parse a dual-shape `TelemetryAck` (or `telemetry.error`) frame.
 * Understands both canonical `kind: 'trip' | 'live'` and legacy `mode: 'durable' | 'volatile' | 'cleared'`,
 * and flags `consent_denied` clearly regardless of wire shape.
 */
export function parseTelemetryAck(raw: string | unknown): ParsedTelemetryAck | null {
  let data: unknown = raw;
  if (typeof raw === 'string') {
    try {
      data = JSON.parse(raw);
    } catch {
      return null;
    }
  }
  if (!data || typeof data !== 'object' || Array.isArray(data)) return null;
  const ack = data as TelemetryAck;

  const errorCode =
    typeof ack.code === 'string' && ack.code
      ? ack.code
      : typeof ack.error === 'string' && ack.error
        ? ack.error
        : undefined;
  const isError = ack.type === 'telemetry.error' || ack.ok === false || Boolean(errorCode);
  const durable = !isError && (ack.kind === 'trip' || ack.mode === 'durable');
  const cleared = !isError && ack.mode === 'cleared';
  const kind: ParsedTelemetryAck['kind'] = isError
    ? 'error'
    : durable
      ? 'trip'
      : cleared
        ? 'cleared'
        : 'live';

  return {
    accepted: !isError,
    kind,
    durable,
    cleared,
    consentDenied: errorCode === 'consent_denied',
    errorCode,
    message: typeof ack.message === 'string' ? ack.message : undefined,
    deviceId: typeof ack.device_id === 'string' ? ack.device_id : undefined,
    tripId: typeof ack.trip_id === 'string' ? ack.trip_id : undefined,
    seq: typeof ack.seq === 'number' ? ack.seq : undefined,
    serverTime: typeof ack.server_time === 'string' ? ack.server_time : undefined,
    raw: ack,
  };
}

export type LiveSocketStatus = 'connecting' | 'connected' | 'disconnected';

export interface LiveSocketHandlers {
  url?: string;
  onHello?: (event: LiveHelloEvent) => void;
  onLiveUpdate?: (event: LiveUpdateEvent) => void;
  onAlert?: (event: AlertEvent) => void;
  onStatusChange?: (status: LiveSocketStatus) => void;
  /** Maximum reconnect backoff in milliseconds (default 15000). */
  maxBackoffMs?: number;
}

/**
 * Connect to `/ws/v1/live` using same-origin browser session cookies with bounded
 * exponential reconnect. Returns a cleanup function that closes the socket.
 */
export function connectLiveSocket(handlers: LiveSocketHandlers): () => void {
  if (typeof window === 'undefined' || typeof WebSocket === 'undefined') {
    return () => {};
  }

  let closed = false;
  let ws: WebSocket | null = null;
  let retryTimer: ReturnType<typeof setTimeout> | null = null;
  let attempt = 0;
  const maxBackoff = handlers.maxBackoffMs ?? 15_000;
  const url = handlers.url ?? resolveLiveWebSocketURL('/ws/v1/live');

  const connect = () => {
    if (closed) return;
    handlers.onStatusChange?.('connecting');
    try {
      ws = new WebSocket(url);
    } catch {
      handlers.onStatusChange?.('disconnected');
      scheduleReconnect();
      return;
    }

    ws.onopen = () => {
      attempt = 0;
      handlers.onStatusChange?.('connected');
    };

    ws.onmessage = (msg) => {
      const parsed = parseLiveSocketMessage(msg.data);
      if (!parsed) return;
      switch (parsed.type) {
        case 'live.hello':
          handlers.onHello?.(parsed);
          break;
        case 'live.update':
          handlers.onLiveUpdate?.(parsed);
          break;
        case 'alert.event':
          handlers.onAlert?.(parsed);
          break;
      }
    };

    ws.onerror = () => {
      /* onclose handles status & backoff */
    };

    ws.onclose = () => {
      ws = null;
      handlers.onStatusChange?.('disconnected');
      if (!closed) {
        scheduleReconnect();
      }
    };
  };

  const scheduleReconnect = () => {
    if (closed) return;
    const delay = Math.min(1_000 * 2 ** attempt, maxBackoff);
    attempt = Math.min(attempt + 1, 6);
    retryTimer = setTimeout(connect, delay);
  };

  connect();

  return () => {
    closed = true;
    if (retryTimer !== null) {
      clearTimeout(retryTimer);
      retryTimer = null;
    }
    if (ws) {
      try {
        ws.close();
      } catch {
        /* ignore close errors */
      }
      ws = null;
    }
  };
}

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
