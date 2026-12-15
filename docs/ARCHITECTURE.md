# GEO Sentinel — Architecture

**Status:** Confirmed  
**Stack:** Go services, React PWAs, PostgreSQL/PostGIS/TimescaleDB, Redis (volatile)

---

## 1. Overview

```
┌─────────────┐   ┌─────────────┐   ┌──────────────┐
│ apps/public │   │  apps/user  │   │  apps/admin  │
│  (gate/PWA) │   │   (owner)   │   │  (step-up)   │
└──────┬──────┘   └──────┬──────┘   └──────┬───────┘
       │                 │                 │
       └────────────┬────┴────────┬────────┘
                    │  HTTPS/WSS  │
              ┌─────▼─────────────▼─────┐
              │         Nginx           │
              └─────┬─────────┬─────────┘
                    │         │
         ┌──────────▼──┐  ┌───▼──────────────┐
         │  core-api   │  │ ingest-gateway   │
         │  (REST)     │  │ (WS telemetry)   │
         └──────┬──────┘  └────────┬─────────┘
                │                  │
                │         ┌────────▼────────┐
                │         │ Redis (live TTL)│
                │         └────────┬────────┘
                │                  │
         ┌──────▼──────────────────▼────────┐
         │ PostgreSQL + PostGIS + Timescale │
         └──────────────────▲───────────────┘
                            │
                   ┌────────┴────────┐
                   │  camara-bridge  │◄── CAMARA / simulator webhooks
                   └─────────────────┘
```

---

## 2. Services

### 2.1 `core-api`

| Concern | Detail |
|---|---|
| Role | Authoritative HTTP API for auth, devices, geofences, trips, alerts, consents, admin |
| Port | `:8080` (internal) |
| Stack | Go, Chi, pgx |
| Owns | Session cookies, CSRF, WebAuthn ceremonies, RLS-scoped queries |
| Reads live | Redis (for `/locations/live`) — never writes durable live coords |
| Writes durable | Postgres only |

### 2.2 `ingest-gateway`

| Concern | Detail |
|---|---|
| Role | Device WebSocket ingest; live fan-out; trip point durability |
| Port | `:8081` |
| Stack | Go, Chi/WS |
| Live path | Validate → Redis SET with TTL 90s → WS publish to owner `/ws/v1/live` |
| Trip path | Validate → INSERT `trip_points` → **then** ack (durable commit) |
| Live ack | Volatile accept only (not durability guarantee) |

### 2.3 `camara-bridge`

| Concern | Detail |
|---|---|
| Role | CAMARA webhook ingress, signature verify, dedup, subscription mgmt |
| Port | `:8082` |
| Stack | Go, Chi |
| Auth | Shared secret / signed CloudEvents |
| Dedup | `camara_events_dedup` durable table |
| Output | Trust signals + optional alert enrichment via core domain events |

---

## 3. Data planes

### 3.1 Volatile live state (Redis)

| Key pattern | Value | TTL |
|---|---|---|
| `live:device:{device_id}` | JSON LiveUpdate | **90 seconds** |
| `live:owner:{owner_id}:index` | SET of device IDs | refreshed with writes |
| `sess:ws:{connection_id}` | metadata | connection lifetime |

- No AOF / RDB reliance for live keys in production compose.
- On session stop or device revoke: explicit DEL + publish clear event.
- Expired keys = offline / stale; UI shows `stale-location` before full absence.

### 3.2 Durable state (Postgres / PostGIS / Timescale)

See [DATABASE.md](./DATABASE.md). Highlights:

- RLS by `owner_id` on all owner-scoped tables.
- `trip_points` Timescale hypertable.
- `audit_events` hash chain.
- Encrypted fields for recovery material and sensitive identifiers.

---

## 4. Auth & session model

1. Bootstrap token → `/setup` → create owner + first WebAuthn credential.
2. Login: `POST /api/v1/auth/login/options` → assertion → `POST .../verify` → HttpOnly secure session cookie.
3. CSRF double-submit cookie on mutating browser calls.
4. Admin: additional FIDO2 ceremony; step-up token bound to session (short TTL).
5. Device auth: enrollment-issued device credential (mTLS or signed JWT — implementation detail in services); used only on ingest-gateway.

---

## 5. Sequence diagrams

### 5.1 Owner bootstrap

```mermaid
sequenceDiagram
  actor Owner
  participant Web as apps/public
  participant API as core-api
  participant DB as Postgres

  Owner->>Web: Open /setup with bootstrap token
  Web->>API: GET /api/v1/auth/me (unauth) / setup status
  API-->>Web: setup_required=true
  Owner->>Web: Create passkey (WebAuthn create)
  Web->>API: POST /api/v1/auth/setup
  Note over API: Validate GEO_OWNER_BOOTSTRAP_TOKEN (one-time)
  API->>DB: INSERT owners, webauthn_credentials
  API->>DB: Invalidate bootstrap token
  API-->>Web: 201 + session cookie
  Web->>Owner: Redirect /app
```

### 5.2 Device enroll

```mermaid
sequenceDiagram
  actor Owner
  participant UserApp as apps/user
  participant API as core-api
  participant Device as Enrolling device
  participant Ingest as ingest-gateway
  participant DB as Postgres

  Owner->>UserApp: /app/enroll → start
  UserApp->>API: POST /api/v1/devices/enroll/start
  API->>DB: INSERT devices (pending)
  API-->>UserApp: enrollment_id + code/QR
  Device->>Ingest: Present enrollment code
  Ingest->>API: Internal enroll challenge bind
  Device->>API: POST /api/v1/devices/enroll/confirm
  API->>DB: UPDATE devices SET status=active
  API-->>UserApp: Device active (WS/poll)
  UserApp->>Owner: Device listed under /app/devices
```

