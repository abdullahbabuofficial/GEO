# GEO Sentinel backend plan — 2026-12-15

Work packages for the findings in [backend-audit-2026-12-15.md](./backend-audit-2026-12-15.md). Ordered P0 first. Sizes are relative (S/M/L): how much of the backend moves, not a calendar estimate.

Do not merge this work to `main`. Implement on branches off `develop`. No production deploy. CAMARA calls stay on the simulator until a separate, explicit provider cutover.

## Issue index

Issues were opened in P0 → P2 order. **Labels `backend` and `pipeline` were not applied.** `POST /repos/abdullahbabuofficial/GEO/labels` returns HTTP 403 `Resource not accessible by integration`, the labels do not exist, and this token also cannot edit, comment on, or close an issue after it is created. [#6](https://github.com/abdullahbabuofficial/GEO/issues/6) is a one-line stub from that probe. The canonical WP-01 issue is [#18](https://github.com/abdullahbabuofficial/GEO/issues/18).

| ID | Severity | Issue | Title |
|---|---|---|---|
| WP-01 | P0 | [#18](https://github.com/abdullahbabuofficial/GEO/issues/18) | Verify WebAuthn ceremonies and step-up |
| WP-02 | P0 | [#7](https://github.com/abdullahbabuofficial/GEO/issues/7) | Persist auth in Postgres and enforce RLS |
| WP-03 | P0 | [#8](https://github.com/abdullahbabuofficial/GEO/issues/8) | Enforce consents on live, trip, and CAMARA paths |
| WP-04 | P0 | [#9](https://github.com/abdullahbabuofficial/GEO/issues/9) | Durable trip storage and truthful acks |
| WP-05 | P1 | [#10](https://github.com/abdullahbabuofficial/GEO/issues/10) | Close the non-JSON CSRF gap and cookie flags |
| WP-06 | P1 | [#11](https://github.com/abdullahbabuofficial/GEO/issues/11) | Bind ingest auth to enrolled devices |
| WP-07 | P1 | [#12](https://github.com/abdullahbabuofficial/GEO/issues/12) | Reconcile OpenAPI and AsyncAPI with the handlers |
| WP-08 | P1 | [#13](https://github.com/abdullahbabuofficial/GEO/issues/13) | Align SQL, retention jobs, and migrations |
| WP-09 | P1 | [#14](https://github.com/abdullahbabuofficial/GEO/issues/14) | Evaluate geofences and emit alerts |
| WP-10 | P1 | [#15](https://github.com/abdullahbabuofficial/GEO/issues/15) | Make Helm and soak match the runtime |
| WP-11 | P2 | [#16](https://github.com/abdullahbabuofficial/GEO/issues/16) | Wire logs, metrics, traces, and the audit chain |
| WP-12 | P2 | [#17](https://github.com/abdullahbabuofficial/GEO/issues/17) | Webhook idempotency, shutdown, and input limits |

## Dependency order

```text
WP-01  WebAuthn          (no dependency; do first)
WP-02  Postgres + RLS    (no dependency; do first, parallel with WP-01)
WP-05  CSRF              (no dependency)
WP-03  Consents          needs WP-02 for a durable consent row
WP-06  Ingest auth       needs WP-02 for the device credential
WP-04  Durable trips     needs WP-02; should land with WP-03 so recording checks consent
WP-08  Schema/retention  needs WP-02; consent shape decision shared with WP-03
WP-09  Geofences         needs WP-04
WP-07  Contracts         spec-now can start immediately; breaking revisions land with WP-01/03/04/06
WP-10  Deploy            multi-replica only after WP-02 and WP-04
WP-12  Hardening         dedup table from WP-08; input limits independent
WP-11  Observability     audit writes after WP-02
```

## WP-01 — Verify WebAuthn ceremonies and step-up

- **Severity:** P0
- **Findings:** F-01, F-02
- **Scope:** `internal/auth/webauthn.go`, `internal/auth/bootstrap.go` (attestation on setup), `services/core-api/handlers/auth.go`, `contracts/openapi/openapi.yaml` `AuthLoginVerifyRequest` / registration if added, and the assertion fields `packages/api-client` must send (client change is a paired PR, not this repo's only copy of the truth).
- **Size:** L. New dependency (a WebAuthn library), ceremony storage of the expected challenge, origin allow-list, sign-count column already on `webauthn_credentials`.
- **Depends on:** none. Stores the credential through whatever `Store` is current; WP-02 makes that store Postgres.
- **API contract:** **Yes, breaking.** See audit UX-1.
  - Request gains an assertion object: credential id plus `clientDataJSON`, `authenticatorData`, `signature`, `type`.
  - `ceremonyId` stays.
  - `credentialId: "scaffold"` and a missing signature return 401.
  - Step-up uses the same assertion and the session cookie. A ceremony id alone no longer sets `stepUp: true`.
  - **Backward compatibility:** none for the current body. Ship the web client in the same release. Registration must send the creation credential; do not accept a raw `publicKey` string as proof.
- **Acceptance criteria:**
  - The audit reproduction (login verify with only a ceremony id) returns 401 and does not set `geo_session`.
  - Step-up without a valid assertion leaves `HasStepUp` false and `GET /api/v1/admin/health` returns 403 `step_up_required`.
  - A forged signature, wrong origin, wrong `rpId`, reused sign-count, and an expired ceremony are rejected.
  - A valid assertion for the owner's credential issues one session. A second verify of the same ceremony id fails.
  - Bootstrap with the token and a real attestation stores a usable credential. Bootstrap with a fake public key and no attestation does not.
- **Test plan:** Table-driven tests in `internal/auth` with known vectors. HTTP tests in `services/core-api/handlers` for the two reproductions. No live hardware required; use a software authenticator in the test.

## WP-02 — Persist auth in Postgres and enforce RLS

- **Severity:** P0
- **Findings:** F-03, F-04
- **Scope:** `internal/auth/postgres.go` (replace the memory fallback with SQL), a non-superuser role in a new migration, `SET LOCAL app.current_owner_id` on every request transaction, Compose `DATABASE_URL` pointed at that role, `geofences.go` errors no longer discarded. Helm replica count stays 1 until this and WP-04 are in (WP-10).
- **Size:** L. Every `Store` method, plus the role and grants.
- **Depends on:** none. WP-03, WP-04, WP-06, and WP-08 sit on it.
- **API contract:** **No schema change.** Behavior change, audit UX-11.
  - Sessions, devices, and setup survive process restart.
  - If `DATABASE_URL` is set and Postgres is unreachable, setup and login return 503. They must not silently use memory.
  - Two core-api replicas share one session store. Until WP-10 drops the extra replica, document that Helm must run one replica.
  - **Backward compatibility:** clients keep the same cookie and JSON. The UI should treat 503 as "try again", not "passkey failed".
- **Acceptance criteria:**
  - After bootstrap against Postgres, a new process accepts the same session cookie and lists the same credential.
  - `SELECT rolsuper, rolbypassrls` for the application role is false, false.
  - A second owner id (test-only) cannot `SELECT` the first owner's devices when the GUC is set. With the GUC unset, a non-bypass role sees zero rows.
  - `FORCE ROW LEVEL SECURITY` still applies to the table owner used by migrations.
  - `go test` covers the SQL store with a testcontainers or Compose Postgres. Race detector stays clean.
- **Test plan:** Integration test tagged so `go test ./...` still passes without Postgres (build tag or skip). One test that the memory fallback is **not** used when `DATABASE_URL` is set and the ping fails.

## WP-03 — Enforce consents on live, trip, and CAMARA paths

- **Severity:** P0
- **Findings:** F-05
- **Scope:** Consent read on ingest live write, core-api live read, session start / trip append, and camara-bridge evidence ingest. Revoke deletes `live:device:{id}` and stops recording. Persist the row (WP-02). Pick **one** JSON shape with WP-08 before coding both.
- **Size:** M.
- **Depends on:** WP-02.
- **API contract:** **Yes, mostly additive.** Audit UX-5.
  - New failure: telemetry error `consent_denied` (already in AsyncAPI) and HTTP 403 on `POST /api/v1/sessions/start` when the purpose is off.
  - Revoke makes `GET /api/v1/locations/live` omit that device immediately.
  - If the body gains a required `device_id`, that is breaking. Prefer keeping today's owner-level purposes and storing them as scopes, with `device_id` optional (all devices) until the UX team opts in.
  - **Backward compatibility:** existing `PUT /consents` bodies keep working. Clients must handle `consent_denied` without treating it as a transport failure.
- **Acceptance criteria:**
  - With `live_tracking` revoked, a signed telemetry point does not create a Redis key and the ack is `consent_denied`.
  - With `trip_recording` revoked, no trip point is written and no `kind: trip` ack is sent.
  - With `camara_enrichment` revoked, a valid simulator webhook is stored as rejected and is not passed to confidence.
  - Granting the purpose again allows the path.
- **Test plan:** Handler tests with a fake Redis. Ingest tests with `Memory` live store. Bridge test with the simulator signer already in `bridge_test.go`.

## WP-04 — Durable trip storage and truthful acks

- **Severity:** P0
- **Findings:** F-06
- **Scope:** Postgres `TripStore` writing `trip_points`, ack only after commit, idempotency on `seq` or `idempotency_key`, `POST /sessions/start` tells ingest (or core-api owns the recording flag in Redis/Postgres) so the unauthenticated recording HTTP routes can be deleted in WP-06. Live Redis write stays volatile and is not called a durable ack.
- **Size:** L.
- **Depends on:** WP-02. Land beside WP-03 so a recording start checks consent.
- **API contract:** **Yes, breaking.** Audit UX-3.
  - Success ack becomes AsyncAPI `telemetry.ack` with `kind: live` or `kind: trip`.
  - `kind: trip` is sent only after the Postgres commit.
  - **Backward compatibility:** for one release, include the legacy `ok` and `mode` fields (`volatile` ↔ `live`, `durable` ↔ `trip`) next to the spec fields. Remove them in the following release. Document the date in the changelog the UX team reads.
- **Acceptance criteria:**
  - Kill and restart ingest: the trip point is still in `trip_points`. The Redis key is gone after TTL.
  - A duplicate `seq` does not insert a second row and still acks success.
  - If the insert fails, the ack is an error and the client can retry. The live key may already exist; the error code must not say `durable`.
  - `POST /sessions/start` with `record: true` is what turns the trip path on.
- **Test plan:** Integration test against PostGIS. Unit test that `MemoryTripStore` is not constructed in `main` when `DATABASE_URL` is set.

## WP-05 — Close the non-JSON CSRF gap and cookie flags

- **Severity:** P1
- **Findings:** F-07, F-18
- **Scope:** `services/core-api/middleware/middleware.go`. Require the CSRF header on every mutating method when the CSRF cookie is present. Add `__Host-` prefix when `Secure` is on. Throttle recovery failures. Do not force `Secure` on the HTTP soak port.
- **Size:** S.
- **Depends on:** none.
- **API contract:** **Behavior, not a new JSON field.** Audit UX-6.
  - `api-client` JSON calls already send `X-CSRF-Token`. They keep working.
  - Form posts and any client that omits the header start getting 403 `csrf_required`.
  - **Backward compatibility:** no change for the current web client. Announce it anyway so a native client posting form bodies is not surprised.
- **Acceptance criteria:**
  - The audit reproduction (form logout with cookies and no header) returns 403.
  - JSON with the matching header still returns 200.
  - A header that does not match the cookie returns 403.
  - Production cookies are `Secure`, `HttpOnly`, `SameSite=Lax`, and use the `__Host-` name. Soak HTTP cookies stay non-`Secure`.
  - Six failed recovery attempts from one session return 429.
- **Test plan:** Extend middleware tests (new file; the package has none today). Table for content types.

## WP-06 — Bind ingest auth to enrolled devices

- **Severity:** P1
- **Findings:** F-08, F-09
- **Scope:** Stop inventing device public keys. Persist the enrollment secret. Verify each telemetry frame (device id, seq, coordinates, timestamp) with that secret. Reject revoked devices. Delete or authenticate `POST /v1/devices/{id}/recording/*`. Authorize `/ws/v1/live` with the owner session, not `dev-live-token`. Bind soak ports to `127.0.0.1`. Set a Redis password in Compose. Remove the Compose default `INGEST_LIVE_TOKENS=dev-live-token:*`.
- **Size:** L.
- **Depends on:** WP-02 (device row). Live-session check can share the session store.
- **API contract:** **Yes, breaking for live sockets and for the soak harness.** Audit UX-4.
  - Device upgrade headers can stay (`X-Device-Id`, `X-Device-Timestamp`, `X-Device-Signature`) but the signature covers the frame, not an empty handshake body.
  - Live clients send the `geo_session` cookie (or a short-lived token minted from it). `Bearer dev-live-token` is rejected when `GEO_ENV` is production, and it is not the Compose default in development either. Development may keep an explicit opt-in token that is **not** `*`.
  - **Backward compatibility:** device firmware that only signs the empty upgrade will fail once frame signatures are required. Ship a firmware note with the release. The map client must send the session cookie on the WebSocket.
- **Acceptance criteria:**
  - A frame with a valid handshake and a tampered body is rejected.
  - A revoked device cannot publish.
  - `POST /v1/devices/{id}/recording/start` without a credential returns 401.
  - From a non-loopback interface, Redis and Postgres ports are not published.
  - `Bearer dev-live-token` does not receive other devices' points.
- **Test plan:** Gateway tests already construct `DeviceAuth`. Add a frame-signature case and an unauthenticated recording case. A Compose config test (`docker compose config`) asserts the port bindings.

## WP-07 — Reconcile OpenAPI and AsyncAPI with the handlers

- **Severity:** P1
- **Findings:** F-10, and the contract notes inside F-01, F-06, F-08
- **Scope:** `contracts/openapi/openapi.yaml`, `contracts/asyncapi/asyncapi.yaml`, `contracts/schemas/*.json`. Two steps, so the UX team is not broken twice by surprise.
- **Size:** M.
- **Depends on:** Step A has no code dependency. Step B merges with WP-01, WP-03, WP-04, and WP-06.
- **API contract:** **Yes. This package is the coordination point.**
  - **Step A (non-breaking, do first):** Document what the server does today. Login verify 200 becomes `{sessionId, expiresAt, stepUp}` (audit UX-2). Add the missing paths: session list, revoke, rotate, `GET /locations/devices/{id}`, `GET /trust`, register and webauthn aliases. Note that `Idempotency-Key` is accepted and ignored (audit UX-8). Note the ack shape the gateway sends today.
  - **Step B (breaking, with the implementation PRs):** Assertion on verify (UX-1), dual-field then spec-only acks (UX-3), live message and session auth (UX-4), `consent_denied` (UX-5).
  - **Backward compatibility:** Step A does not change bytes on the wire. Step B follows the compatibility notes on WP-01, WP-03, WP-04, and WP-06. Do not delete a route the client calls (audit UX-7).
- **Acceptance criteria:**
  - A router walk (or a checked-in path list) matches the OpenAPI paths.
  - `AuthLoginVerify` response schema matches `handlers/auth.go` `LoginVerify`.
  - AsyncAPI `TelemetryAck` either matches the gateway or the gateway matches AsyncAPI, and the PR says which release the legacy fields die in.
  - Redocly (or the CI contract job) lints the files.
- **Test plan:** Contract test in `tests/` that fails when a `chi` route has no OpenAPI path. Run it in the VM; CI billing is blocked.

## WP-08 — Align SQL, retention jobs, and migrations

- **Severity:** P1
- **Findings:** F-11, F-12, F-23
- **Scope:** Migrations for session step-up and refresh columns (or drop them from Go if unused), device column names, consent shape agreed with WP-03, polygon `geom` on insert, `REVOKE EXECUTE` on `retention_purge_*` from `PUBLIC`, a scheduled maintenance path that does not `DISABLE TRIGGER` in a window other sessions can use, advisory lock and checksum in `scripts/migrate.go`. Remove or honor `privacy.TripPointMinRetention` / `AuditLogMinRetention`.
- **Size:** L.
- **Depends on:** WP-02 for any new auth columns the store will write. Consent shape is a joint decision with WP-03.
- **API contract:** **Only if consent JSON changes.** Audit UX-5. Prefer not to. Polygon persistence is server-side; the geofence HTTP body stays.
  - **Backward compatibility:** adding nullable columns is safe. Renaming `purpose` to `scope` in JSON is not; do not rename it in the HTTP API.
- **Acceptance criteria:**
  - A polygon geofence created through the API is readable back from PostGIS (`geom` is non-null).
  - `retention_purge_audit_events` as the application role fails with insufficient privilege.
  - The maintenance role can purge and the append-only trigger is enabled when the function returns.
  - Two concurrent `migrate up` processes do not apply the same file twice.
  - Admin config's retention days match `docs/PRIVACY.md` (7 and 90).
- **Test plan:** Migrate up against PostGIS (the CI `migrate` job, run locally). A privilege test. A polygon round-trip.

## WP-09 — Evaluate geofences and emit alerts

- **Severity:** P1
- **Findings:** F-13
- **Scope:** Call `internal/geospatial.DetectTransition` from the ingest or core-api path after a point is accepted. Persist `alerts`. Publish `alert.event` on the live hub. Do not alert when consent forbids tracking.
- **Size:** L.
- **Depends on:** WP-04 (a real point stream) and WP-03 (consent).
- **API contract:** **Additive.** Audit UX-10.
  - Live clients start receiving `{type: "alert.event", ...}` as already specified in AsyncAPI.
  - **Backward compatibility:** clients that ignore unknown `type` values are safe. The map should be updated to render enter/exit, but old builds will not crash if they skip unknown types. Confirm the user app does that before the release.
- **Acceptance criteria:**
  - A point moving into a circle fence inserts one `geofence_enter`. The next point inside does not insert another. Leaving inserts one `geofence_exit`.
  - Polygon fences use the stored `geom` (WP-08).
  - No alert is written when `live_tracking` is revoked.
- **Test plan:** The existing geospatial tests plus one ingest/core integration test with two points.

## WP-10 — Make Helm and soak match the runtime

- **Severity:** P1
- **Findings:** F-14, the port-binding half of F-09, F-19
- **Scope:** Readiness and liveness probes, a Helm migration hook or Job, ingress `/ws` to ingest-gateway, `replicaCount: 1` until WP-02 and WP-04 are shared, Redis URL from a secret, ingest and bridge `SIGTERM` handling with `ReadHeaderTimeout`, chi trusted proxies limited to Nginx. Soak port bindings are WP-06; this package checks them in the chart and the Compose override. Also fix the `make soak` ready-wait (audit soak section): `pg_isready` inside the PostGIS entrypoint succeeds on the temporary server, then that server restarts for PostGIS init and the following `migrate` gets `connection reset by peer`. Wait until a real query against `geo_sentinel` succeeds, not only until `pg_isready` returns.
- **Size:** M.
- **Depends on:** replica increase depends on WP-02 and WP-04. Probes and `/ws` do not.
- **API contract:** **No.**
- **Acceptance criteria:**
  - `helm template` shows probes, a migrate hook, and `/ws` routed to ingest.
  - `helm template` shows one replica of core-api and ingest until a follow-up explicitly raises it.
  - `docker compose config` with the soak file binds host ports to `127.0.0.1`.
  - Sending `SIGTERM` to ingest stops the process within the termination grace period and closes sockets.
- **Test plan:** `helm template` snapshot or a small script. A shutdown test with `httptest` is not enough for `SIGTERM`; a short process test is.

## WP-11 — Wire logs, metrics, traces, and the audit chain

- **Severity:** P2
- **Findings:** F-16, F-20, F-22, F-24
- **Scope:** `observability.NewLogger` in all three mains, `privacy.RedactString` on the message, Prometheus `/metrics` with no coordinate labels, OTel exporter honoring `OTEL_EXPORTER_OTLP_ENDPOINT` or removal of the env var until it is real, audit inserts for login, logout, step-up, consent changes, device revoke, and admin access. Server-generated request ids. `gofmt` on the three files in F-24. Either use `FIELD_ENCRYPTION_KEY` for `msisdn_enc` or stop advertising it.
- **Size:** M.
- **Depends on:** audit insert needs WP-02's owner GUC. Metrics and logs do not.
- **API contract:** **Additive.** `GET /metrics` is new and is not a UX route. Admin `GET /audit` starts returning events instead of an empty list. The admin UI should already render a list; confirm it tolerates a non-empty page.
  - **Backward compatibility:** no client break. Do not put coordinates in metric labels or audit metadata.
- **Acceptance criteria:**
  - A log line that includes `latitude=1.2` is stored as `[REDACTED]`.
  - `/metrics` returns 200 and Prometheus's scrape config succeeds against it.
  - An auth event produces an `audit_events` row whose `hash` chains to `prev_hash`.
  - `gofmt -l` is empty.
  - Admin config does not claim field encryption unless a write path uses the key.
- **Test plan:** Extend `observability_test.go` for message-body redaction. A SQL test for the hash chain. `gofmt -l` in the VM.

## WP-12 — Webhook idempotency, shutdown, and input limits

- **Severity:** P2
- **Findings:** F-15, F-17, F-21
- **Scope:** Unique insert into `camara_events_dedup` before side effects. Delete or stop using `PostgresEventDeduper.Exists` that returns false. `http.MaxBytesReader` in `decodeJSON`. Read deadline on `/ws/v1/live`. Latitude/longitude bounds; allow 0,0. Require `seq` only as part of the UX-9 agreement.
- **Size:** M.
- **Depends on:** the dedup table's grants from WP-08. Body limits and the read deadline do not wait.
- **API contract:** **Conditional.** Audit UX-9.
  - Rejecting latitude 999 is a bugfix. Devices sending in-range numbers see no change.
  - Requiring `seq` is **breaking** for firmware that omits it. Do that only in the same release as WP-07 step B, and accept `seq` as optional until the device team confirms.
  - **Backward compatibility:** duplicate webhook deliveries stay HTTP 200 with `status: duplicate` (already the case).
- **Acceptance criteria:**
  - Two concurrent posts of the same event id result in one evidence row.
  - After a process restart the same id is still a duplicate (row is in Postgres).
  - A 2 MiB JSON body to core-api is rejected.
  - A live socket with no traffic is closed within the read deadline.
  - Coordinates 0,0 are accepted. 91,0 is rejected.
- **Test plan:** Bridge concurrency test. Handler test for `MaxBytesReader`. Gateway test for 0,0 and 91.

## Suggested first merge

WP-01 and WP-02 are the two P0s that do not block on each other. WP-05 is small and can ride with either. Do not start WP-04's ack rename (step B of WP-07) until the UX note in UX-3 is acknowledged, because the device will drop retries if `mode` disappears in the same deploy that starts returning real errors.

## Local verification while CI billing is blocked

For every implementation PR, run in the VM:

- `go vet ./...`
- `gofmt -l` on `go list -f '{{.Dir}}' ./...` (must be empty)
- `go test ./...`
- `go test -race ./...` in the root module
- `go test -race ./...` in `infrastructure/` once that module has packages
- `go run ./scripts/migrate.go up` against PostGIS
- `make soak` for WP-04, WP-06, and WP-10
