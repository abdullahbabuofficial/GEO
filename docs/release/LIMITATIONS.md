# GEO Sentinel — Remaining Limitations Report

Do not treat simulated capabilities as production carrier readiness.

## Verified

- Three Go services (`core-api`, `ingest-gateway`, `camara-bridge`) + shared libraries; all 11 Go packages pass `go test -race ./...`, `go vet ./...`, and `gofmt -l`, alongside measured Go throughput benchmarks (`BenchmarkHandleTelemetryLive`, `BenchmarkSignAndVerifyTelemetryFrame`, `BenchmarkGeofenceEvalCircle`, `BenchmarkGeofenceEvalPolygon`, `BenchmarkConfidenceAssess`).
- Cryptographic WebAuthn registration, bootstrap, login, FIDO2 step-up, and server-side `POST /api/v1/auth/step-up/clear` via `go-webauthn/webauthn` (no scaffold bypasses) paired with full client attestation/assertion serialization.
- Fail-closed `PostgresStore` operating as non-superuser, `NOBYPASSRLS` role `geo_app` with `SET LOCAL app.current_owner_id` across auth, devices, consents, geofences, trips, `trip_points`, `alerts`, `camara_subscriptions`, and `camara_evidence`, plus advisory-locked checksummed migrations (`001`–`012`).
- Automated retention enforcement via least-privilege `geo_maintenance` CLI (`scripts/retention.go`, enforcing `NOSUPERUSER` + advisory lock + `--dry-run`) and Helm daily `CronJob` (`retention-cronjob.yaml`).
- Server-side owner-scoped HTTP `Idempotency-Key` middleware (`24h` TTL, Redis-backed with bounded memory fallback, `X-Idempotency-Replayed: true` replay, `409 idempotency_conflict` on payload mismatch, never caching `5xx` or `no-store`) wired across creation mutations.
- Persisted consent enforcement across live tracking, trip recording, and CAMARA enrichment, with immediate Redis key clearance on revoke and persisted `camara_evidence` fused into `/api/v1/trust` with explicit `Simulated` vs `Provider` labeling.
- Durable Postgres `trip_points` ack-after-commit (`PostgresTripStore`) with idempotent `seq`, dual-field transitional `telemetry.ack`, per-frame enrolled-device HMAC, authenticated recording control (`401` unauthenticated), and owner-session `/ws/v1/live` with read deadlines.
- Live circle & PostGIS polygon geofence evaluation (`DetectTransition`) emitting persisted `alerts` and live `alert.event` WebSocket messages.
- Complete live Admin Console across all 9 operational sections (`Overview`, `Health`, `Carriers`, `Subscriptions` CRUD, `Events`, `Metrics`, `Audit`, `Backups`, `Config`) backed by real `core-api` endpoints under `RequireAuth` + `RequireStepUp`, with zero sample preview pages remaining.
- Atomic Postgres/memory CAMARA webhook dedup (`TryClaim`), message-body + attribute log redaction, Prometheus `/metrics` without coordinate labels, and hash-chained `audit_events`.
- Complete UX & accessibility remediation (`UXP-01`–`UXP-22`) plus independent mobile `<main>` scroll container in `AppShell`, verified by **118/118** live Playwright E2E + axe WCAG 2.2 AA tests across `mobile-360` and `laptop-1280` (with CI enforcement in `.github/workflows/ci.yml`), **49/49** Node 22 package unit tests, and hard CI UXP-18 bundle gate (**73,339 bytes gzip** entry, `0` `maplibre` hits, `0` `pmtiles` hits in `sw.js`).
- OpenAPI/AsyncAPI reconciled with `TestOpenAPICoversAllCoreAPIRoutes` and Redocly lint (0 errors); Helm chart updated with probes, migration hook Job, daily retention CronJob, Redis secretRef, `replicaCount: 1`, WP-13 probe URLs, and `/ws` -> `ingest-gateway`; soak ports restricted to `127.0.0.1` with authenticated Redis; `k6-smoke.js` aligned to live contract endpoints.
- CI pipeline upgraded with `go test -race`, `geo_app` RLS + `geo_maintenance` retention dry-run verification, hard-fail Redocly & UXP-18 bundle gates, live 118-test Playwright E2E + axe suite, and `macos-15` Xcode `ios-compile` build verification.

## Remaining gaps

| Area | Limitation |
|---|---|
| Physical FIDO2 authenticators | Verified via software ECDSA P-256 authenticator and Chromium CDP virtual WebAuthn; needs final QA on physical YubiKey / Touch ID / Face ID over production HTTPS RP |
| PMTiles region packs | Protocol + style resolver ready; full region packs remain owner-hosted (not committed to git) |
| CAMARA provider | Simulator only (`CAMARA_MODE=simulator`); real operator onboarding required |
| Field encryption (`msisdn_enc`) | Honestly reported as inactive in `/api/v1/admin/config`; phone numbers are not persisted |
| Native mobile QA | Android & iOS scaffolds present (iOS Swift 5.9/6 compile verified via GitHub Actions `macos-15` CI); no physical-device QA yet |
| Scale bench | Optional 50k-device distributed scale benchmark not run (Go hot-path microbenchmarks and `k6-smoke.js` are provided) |
| Telemetry legacy ack fields | Transitional `ok`/`mode` fields remain alongside canonical `type`/`kind` for one release per UX-3 rollout plan |

## External approvals still required

- Production HTTPS hosting / DNS & TLS certificates
- Real CAMARA provider onboarding & credentials
- Physical hardware authenticator & mobile device QA
- Any public exposure of the private single-owner deployment