### 5.3 Live telemetry

```mermaid
sequenceDiagram
  participant Device
  participant Ingest as ingest-gateway
  participant Redis
  participant LiveWS as Owner /ws/v1/live
  participant Owner as apps/user

  Device->>Ingest: WS /ws/v1/telemetry TelemetryPoint
  Ingest->>Ingest: AuthZ + schema validate
  Ingest->>Redis: SET live:device:{id} EX 90
  Ingest-->>Device: live ack (volatile accept)
  Ingest->>LiveWS: LiveUpdate fan-out
  LiveWS->>Owner: Render map marker
  Note over Redis: Key expires ≤ 90s without refresh
```

### 5.4 Trip record ack

```mermaid
sequenceDiagram
  participant Device
  participant Ingest as ingest-gateway
  participant DB as Postgres (Timescale)
  participant API as core-api
  participant Owner as apps/user

  Owner->>API: POST /api/v1/sessions/start (record=true)
  API->>DB: INSERT trips (recording)
  API-->>Owner: trip_id
  Device->>Ingest: TelemetryPoint with trip_id
  Ingest->>DB: INSERT trip_points (durable)
  DB-->>Ingest: commit OK
  Ingest-->>Device: trip ack (after durable commit)
  Note over Ingest,Device: Live Redis update may still occur separately
```

### 5.5 Geofence alert

```mermaid
sequenceDiagram
  participant Ingest as ingest-gateway
  participant Redis
  participant Geo as geospatial engine
  participant DB as Postgres
  participant Owner as apps/user /ws/v1/live

  Ingest->>Redis: Update live point
  Ingest->>Geo: Evaluate geofences for device
  Geo->>DB: SELECT geofences (RLS)
  alt Enter / Exit transition
    Geo->>DB: INSERT alerts_active
    Geo->>Owner: Alert event
  else No transition
    Geo-->>Ingest: no-op
  end
```

### 5.6 Admin FIDO2 step-up

```mermaid
sequenceDiagram
  actor Owner
  participant Admin as apps/admin
  participant API as core-api
  participant Authenticator as Hardware passkey

  Owner->>Admin: Navigate /admin
  Admin->>API: GET /api/v1/admin/health
  API-->>Admin: 401/403 step_up_required
  Admin->>API: POST /api/v1/auth/login/options (step_up=true)
  API-->>Admin: PublicKeyCredentialRequestOptions
  Admin->>Authenticator: get()
  Authenticator-->>Admin: assertion
  Admin->>API: POST /api/v1/auth/login/verify (step_up)
  API->>API: Bind step-up to session (short TTL)
  API-->>Admin: 200
  Admin->>API: Retry admin request
  API-->>Admin: 200 health payload
```

### 5.7 CAMARA webhook

```mermaid
sequenceDiagram
  participant Carrier as CAMARA / simulator
  participant Bridge as camara-bridge
  participant DB as Postgres
  participant Trust as confidence engine

  Carrier->>Bridge: POST /webhooks/camara (CloudEvent)
  Bridge->>Bridge: Verify signature / secret
  Bridge->>DB: INSERT camara_events_dedup ON CONFLICT skip
  alt Duplicate
    Bridge-->>Carrier: 200 already processed
  else New event
    Bridge->>DB: INSERT camara_subscriptions activity / audit
    Bridge->>Trust: Enrich TrustAssessment
    Bridge-->>Carrier: 200 accepted
  end
```

---

## 6. Frontend apps

| App | Path | Role |
|---|---|---|
| `apps/public` | `/`, `/setup`, `/login`, `/recovery`, `/auth/callback`, `/offline` | Gate + auth |
| `apps/user` | `/app/*` | Owner product |
| `apps/admin` | `/admin/*` | Ops with step-up |
| `apps/mobile/*` | Native shells | Enroll + telemetry (Phase 4+) |

Shared packages: `packages/ui`, `packages/maps`, `packages/api-client`, `packages/config`.

---

## 7. Observability

- OpenTelemetry traces/metrics via OTLP.
- Structured logs **without** coordinates, MSISDN, tokens, or location URLs.
- Health endpoints aggregated at `/api/v1/admin/health`.

---

## 8. Trust boundary summary

| Boundary | Control |
|---|---|
| Browser ↔ Nginx | TLS, HSTS, CSP |
| Nginx ↔ services | Internal network |
| Device ↔ ingest | Device credential + WS |
| Carrier ↔ bridge | Webhook auth + dedup |
| Services ↔ DB | Least-privilege roles + RLS |
| Services ↔ Redis | Live keys only; no secrets in Redis |

---

## 9. Related ADRs

- [ADR-001 WebAuthn](./decisions/ADR-001-webauthn.md)
- [ADR-002 Live Redis TTL](./decisions/ADR-002-live-redis-ttl.md)
- [ADR-003 CAMARA R43](./decisions/ADR-003-camara-r43.md)
- [ADR-004 Monorepo](./decisions/ADR-004-monorepo.md)
- [ADR-005 MapLibre PMTiles](./decisions/ADR-005-maplibre-pmtiles.md)
