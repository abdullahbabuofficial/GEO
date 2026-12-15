/**
 * GEO Sentinel — hand-written TypeScript contracts
 *
 * Canonical HTTP/WS contracts live under:
 *   - contracts/openapi/openapi.yaml
 *   - contracts/asyncapi/asyncapi.yaml
 *   - contracts/schemas/*.json
 *
 * Generated SDK (preferred at runtime):
 *   packages/api-client
 *
 * This module mirrors OpenAPI shapes for Auth, Device, LiveLocation,
 * Geofence, Trip, Alert, TrustAssessment, and AdminHealth so agents can
 * type against docs before codegen lands. Keep in sync with OpenAPI.
 *
 * @note Re-export from generated client when available:
 *   export type * from "../packages/api-client/src/types";
 */

// ---------------------------------------------------------------------------
// Shared
// ---------------------------------------------------------------------------

export type UUID = string;
export type ISODateTime = string;

export type ApiErrorCode =
  | "unauthorized"
  | "forbidden"
  | "step_up_required"
  | "validation_error"
  | "not_found"
  | "conflict"
  | "rate_limited"
  | "idempotency_conflict"
  | "setup_disabled"
  | "upstream_error"
  | "internal_error";

export interface ApiError {
  error: {
    code: ApiErrorCode;
    message: string;
    details?: Record<string, unknown>;
    request_id?: string;
  };
}

/** Mutations should send Idempotency-Key; location GETs must not be cached. */
export interface MutationHeaders {
  "Idempotency-Key": string;
  "X-CSRF-Token"?: string;
}

// ---------------------------------------------------------------------------
// Auth
// ---------------------------------------------------------------------------

export interface PublicKeyCredentialRequestOptionsJSON {
  challenge: string;
  timeout?: number;
  rpId?: string;
  allowCredentials?: Array<{
    type: "public-key";
    id: string;
    transports?: string[];
  }>;
  userVerification?: "required" | "preferred" | "discouraged";
  extensions?: Record<string, unknown>;
}

export interface PublicKeyCredentialCreationOptionsJSON {
  challenge: string;
  rp: { id: string; name: string };
  user: { id: string; name: string; displayName: string };
  pubKeyCredParams: Array<{ type: "public-key"; alg: number }>;
  timeout?: number;
  authenticatorSelection?: Record<string, unknown>;
  attestation?: string;
  excludeCredentials?: Array<{ type: "public-key"; id: string }>;
}

export interface AuthAssertion {
  id: string;
  rawId?: string;
  type: "public-key";
  clientDataJSON: string;
  authenticatorData: string;
  signature: string;
  userHandle?: string;
}

export interface AuthAttestation {
  id: string;
  rawId?: string;
  type: "public-key";
  response: {
    clientDataJSON: string;
    attestationObject: string;
  };
}

export interface AuthSetupRequest {
  bootstrap_token: string;
  display_name: string;
  ceremony_id: string;
  attestation: AuthAttestation;
}

export interface AuthLoginOptionsRequest {
  step_up?: boolean;
}

export interface AuthLoginOptionsResponse {
  options: PublicKeyCredentialRequestOptionsJSON;
  session_challenge_id: UUID;
}

export interface AuthLoginVerifyRequest {
  ceremonyId: UUID;
  assertion: AuthAssertion;
  sessionId?: UUID;
  step_up?: boolean;
}

export interface AuthRecoveryRequest {
  code: string;
}

export interface AuthMeResponse {
  owner_id: UUID;
  display_name: string;
  setup_completed: boolean;
  step_up_active: boolean;
  step_up_expires_at?: ISODateTime;
  theme_preference: "dark" | "light" | "system";
}

export interface AuthSetupStatusResponse {
  setup_required: boolean;
  setup_disabled: boolean;
}

// ---------------------------------------------------------------------------
// Device
// ---------------------------------------------------------------------------

export type DevicePlatform = "android" | "ios" | "web" | "simulator";
export type DeviceStatus = "pending" | "active" | "revoked";

export interface Device {
  id: UUID;
  owner_id: UUID;
  label: string;
  platform: DevicePlatform;
  status: DeviceStatus;
  last_seen_at?: ISODateTime;
  created_at: ISODateTime;
  revoked_at?: ISODateTime;
}

export interface DeviceEnrollStartRequest {
  label: string;
  platform: DevicePlatform;
}

export interface DeviceEnrollStartResponse {
  device: Device;
  enrollment_id: UUID;
  enrollment_code: string;
  expires_at: ISODateTime;
}

export interface DeviceEnrollConfirmRequest {
  enrollment_id: UUID;
  enrollment_code: string;
  device_public_key: string;
}

