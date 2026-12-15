# GEO Sentinel backend audit — 2026-12-15

Audit of the backend on `develop` at `71b4e8a` (PR #2 head: scaffold from PR #1 plus the e2e auth fixes). Documentation only. No application code was changed.

## Executive summary

The Go services boot, `go test`, `go vet`, and `go test -race` pass, and several controls are real (session token hashing, recovery-code hashing, webhook HMAC, live TTL clamp, `Cache-Control: no-store`). They do not yet implement the security and privacy invariants in `docs/PRIVACY.md`, `docs/THREAT_MODEL.md`, and ADR-001.

The highest-risk gap is authentication. `POST /api/v1/auth/login/verify` issues an owner session for any unconsumed ceremony id. It does not check a WebAuthn assertion. The same path marks the session step-up complete, so `GET /api/v1/admin/health` succeeds with no authenticator. That was reproduced in-process against `handlers.NewRouter` (see Method). A second P0 cluster is that Postgres, RLS, consents, and "durable" trip acks are specified and partially schema'd, but the running services keep auth, consents, trips, and webhook dedup in process memory. Compose connects as the Postgres superuser, which bypasses `FORCE ROW LEVEL SECURITY`.

Do not treat this tree as production-ready. The work plan is `docs/pipeline/backend-plan-2026-12-15.md`.

## Method

- Tree: `origin/develop` @ `71b4e8a498e43e6471d5c85e9402dcf1f214c8e1`.
- Read the Go services (`core-api`, `ingest-gateway`, `camara-bridge`, `simulators/camara`), `internal/{auth,confidence,geospatial,privacy,observability}`, SQL migrations, OpenAPI, AsyncAPI, JSON schemas, Compose, Nginx, Helm, and the privacy/architecture docs.
- Ran `go test ./...`, `go vet ./...`, the CI `gofmt -l` check, and `go test -race ./...` on both modules (`go.mod` and `infrastructure/go.mod`). GitHub Actions is blocked by billing, so these ran in this VM. Results are in [Test, vet, race, and soak](#test-vet-race-and-soak).
- Reproduced three behaviors with an in-process HTTP server (`handlers.NewRouter` + `auth.NewMemoryStore`), then deleted the throwaway test so it is not in the tree:
  1. After a valid bootstrap, `POST /api/v1/auth/login/options` with `{}` followed by `POST /api/v1/auth/login/verify` with `{"ceremonyId":"<id>","credentialId":"not-a-real-passkey"}` returned **200**, set `geo_session`, and `GET /api/v1/auth/me` returned `"authenticated":true`.
  2. With that cookie, `login/options` `{"step_up":true}` then `login/verify` with only the new ceremony id returned `"stepUp":true`. `GET /api/v1/admin/health` returned **200**.
  3. A `POST /api/v1/auth/logout` with `Content-Type: application/x-www-form-urlencoded`, both cookies, and **no** `X-CSRF-Token` returned **200**. The same call with `application/json` and no header returned **403** `csrf_required`.
- `make soak` was run in this VM. Outcome is in the soak subsection. No production deploy. CAMARA traffic used the in-repo simulator only (`CAMARA_MODE=simulator`, client id `geo-sim-client`).

Severity:

| Level | Meaning |
|---|---|
| P0 | Authentication bypass, a privacy invariant that does not hold on the live path, or a security control that is on by documentation and off in the default deploy |
| P1 | Exploitable or data-loss gap that needs another condition (network reachability, dev defaults, a second replica) |
| P2 | Correctness, operability, or defense-in-depth gap with a smaller direct impact |
| P3 | Cleanup, dead constants, or hardening that does not change the trust boundary today |

## Findings by severity

### P0

#### F-01 — WebAuthn login and registration do not verify the authenticator

- **Evidence:** `internal/auth/webauthn.go:216-275` (`FinishLogin`) consumes a ceremony and, for a login ceremony, mints a session. It never reads an authenticator assertion, challenge, origin, `rpId`, or signature. `internal/auth/webauthn.go:108-143` (`FinishRegistration`) stores `credentialId` / `publicKey` from the JSON body and, when those are empty or not valid base64, invents a random id and stores the ceremony challenge as the public key. `services/core-api/handlers/auth.go:219-241` decodes only `ceremonyId`, `credentialId`, and `sessionId`. `internal/auth/bootstrap.go:159-185` stores `scaffold-public-key` (or the caller-supplied bytes) and still issues a session; the bootstrap token is checked, the attestation object is not. `contracts/openapi/openapi.yaml:1437-1449` (`AuthLoginVerifyRequest`) requires only `ceremonyId`.
- **Reproduction:** Method item 1. `packages/api-client/src/index.ts:612-629` drops the assertion the login page builds and sends `credentialId` (falling back to the literal `"scaffold"`).
- **Impact:** Anyone who can reach `POST /api/v1/auth/login/options` (unauthenticated) learns a ceremony id and can mint an owner session. No passkey required. Stored credentials are not authenticators, so a later real verification has nothing trustworthy to check.
- **ASVS:** 4.0.3 V2.2.1 (verifier must not accept an authenticator it did not check) and V2.9 (cryptographic authenticator). L2 authentication is not met. ADR-001 and `docs/THREAT_MODEL.md` ("Fake owner login | WebAuthn") are not met.
- **Recommendation:** Verify registration and assertion with a maintained WebAuthn library: challenge binding, origin / `rpId` from `GEO_RP_ORIGINS` / `GEO_RP_ID`, user presence, sign-count, and credential allow-list. Reject empty or client-invented keys. Keep ceremony single-use (already true in `TakeCeremony`, `internal/auth/memory_store.go:257-268`).

#### F-02 — Admin step-up does not require a fresh FIDO2 assertion

- **Evidence:** `internal/auth/webauthn.go:226-245` treats any step-up ceremony plus a session id as success and calls `SetStepUp`. It does not compare `c.OwnerID` to `sess.OwnerID` and does not verify an assertion. `services/core-api/handlers/auth.go:226-228` copies the cookie session id into the request when `sessionId` is empty. `services/core-api/middleware/middleware.go:157-174` only checks `StepUpExpiresAt`. `docs/SPEC.md` (admin section) and `docs/THREAT_MODEL.md` require a fresh FIDO2 step-up.
- **Reproduction:** Method item 2. Admin health returned 200 after a ceremony id alone.
- **Impact:** Any holder of a session cookie (including one minted by F-01) can open `/api/v1/admin/*`.
- **ASVS:** 4.0.3 V2.2.1 and V4.2.1 (sensitive operations require the step-up the product defined).
- **Recommendation:** Step-up finish must verify an assertion for a credential of that owner, bind the ceremony to the cookie session, and refuse a mismatched `sessionId`.

#### F-03 — Postgres auth store is an in-memory stub

- **Evidence:** `internal/auth/postgres.go:12-37` falls back to `NewMemoryStore()` when `DATABASE_URL` is empty, the ping fails, or the `owners` table is missing, and it does so without returning the error. `internal/auth/postgres.go:40-43` and `:69-164` send every method except `GetSetupState` to that memory store. `GetSetupState` (`:55-66`) reads `owners.bootstrap_completed_at`. `MarkSetupCompleted` (`:69-71`) writes memory only. Sessions, credentials, recovery codes, ceremonies, and devices never reach the tables in `database/migrations/002_owners_auth.sql` and `003_devices.sql`.
- **Impact:** Restart drops every session, passkey, recovery code, and device. "Setup is permanent" is not durable. `OpenStore` returns a memory store and a nil pool, with no log, when the ping fails (`internal/auth/postgres.go:22-27`). `Ready` then treats a nil pool as healthy (`services/core-api/main.go:67-70`, `handlers/health.go:12-21`), so `/readyz` is 200 while Postgres is unused. Helm requests 2 core-api replicas (`infrastructure/helm/geo-sentinel/values.yaml:35`), which cannot share the memory store.
- **Runtime (soak):** `DATABASE_URL` was set in the core-api container. After bootstrap, `GET /api/v1/auth/me` returned `setup_completed: true`. Postgres still had one seeded owner with `bootstrap_completed_at` NULL, `sessions` count 0, and `pg_stat_activity` showed no client from core-api. A restart cleared the memory flag: `/me` returned `setup_required: true` and the seeded row was unchanged. The same startup path logged `redis unavailable ... i/o timeout` to `172.18.0.2:6379` and kept serving `/healthz`.
- **ASVS:** 4.0.3 V3.2.1 (session store must be the store the server actually checks) and V2.4 (credential storage). The control fails open into memory.
- **Recommendation:** Implement `PostgresStore` against the migrations. Fail closed when `DATABASE_URL` is set and the schema or ping is unavailable. Do not answer setup-completed from Postgres while issuing sessions from RAM.

#### F-04 — RLS is defined and not enforced on the default connection

- **Evidence:** `database/migrations/009_rls.sql:13-37` enables and **forces** RLS. Policies compare `owner_id` to `current_setting('app.current_owner_id')` (`:5-11`, `:39-103`). A repo-wide search finds no `SET app.current_owner_id` and no `current_owner_id` use in Go. `infrastructure/docker/docker-compose.yml:13` and `:31-34` connect as `POSTGRES_USER` (default `geo`). The official Postgres image makes that user a superuser, and superusers bypass `FORCE ROW LEVEL SECURITY`. `database/fixtures/seed_dev.sql:4-7` says the same thing. The only application DML, `services/core-api/handlers/geofences.go:262-277`, does not set the GUC and ignores the error (`_, _ = a.DB.Exec`). There is no `CREATE ROLE` / `GRANT` / `REVOKE` in the migrations, so the retention functions in `010_retention.sql` are executable by `PUBLIC` (PostgreSQL default).
- **Impact:** The isolation control the schema advertises does not apply to the Compose connection. A future non-superuser role that forgets the GUC will fail closed (no rows). A superuser or `BYPASSRLS` role fails open. `camara_events_dedup` (`009_rls.sql:100-103`) also allows `owner_id IS NULL`, so an unset GUC still matches those rows for any role that is actually subject to RLS.
- **Runtime (soak Postgres):** `SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user` for `geo` returned `t, t`. `SHOW row_security` was `on`, `current_setting('app.current_owner_id', true)` was empty, and `SELECT id, display_name FROM owners` still returned the seeded Dev Owner. RLS did not hide the row.
- **ASVS:** 4.0.3 V4.1.1 (access control on the server) and V4.1.3 (least privilege).
- **Recommendation:** Create a non-superuser, non-`BYPASSRLS` application role. `SET LOCAL app.current_owner_id` inside the request transaction. `REVOKE EXECUTE` on `retention_purge_*` from `PUBLIC` and grant it only to a maintenance role. Split geofence writes so a failed insert is not discarded.

#### F-05 — Consents are not enforced on live location, trips, or CAMARA

- **Evidence:** `services/core-api/handlers/consents.go:22-121` reads and writes `ResourceStore`, which is an in-memory map (`services/core-api/handlers/resources.go:8-15`). Nothing in `services/ingest-gateway/telemetry.go:99-155`, `services/core-api/handlers/location.go:90-104`, `services/core-api/handlers/sessions.go:92-134`, or `services/core-api/handlers/trust.go:21-42` reads a consent. Revoke (`consents.go:102-121`) does not delete `live:device:*`. The SQL model is different again: `database/migrations/006_alerts_consents.sql:35-47` is per device and `scope`, not the owner-level purposes the handler accepts (`live_tracking`, `trip_recording`, `camara_enrichment`, …). `docs/PRIVACY.md:11` and `:57-68` say those purposes gate processing and that revoke clears live keys and rejects new trip points.
- **Impact:** Revoking consent in the API does not stop ingest, live reads, trip recording, or simulator enrichment. The privacy invariant is documentation-only.
- **ASVS:** 4.0.3 V8.3.1 (sensitive data processed only for an allowed purpose) together with the product privacy spec.
- **Recommendation:** Persist consents in Postgres (one shape, shared by SQL and the API). Check `live_tracking` before Redis writes and live reads, `trip_recording` before any durable append, and `camara_enrichment` before evidence ingest. On revoke, delete that device's live key and stop recording.

#### F-06 — A "durable" trip ack is an in-memory append

- **Evidence:** `services/ingest-gateway/main.go:45` always uses `NewMemoryTripStore()`. `services/ingest-gateway/tripstore.go:27-42` appends under a mutex and returns nil. `services/ingest-gateway/telemetry.go:122-155` writes Redis first, broadcasts, then appends to memory, then returns `Mode: "durable"`. `contracts/asyncapi/asyncapi.yaml:6-12` says a trip ack is sent only after a commit to Postgres/Timescale. `services/core-api/handlers/sessions.go:92-134` starts a tracking session and a trip row in another process-local map. It never calls ingest, so the gateway's recording flag stays off unless something hits the unauthenticated recording routes (F-08).
- **Impact:** Clients that trust `mode: "durable"` will drop their retry buffer. A restart deletes the points. Live state is also written before the append, so a failed append has already published a location the ack then rejects.
- **Recommendation:** Append to `trip_points` in a transaction, ack `kind: trip` only after commit, and make the write idempotent on `(trip_id, device_id, seq)` or `idempotency_key`. Drive recording from `POST /api/v1/sessions/start`, not from a side channel.

### P1

#### F-07 — CSRF is not enforced for non-JSON mutating requests

- **Evidence:** `services/core-api/middleware/middleware.go:87-105`. A mismatch is rejected only when the header is non-empty. A missing header is rejected only when `Content-Type` contains `application/json` **and** the CSRF cookie was sent. Other content types with both cookies and no header proceed. Session and CSRF cookies are `SameSite=Lax` (`middleware.go:204-217`), which blocks cross-site form posts in current browsers. Same-site form posts are not blocked.
- **Reproduction:** Method item 3. Form logout returned 200. JSON without the header returned 403.
- **Impact:** A same-site page can submit a form that carries the session cookie and changes state. The JSON path the `api-client` uses (`csrf: true`) is enforced.
- **ASVS:** 4.0.3 V3.5.1 and V3.5.2 (CSRF defense on every state-changing request, not only JSON).
- **Recommendation:** Require a matching `X-CSRF-Token` for every mutating method once the CSRF cookie exists, regardless of `Content-Type`. Keep `SameSite=Lax`.

#### F-08 — Ingest device auth is not the enrollment credential, and recording routes are open

- **Evidence:** Enrollment returns a one-time `device_token` (`internal/auth/devices.go:81-124`) and will invent a public key when the body is empty or not base64 (`:98-101`). Ingest never reads that token. `services/ingest-gateway/main.go:32` loads `INGEST_DEVICE_SECRETS` (`id:secret` pairs). `services/ingest-gateway/server.go:79-89` checks the HMAC over an **empty** body at upgrade time. Later frames (`:103-127`) are not signed. `services/ingest-gateway/server.go:172-191` starts and stops recording with no authentication. Nginx exposes that surface: `infrastructure/nginx/nginx.conf:97-104` strips `/ingest/` and proxies to the gateway, and `:116-128` proxies `/ws/`.
- **Impact:** Knowledge of the static secret (Compose default `soak-device:soak-secret`, `docker-compose.yml:86`) lets a caller open a socket and inject locations for the rest of the connection. Anyone who can reach the gateway can flip recording on and force the "durable" path in F-06. Stolen handshake headers replay until the 5-minute skew window ends (`services/ingest-gateway/auth.go:64-76`).
- **ASVS:** 4.0.3 V4.1.1 and V4.1.5.
- **Recommendation:** Bind the ingest secret to the enrolled device, sign each frame (or the seq + coordinates), reject revoked devices, and remove or authenticate `/v1/devices/{id}/recording/*`.

#### F-09 — Dev live token is a wildcard, and soak publishes Redis and Postgres on all interfaces

- **Evidence:** `services/ingest-gateway/main.go:34-40` installs `dev-live-token` → `*` when `INGEST_LIVE_TOKENS` is empty and `GEO_ENV` is not production. Compose sets the variable anyway: `infrastructure/docker/docker-compose.yml:87` defaults `INGEST_LIVE_TOKENS` to `dev-live-token:*`. `services/ingest-gateway/auth.go:105-117` maps that bearer token to scope `*`, and `hub.go:45-48` then fans out every device. `infrastructure/docker/docker-compose.soak.yml:11-37` publishes Postgres `5432`, Redis `6379`, and the service ports as `5432:5432` (all interfaces). The file header says "localhost". Redis has no `requirepass` (`docker-compose.yml:46-48`). Postgres uses `geo` / `geo_dev_change_me` and `sslmode=disable` (`docker-compose.yml:13`, `:34`).
- **Impact:** On the soak stack, `Authorization: Bearer dev-live-token` subscribes to every live coordinate, and unauthenticated Redis on the host interface can read `live:device:*` directly. This is the development stack, and it is the one `make soak` starts.
- **ASVS:** 4.0.3 V4.1.3 and V8.3.4 (location data not exposed by default).
- **Recommendation:** Bind published ports to `127.0.0.1`. Require a Redis password even locally. Do not default a wildcard live token in Compose. Outside development, authorize `/ws/v1/live` with the owner session.

#### F-10 — OpenAPI, AsyncAPI, and the handlers disagree

- **Evidence:**
  - Implemented, not in `contracts/openapi/openapi.yaml` (path search): `GET /api/v1/sessions`, `DELETE /api/v1/sessions/{id}`, `POST /api/v1/sessions/rotate` (`routes.go:62-70`); `GET /api/v1/locations/devices/{id}` (`routes.go:88`); `GET /api/v1/trust` (`routes.go:91-95`); `POST /api/v1/auth/register/options|verify` and the `/auth/webauthn/*` aliases (`routes.go:47-53`).
  - Specified and not enforced: `Idempotency-Key` is only a CORS allow-list entry (`routes.go:29`). No handler reads it. OpenAPI login verify documents **429** (`openapi.yaml:128-129`); there is no limiter. `GET /metrics` is scraped (`infrastructure/monitoring/prometheus.yml:17-31`) and is not routed.
  - Response shape: OpenAPI `authLoginVerify` 200 is `AuthMeResponse` (`openapi.yaml:116-125`), which requires `owner_id`, `display_name`, `setup_completed`, `step_up_active`, `theme_preference` (`:1458-1461`). The handler returns `sessionId`, `expiresAt`, `stepUp` (`handlers/auth.go:237-241`). The TypeScript client matches the handler (`packages/api-client/src/index.ts:618-629`), not the schema.
  - AsyncAPI ack is `{type: telemetry.ack, kind: live|trip, device_id, seq, server_time}` (`contracts/asyncapi/asyncapi.yaml:132-158`). The gateway sends `{ok, mode, message, error}` (`services/ingest-gateway/telemetry.go:31-37`). Live fan-out is a Redis snapshot (`lat`/`lon`/`updated_at`, `telemetry.go:39-48`), not `LiveUpdate.json` (`type: live.update`, `event`, `server_time`, `expires_at`). AsyncAPI says the live channel "Requires owner session" (`asyncapi.yaml:46-50`); the gateway uses a static bearer map.
  - `contracts/schemas/TelemetryPoint.json:8-15` requires `seq` and bounds latitude/longitude. `HandleTelemetry` does not read `seq`, `idempotency_key`, `speed_mps`, `heading_deg`, or `altitude_m`, and it accepts any float except the pair `0,0` (`telemetry.go:103-105`).
- **Impact:** Generated clients, the device, and the web app can disagree about auth, acks, and live messages. The UX client already special-cases the flat login options and the stripped assertion. Details for the UX team are in [API contract changes](#api-contract-changes-the-frontendux-team-must-coordinate).
- **Recommendation:** Make the spec match the handler where the client already shipped, and change the handler only behind an explicit contract revision (WP-07 in the plan).

#### F-11 — Go models, SQL, and the one Postgres write do not match

- **Evidence:** `internal/auth/types.go:45-57` has `StepUpExpiresAt` and `RefreshTokenHash`. `database/migrations/002_owners_auth.sql:51-61` has neither column (it has `user_agent` and `ip_hash` as plaintext / hash columns the Go type does not write). Device SQL uses `name` and `enrollment_state` (`003_devices.sql:11-26`); the Go device uses `Label` and `Status` `pending|active|revoked` (`types.go:84-105`). Consent SQL is `(owner_id, device_id, scope)` (`006_alerts_consents.sql:35-47`); the API is owner + `purpose` (`consents.go:11-20`). `persistGeofence` (`geofences.go:262-277`) inserts `shape` but not `geom`. A polygon then fails `geofences_polygon_check` (`004_geofences.sql:23-26`). The error is ignored, so the API returns success and Postgres does not have the fence. Circle rows can succeed only because the connection bypasses RLS (F-04); `ST_MakePoint($6, $5)` is longitude, latitude, which is the right PostGIS order.
- **Impact:** The schema cannot round-trip the structs the handlers use. Polygon geofences silently disappear from Postgres. Seed data (`seed_dev.sql`) matches the SQL column names, not the Go structs, so it does not populate the store the API reads.
- **Recommendation:** One migration that adds the missing session columns (or drops the unused Go fields), aligns device and consent names, and persists polygon `geom`. Surface insert errors to the client.

#### F-12 — Retention jobs are unsafe and never scheduled

- **Evidence:** `database/migrations/010_retention.sql:19-64`. `retention_purge_trip_points` and `retention_purge_audit_events` are `SECURITY DEFINER` and run `SET LOCAL row_security = off`. The audit function `ALTER TABLE audit_events DISABLE TRIGGER audit_events_no_update` for the delete. Nothing in Compose, Helm, or Go calls these functions. Defaults are 7 days (points) and 90 days (audit), matching `docs/PRIVACY.md:100-107`. `internal/privacy/retention.go:13-17` instead declares a 30-day trip minimum and a 365-day audit minimum, and no service reads those constants. `services/core-api/handlers/admin.go:90-94` reports `audit_retention_days: 90` while the privacy helper says 365.
- **Impact:** Points and audit rows are kept forever, because they are also not written (F-03, F-06). If the functions are granted to the application role later, any caller can delete every trip point and, during the trigger window, the append-only audit chain (`007_audit.sql:22-36`) is off. `SET row_security = off` only works for a superuser or `BYPASSRLS` owner; a non-bypass function owner will error or delete nothing.
- **Runtime (soak Postgres):** `retention_purge_trip_points(7)` ran as `geo` and returned 0. `pg_proc.prosecdef` is true for all three purge functions, and `has_function_privilege('public', 'retention_purge_trip_points(integer)', 'EXECUTE')` is true. The default grant is not theoretical.
- **ASVS:** 4.0.3 V4.1.3. Privacy spec retention is unmet.
- **Recommendation:** `REVOKE` from `PUBLIC`. Run the purge as a maintenance role on a schedule. Do not disable the audit trigger in a window other sessions can use; delete via a narrowly granted definer path. Delete the contradictory Go constants or make them the configured floor the job reads.

#### F-13 — Geofence enter/exit is never evaluated

- **Evidence:** `DetectTransition` is only referenced inside `internal/geospatial` (`geofence.go:46-74` and its tests). Ingest does not import `geospatial`. Alerts are served from the memory `ResourceStore` (`handlers/alerts.go` via `routes.go:116-122`) and are not created from telemetry. `docs/PRIVACY.md` and the alert enum in `006_alerts_consents.sql:3-11` expect `geofence_enter` / `geofence_exit`.
- **Impact:** Creating a geofence does not produce enter/exit alerts or live `alert.event` frames (`asyncapi.yaml:214-241`).
- **Recommendation:** On each accepted point, load the owner's active fences, run `DetectTransition`, and persist an alert. Do this after consent checks (F-05).

#### F-14 — Helm and Compose are not a production deploy of this code

- **Evidence:** `infrastructure/helm/geo-sentinel/templates/core-api.yaml:24-54` sets a secret `DATABASE_URL` and resource limits, and it sets no readiness or liveness probe. The ingest template (`ingest-gateway.yaml:24-54`) is the same, and `REDIS_URL` is a plain env value (`:47-48`), not a secret. `values.yaml:35` and `:54` set `replicaCount: 2` for core-api and ingest while state is in memory (F-03, F-06). Ingress sends `/ws` to **core-api** (`values.yaml:109-111`); core-api has no `/ws` route. Nginx sends `/ws/` to ingest (`nginx.conf:116-118`). There is no migration Job. `core-api` shuts down on `SIGTERM` (`services/core-api/main.go:95-104`). Ingest does not: `services/ingest-gateway/main.go:54-57` blocks on `ListenAndServe` with no `ReadHeaderTimeout`. Camara-bridge starts a server and never calls `Shutdown` on a signal (`services/camara-bridge/main.go:23-40`).
- **Impact:** A Helm install of this chart will not become ready in the probe sense, will 404 owner live sockets, will split sessions across two pods, and will drop in-flight telemetry on kill. Compose healthchecks exist (`docker-compose.yml:68-73` and the ingest/bridge equivalents) and are the path `make soak` uses.
- **Recommendation:** Probes on `/healthz` and `/readyz`, a migrate Job, `/ws` to ingest, one replica until F-03 and F-06 are shared storage, and graceful shutdown with header timeouts on ingest and the bridge.

#### F-15 — CAMARA webhook dedup is check-then-act and not durable

- **Evidence:** `services/camara-bridge/webhook.go:63-135` calls `Exists`, ingests, then `Mark`. `services/camara-bridge/dedup.go:34-57` is an in-memory map; the two calls do not hold one lock across the ingest. `services/camara-bridge/main.go:15` always constructs `NewMemoryEventDeduper`. `PostgresEventDeduper.Exists` always returns false (`dedup.go:83-88`). HMAC verification itself is sound: `webhook.go:169-188` requires `sha256=` and uses `hmac.Equal`; an empty secret returns 503 (`:26-31`). `config.go:29-35` does not embed a production webhook secret. Simulator credentials default to `geo-sim-client` / `geo-sim-secret` (`config.go:34-35`), which are the local stub, not a carrier.
- **Impact:** Two concurrent deliveries of the same event id can both pass `Exists` and both be stored. A restart accepts the event again. Evidence is also only kept in memory (`evidence.go:27-53`), so trust scoring never sees carrier events after a restart (and `trust.go` does not read the sink anyway).
- **Recommendation:** Insert the event id into `camara_events_dedup` with a primary key and treat a unique violation as a duplicate, in the same transaction as the evidence write. Do not ship `Exists` that always returns false.

### P2

#### F-16 — Logs, metrics, and traces are not wired, and the audit chain is never written

- **Evidence:** `internal/observability/observability.go:12-16` builds a redacting `slog` handler. Core-api and ingest use `log.Printf` (`services/core-api/main.go`, `services/ingest-gateway/main.go`). Camara-bridge uses a plain JSON handler (`services/camara-bridge/main.go:12`) and does not wrap `RedactingHandler`. The redactor only rewrites attribute **keys** (`observability.go:27-41`); a coordinate inside the message string is kept. No Go file imports an OpenTelemetry SDK. `OTEL_EXPORTER_OTLP_ENDPOINT` is set in Compose (`docker-compose.yml:16`) and the collector config exists, but the processes do not export. Prometheus scrapes `/metrics` (`prometheus.yml:17-31`); the routers do not serve it. `AdminAudit` returns `"events": []` and `"chain_status": "unverified"` (`handlers/admin.go:72-77`). No Go code inserts into `audit_events`. Current service logs that were read do not print coordinates; the gap is that the redactor is not on the path, so the next log line is unprotected. `evidence.go:47-52` logs event id and type, not the phone number. Webhook handling replaces a phone with `device:<truncated event id>` (`webhook.go:98-102`).
- **Impact:** The privacy logging rule (`docs/PRIVACY.md:81-88`) is not enforced by the logger. Dashboards and the admin audit page stay empty. Incidents will not have a hash chain to verify.
- **ASVS:** 4.0.3 V7.1.1 and V8.3.4.
- **Recommendation:** Use `observability.NewLogger` in every process, redact message text with `privacy.RedactString`, add Prometheus handlers that do not label coordinates, and append audit rows (with the hash chain) for auth, consent, device revoke, and admin reads.

#### F-17 — Live WebSocket has no read deadline; request bodies are unbounded in the handler

- **Evidence:** Telemetry sets a 120s read deadline (`server.go:97-108`). The live socket read loop (`server.go:162-168`) does not. `decodeJSON` (`handlers/api.go:82-86`) decodes the full body with no `MaxBytesReader`. Nginx sets `client_max_body_size 1m` (`nginx.conf:20`), which does not apply to the soak ports that bypass Nginx. Ingest recording uses `io.LimitReader(..., 1<<20)` (`server.go:177`). The webhook uses `LimitReader` of 1 MiB (`webhook.go:34`). Core-api does not.
- **Impact:** A live client that never reads or writes holds a goroutine. A direct caller of core-api can send a large JSON body.
- **Recommendation:** The same read deadline (and ping) on `/ws/v1/live`. `http.MaxBytesReader` in `decodeJSON`.

#### F-18 — Session cookie flags are short of ASVS cookie L2, and recovery has no throttle

- **Evidence:** `middleware.go:204-217` sets `HttpOnly`, `SameSite=Lax`, and `Secure` only when `GEO_COOKIE_SECURE` is true or `GEO_ENV` is `production`/`prod` (`:189-201`). There is no `__Host-` prefix. Soak sets `GEO_ENV=development` and speaks HTTP, so `Secure` is correctly off **there**; a TLS deploy that forgets `GEO_ENV` will also omit `Secure`. `POST /api/v1/auth/recovery` (`handlers/auth.go:268-285`) has no failure counter. Recovery codes are 10 random bytes, bcrypt-hashed (`internal/auth/crypto.go:15-18`, `:66-83`), so online guessing is not practical, but ASVS still asks for anti-automation on the recovery endpoint. OpenAPI advertises 429 and the server never returns it (F-10).
- **ASVS:** 4.0.3 V3.4.1 (`Secure`), V3.4.2 (`HttpOnly`, met), V3.4.3 (`SameSite`, met), V3.4.4 (`__Host-` prefix, not met), V2.2.1 (recovery throttle).
- **Recommendation:** `__Host-geo_session` in production, `Secure` whenever the public URL is HTTPS, and a small lockout on recovery failures. Do not turn `Secure` on for the HTTP soak port.

#### F-19 — `chi` RealIP trusts forwarded headers

- **Evidence:** `services/core-api/handlers/routes.go:20` uses `chimw.RealIP` before any trusted-proxy check. Nginx **appends** `X-Forwarded-For` (`nginx.conf:92`). Camara admin loopback bypass uses `RemoteAddr`, not that header (`services/camara-bridge/server.go:65-93`), so it is not spoofable through the header. Nothing else in the reviewed handlers authorizes from the client IP.
- **Impact:** Low today. If a later control uses `r.RemoteAddr` after `RealIP`, clients can spoof it.
- **ASVS:** 4.0.3 V11.1.4 (trusted proxy configuration) if that chapter is in scope for the deploy; otherwise treat as defense in depth.
- **Recommendation:** Configure chi's trusted proxies to the Nginx hop only, or stop rewriting `RemoteAddr`.

#### F-20 — `FIELD_ENCRYPTION_KEY` is displayed and never used

- **Evidence:** `handlers/admin.go:96-99` reports whether the variable is non-empty. No other Go file reads `FIELD_ENCRYPTION_KEY`. `msisdn_enc` exists on `devices` (`003_devices.sql:20`) and is never written. Grafana's Compose default password is `admin` (`docker-compose.yml:211-212`).
- **Impact:** Operators can believe field encryption is active. It is not. Device phone numbers are not stored, which is the right minimization outcome, but the column and the admin flag overclaim.
- **Recommendation:** Encrypt `msisdn_enc` with the key when a phone is stored, or remove the column and the admin flag until then. Change the Grafana default before any non-local deploy.

### P3

#### F-21 — The coordinate pair 0,0 is rejected

- **Evidence:** `services/ingest-gateway/telemetry.go:103-105` rejects the point when both components are zero after alias normalization. That also rejects a genuine fix at Null Island, and it does not reject `latitude: 999`.
- **Recommendation:** Validate against the schema bounds (−90..90, −180..180) and allow 0,0.

#### F-22 — `X-Request-ID` is reflected from the client

- **Evidence:** `services/core-api/middleware/middleware.go:23-34` copies `X-Request-ID` onto the response when the client sends one.
- **Impact:** Log injection if that value is later written to a log line. It is not written today.
- **Recommendation:** Generate the id in the server. Echo a client id only after a length and charset check.

#### F-23 — Migration runner has no lock and no down scripts

- **Evidence:** `scripts/migrate.go:72-104` applies each file in its own transaction and records the filename. Two overlapping `up` runs can both see a file as pending. There is no `pg_advisory_lock`, no checksum of applied SQL, and no `*_down.sql`. `CREATE TABLE IF NOT EXISTS` in the migrations makes a re-run look successful even when an edited file does not match what was applied.
- **Recommendation:** Take a transaction-scoped advisory lock around `up`. Store a sha256 of the file. Add down migrations only where they are safe (RLS and grants); do not pretend the audit table is reversible without a restore.

#### F-24 — `gofmt` is not clean, so the CI format check fails

- **Evidence:** The workflow command `gofmt -l` on `go list -f '{{.Dir}}' ./...` reports `services/camara-bridge/config.go:26-28`, `services/core-api/handlers/auth.go:26-33`, and `services/core-api/handlers/consents.go:11-19`. Alignment around a comment does not match gofmt. `go vet ./...` is clean.
- **Recommendation:** Run `gofmt -w` on those three files in the first code PR. This audit did not, because application code was out of scope.

### What is already in good shape

- Session tokens are 32 bytes from `crypto/rand`, stored as SHA-256 (`internal/auth/crypto.go:30-49`). The cookie is `HttpOnly` (`middleware.go:213`).
- Bootstrap uses `subtle.ConstantTimeCompare`, rejects an empty token, and rejects a production token shorter than 16 bytes (`internal/auth/bootstrap.go:132-138`).
- Recovery codes are bcrypt hashes and single-use (`memory_store.go:150-165`).
- Ceremony ids are single-use and expiry-checked (`memory_store.go:257-268`).
- JSON CSRF with the cookie and no header is rejected (reproduction 3).
- Webhook HMAC fails closed, and the bridge does not default a production secret (`webhook.go:169-188`, `config.go:29-31`).
- Ingest clamps live TTL to 90s (`internal/privacy/retention.go:23-35`, called from `telemetry.go:106`). Compose Redis disables AOF (`docker-compose.yml:46-48`).
- Location and ingest responses set `Cache-Control: no-store` (`location.go:49-50`, `server.go:47-51`).
- The webhook does not log MSISDN (`webhook.go:98-102`). Evidence logs omit coordinates (`evidence.go:47-52`).
- Helm's pod security context is non-root, read-only root, and drops all capabilities (`values.yaml:119-129`).
- Geofence SQL parameters are placeholders, not string concatenation (`geofences.go:262-277`).
- Confidence scoring stays advisory and does not accuse spoofing when carrier data is missing (`internal/confidence/assess.go:40-42`). The library is fine; it is the trust handler that never feeds it carrier evidence (F-15).

## API contract changes the frontend/UX team must coordinate

These are the behavior and schema differences that will break or confuse the web and device clients. Work-package ids point at `docs/pipeline/backend-plan-2026-12-15.md`.

| # | Topic | What the client does today | What has to change | Package | Compatibility |
|---|---|---|---|---|---|
| UX-1 | Login and step-up finish | `loginFinish` sends `ceremonyId` and `credentialId` and **drops** `assertion` (`packages/api-client/src/index.ts:612-629`). OpenAPI `AuthLoginVerifyRequest` matches that (`openapi.yaml:1437-1449`). | Finish must send the authenticator assertion (`id`, `rawId`, `clientDataJSON`, `authenticatorData`, `signature`, `type`). Scaffold ids and `"scaffold"` will 401. Step-up must send the same assertion plus the cookie session. | WP-01 | **Breaking.** Ship the client in the same release. Keep the field name `ceremonyId`. |
| UX-2 | Login verify response | Handler and client use `{sessionId, expiresAt, stepUp}`. OpenAPI says `AuthMeResponse`. | Change the **spec** to the handler shape. Do not switch the handler to `AuthMeResponse` unless the client is updated to stop requiring `sessionId`. | WP-07 | Spec-only if the handler stays. Breaking if the handler is "fixed" to the spec. |
| UX-3 | Telemetry ack | Gateway sends `{ok, mode: "volatile"\|"durable"\|"cleared", message, error}`. | AsyncAPI `telemetry.ack`: `{type, kind: "live"\|"trip", device_id, seq, server_time, trip_id?}`. A `trip` ack will mean a Postgres commit (F-06). | WP-04 | **Breaking** for any parser of `ok` / `mode`. Recommend one release that emits both shapes, then remove the old fields. |
| UX-4 | Live WebSocket payload and auth | Fan-out is `{device_id, lat, lon, accuracy_m, observed_at, updated_at, mocked}`. Auth is `Authorization: Bearer <token>`, and Compose's token is `dev-live-token` for every device. | `LiveUpdate.json`: `{type: "live.update", event, server_time, latitude, longitude, expires_at, recorded_at}`. Auth becomes the owner session cookie. `live.hello` will actually be sent. | WP-06 | **Breaking** for the map client and for any soak harness using `dev-live-token`. |
| UX-5 | Consent errors | Revoke succeeds and processing continues. Purposes are owner-level strings. | Ingest and `POST /sessions/start` return `consent_denied` (already an AsyncAPI error code, `asyncapi.yaml:183`). Live points disappear when consent is revoked. The JSON may gain `device_id` if the API aligns with SQL (F-11). | WP-03, WP-08 | Additive error code. A required `device_id` on consent writes is **breaking**. |
| UX-6 | CSRF on non-JSON | JSON mutations already send `X-CSRF-Token` when `csrf: true`. | Every state-changing method, including form posts, will require the header. | WP-05 | No change for the current `api-client` JSON calls. Breaking for a form or a raw `fetch` that omits the header. |
| UX-7 | Routes the spec omits | The client can already call session list/revoke/rotate, trust, per-device live, and WebAuthn aliases. | Add them to OpenAPI. Do not delete the routes in a cleanup. | WP-07 | None if the routes stay. Breaking if they are removed. |
| UX-8 | `Idempotency-Key` | The client sends `idempotent: true` on several auth calls. The server ignores the header. | Either implement it or stop documenting it. Until then, retries of `POST /geofences` create a second fence, and a second `login/verify` fails because the ceremony was consumed. | WP-07 | No immediate client change. Do not rely on the header. |
| UX-9 | Telemetry required fields | Gateway accepts a point without `seq`. | Enforcing `TelemetryPoint.json` will reject frames that omit `seq` or send latitude outside −90..90. | WP-12 | **Breaking** for a device firmware that omits `seq`. |
| UX-10 | Alerts on the live socket | No `alert.event` frames are sent. | After geofence evaluation, the live socket will emit `alert.event`. | WP-09 | Additive. The map should ignore unknown `type` values until it renders them. |
| UX-11 | Setup and login when Postgres is required | A database outage silently uses memory and login appears to work. | Fail closed (503) when `DATABASE_URL` is set and Postgres is down. Sessions will survive restarts. | WP-02 | Behavior change. The login UI should show a service error instead of a passkey error. |

`PATCH /api/v1/auth/me` **is** in the spec (`openapi.yaml:189-212`). It is not one of the missing routes.

## Test, vet, race, and soak

Commands ran in this VM on 2026-12-15. GitHub Actions did not run (billing).

### `go test ./...` (module `github.com/abdullahbabuofficial/GEO`)

Pass. Go 1.23.4.

| Package | Result |
|---|---|
| `internal/auth` | ok |
| `internal/confidence` | ok |
| `internal/geospatial` | ok |
| `internal/observability` | ok |
| `internal/privacy` | ok |
| `services/camara-bridge` | ok |
| `services/core-api` | no test files |
| `services/core-api/middleware` | no test files |
| `services/core-api/handlers` | ok (~4.6s first run, ~58s under `-race`) |
| `services/ingest-gateway` | ok |
| `simulators/camara` | ok |
| `tests/integration` | ok |
| `scripts` | no test files |

The handler tests exercise the scaffold (bootstrap-once, device revoke). They do not assert that a login without an assertion is rejected, which is why F-01 is green in CI.

### `go vet ./...`

Pass, no diagnostics.

### `gofmt -l` (the CI lint-go check)

Fail. See F-24. Three files.

### `go test -race ./...`

- Module `github.com/abdullahbabuofficial/GEO`: **pass**, exit 0, after the throwaway reproduction test was removed. No data race reported.
- Module `github.com/abdullahbabuofficial/GEO/infrastructure` (`infrastructure/go.mod`): **no Go packages**. `go test -race ./...` prints `matched no packages` and exits 1. There is nothing to race-detect in that module.

### Soak

`make soak` uses `infrastructure/docker/docker-compose.yml` plus `docker-compose.soak.yml`. This VM had no Docker daemon at the start of the audit. Docker 29.1.3 was installed and `dockerd` was started here so the stack could run. A local `.env` (gitignored) was created from `.env.example` with a generated `GEO_OWNER_BOOTSTRAP_TOKEN`. CAMARA mode stayed `simulator`.

Results are filled in the subsection below once the stack finishes. If a step failed, the log excerpt is quoted there rather than summarized away.

Docker was not installed on this VM. Docker 29.1.3 and the Compose plugin were installed, and `dockerd` was started, so the stack could actually run. A gitignored `.env` was copied from `.env.example` with a generated `GEO_OWNER_BOOTSTRAP_TOKEN`. `CAMARA_MODE` stayed `simulator`.

### First `make soak` — failed at migrate

Postgres and Redis containers started and became healthy. `make migrate` then failed:

```text
migrate: connect: failed to connect to `user=geo database=geo_sentinel`:
  127.0.0.1:5432 (localhost): read: connection reset by peer
make: *** [Makefile:82: soak] Error 2
```

The PostGIS entrypoint starts a temporary server, `pg_isready` on the container's Unix socket succeeds, PostGIS init shuts that server down (`received fast shutdown request` in the Postgres log at 07:25:02 UTC), and the real server comes up a fraction of a second later. `Makefile:80-88` treats the first `pg_isready` as "ready" and runs migrate against the published port during that restart. Exit code 2. No API container was built on this attempt.

### Second attempt — migrate, seed, images, `soak.sh`

After the real server was accepting connections:

| Step | Result |
|---|---|
| `go run ./scripts/migrate.go up` | All 10 files applied (`001` through `010`) |
| `migrate.go status` | All 10 `applied` |
| `database/fixtures/seed_dev.sql` | Loaded (owner, device, consent, geofence, camara subscription) |
| Image build and `compose up` of core-api, ingest-gateway, camara-bridge, camara-simulator | Exit 0 |
| Container healthchecks | All six containers `healthy`: postgres, redis, core-api, ingest-gateway, camara-bridge, camara-simulator |
| Host `GET /healthz` | 200 on `:8080`, `:8081`, `:8082`, `:8090` |
| `scripts/soak.sh` | Exit 0. Bootstrap, device enroll, simulator `POST /simulate/device-location`, and Redis key expiry (TTL 3s, key gone after 5s) all printed OK |

`geo` is a superuser with `BYPASSRLS` (F-04). `retention_purge_trip_points(7)` executed as that user (F-12). Published ports are `0.0.0.0`, not localhost (F-09): Postgres 5432, Redis 6379, core-api 8080, ingest 8081, bridge 8082, simulator 8090.

What the green `soak.sh` did **not** prove:

- core-api never held a Postgres session. Bootstrap lived in memory. Restarting the container flipped `/api/v1/auth/me` from `setup_completed: true` back to `setup_required: true` while the seeded owner row stayed `bootstrap_completed_at` NULL and `sessions` stayed 0 (F-03).
- `/readyz` returned `{"status":"ready"}` in that state, because a nil pool skips the ping (`main.go:67-70`).
- core-api logged `redis unavailable at startup ... dial tcp 172.18.0.2:6379: i/o timeout` on both the first start and a restart a minute later. `wget` from the core-api container to `redis:6379` and `postgres:5432` exited 4 (network failure). The host could `PING` Redis on `127.0.0.1:6379` and get `PONG`. On this VM the published ports work and the compose bridge between containers did not complete a TCP handshake within the 2s startup budget. Ingest does not ping Redis before serving, so its healthcheck stays green either way.
- `POST /v1/devices/soak-device/recording/start` with no credential returned **200** `{"ok":true,"trip_id":"..."}` (F-08).

Nginx, Prometheus, Grafana, and the OTel collector were not part of this run. The soak file puts them on the `tls` / `observability` profiles.

## Coverage gaps that made these findings easy to miss

- `services/core-api/middleware` has no tests (CSRF matrix, `Secure`, step-up).
- No test logs in without an assertion and expects 401.
- No test that `PostgresStore` round-trips a session.
- No test that a revoked consent stops a live write.
- No test that `mode: "durable"` survives a new process.
- Contract tests do not diff the router against OpenAPI.