// ---------------------------------------------------------------------------
// Live location
// ---------------------------------------------------------------------------

export interface LiveLocationPoint {
  device_id: UUID;
  recorded_at: ISODateTime;
  received_at: ISODateTime;
  latitude: number;
  longitude: number;
  accuracy_m?: number;
  speed_mps?: number;
  heading_deg?: number;
  altitude_m?: number;
  stale: boolean;
  expires_at: ISODateTime;
}

export interface LiveLocationResponse {
  generated_at: ISODateTime;
  points: LiveLocationPoint[];
}

/**
 * HTTP note (also in OpenAPI):
 * GET /api/v1/locations/live MUST respond with
 *   Cache-Control: no-store
 */

// ---------------------------------------------------------------------------
// Geofence
// ---------------------------------------------------------------------------

export interface GeoPolygon {
  type: "Polygon";
  coordinates: number[][][];
}

export interface Geofence {
  id: UUID;
  owner_id: UUID;
  name: string;
  description?: string;
  geometry: GeoPolygon;
  center?: { latitude: number; longitude: number };
  radius_m?: number;
  triggers: Array<"enter" | "exit">;
  enabled: boolean;
  created_at: ISODateTime;
  updated_at: ISODateTime;
}

export type GeofenceCreateRequest = Omit<
  Geofence,
  "id" | "owner_id" | "created_at" | "updated_at"
>;

export type GeofenceUpdateRequest = Partial<GeofenceCreateRequest>;

// ---------------------------------------------------------------------------
// Trip
// ---------------------------------------------------------------------------

export type TripStatus = "recording" | "paused" | "stopped";

export interface Trip {
  id: UUID;
  owner_id: UUID;
  device_id: UUID;
  status: TripStatus;
  started_at: ISODateTime;
  ended_at?: ISODateTime;
  distance_m?: number;
  point_count: number;
  retention_until: ISODateTime;
  created_at: ISODateTime;
}

export interface TripPoint {
  time: ISODateTime;
  trip_id: UUID;
  device_id: UUID;
  latitude: number;
  longitude: number;
  accuracy_m?: number;
  speed_mps?: number;
  heading_deg?: number;
  altitude_m?: number;
  recorded_at: ISODateTime;
  received_at: ISODateTime;
}

export interface TripPointsResponse {
  trip_id: UUID;
  points: TripPoint[];
  next_cursor?: string;
}

// ---------------------------------------------------------------------------
// Alert
// ---------------------------------------------------------------------------

export type AlertKind =
  | "geofence_enter"
  | "geofence_exit"
  | "trust"
  | "system";

export type AlertSeverity = "info" | "warning" | "critical";

export interface Alert {
  id: UUID;
  owner_id: UUID;
  device_id?: UUID;
  geofence_id?: UUID;
  kind: AlertKind;
  severity: AlertSeverity;
  title: string;
  body: string;
  payload?: Record<string, unknown>;
  created_at: ISODateTime;
  acked_at?: ISODateTime;
  dismissed_at?: ISODateTime;
}

// ---------------------------------------------------------------------------
// Trust assessment
// ---------------------------------------------------------------------------

export type TrustEvidenceSource = "device_gnss" | "camara" | "heuristics";
export type TrustEvidenceMode = "simulator" | "provider" | "none";

export interface TrustSignal {
  source: TrustEvidenceSource;
  mode: TrustEvidenceMode;
  label: "Simulated" | "Provider" | "Device";
  score: number; // 0..1 advisory
  summary: string;
  observed_at: ISODateTime;
}

export interface TrustAssessment {
  device_id: UUID;
  assessed_at: ISODateTime;
  aggregate_score: number; // 0..1 advisory — never “proof”
  confidence: "low" | "medium" | "high";
  signals: TrustSignal[];
  caveats: string[];
}

// ---------------------------------------------------------------------------
// Admin health
// ---------------------------------------------------------------------------

export type HealthStatus = "ok" | "degraded" | "down";

export interface AdminHealthComponent {
  name:
    | "core-api"
    | "ingest-gateway"
    | "camara-bridge"
    | "postgres"
    | "redis"
    | "camara-upstream";
  status: HealthStatus;
  latency_ms?: number;
  detail?: string;
}

export interface AdminHealth {
  status: HealthStatus;
  checked_at: ISODateTime;
  components: AdminHealthComponent[];
  version?: string;
}

// ---------------------------------------------------------------------------
// Sessions (tracking)
// ---------------------------------------------------------------------------

export interface TrackingSessionStartRequest {
  device_id: UUID;
  record: boolean;
}

export interface TrackingSessionResponse {
  device_id: UUID;
  live: boolean;
  recording: boolean;
  trip_id?: UUID;
  started_at: ISODateTime;
}
