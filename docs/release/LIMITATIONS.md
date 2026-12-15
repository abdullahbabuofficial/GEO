# GEO Sentinel — Remaining Limitations Report

Do not treat simulated capabilities as production carrier readiness.

## Verified

- Three Go services (`core-api`, `ingest-gateway`, `camara-bridge`) + shared libraries; all 11 Go packages pass `go test -race ./...`, `go vet ./...`, and `gofmt -l`.
- Cryptographic WebAuthn registration, bootstrap, login, FIDO2 step-up, and server-side `POST /api/v1/auth/step-up/clear` via `go-webauthn/webauthn` (no scaffold bypasses) paired with full client attestation/assertion serialization.
- Fail-closed `PostgresStore` operating as non-superuser, `NOBYPASSRLS` role `geo_app` with `SET LOCAL app.current_owner_id`, narrow `SECURITY DEFINER` pre-auth helpers, advisory-locked checksummed migrations (`001`–`012`), and trigger-safe `geo_maintenance`-only retention purges.
- Persisted consent enforcement across live tracking, trip recording, and CAMARA enrichment, with immediate Redis key clearance on revoke.
- Durable Postgres `trip_points` ack-after-commit (`PostgresTripStore`) with idempotent `seq`, dual-field transitional `telemetry.ack`, per-frame enrolled-device HMAC, authenticated recording control (`401` unauthenticated), and owner-session `/ws/v1/live` with read deadlines.
- Live circle & PostGIS polygon geofence evaluation (`DetectTransition`) emitting persisted `alerts` and live `alert.event` WebSocket messages.
- Live concurrent cached `GET /api/v1/admin/health` probing `ingest-gateway`, `camara-bridge`, simulated CAMARA upstream, Postgres, and Redis with per-component latency and timeout budgets (WP-13).
- Atomic Postgres/memory CAMARA webhook dedup (`TryClaim`), message-body + attribute log redaction, Prometheus `/metrics` without coordinate labels, and hash-chained `audit_events` with live Admin Audit viewer.
- Complete UX & accessibility remediation (`UXP-01`–`UXP-22`): on-origin/blank basemap, scannable SVG QR + real enrollment token, empty-state map controls & non-obscuring sheet & token legend, `:focus-visible` outline surviving elevation + 44px targets, WCAG AA verified light-theme contrast pairs + `--on-accent`, recovery code copy/download/acknowledge, clean owner copy, live vs "Not live" admin nav separation + 360px wrapping/disclosed nav + reload-persistent server step-up, screen titles + `<main>` + `<SkipLink>` + single `<h1>`, distinct 503 vs offline reload guidance, lazy-split user bundle (**73.35 kB gzip** entry, 0 `maplibre` in entry), and product-mark + separate maskable PWA icons.
- OpenAPI/AsyncAPI reconciled with `TestOpenAPICoversAllCoreAPIRoutes` and Redocly lint (0 errors); Helm chart updated with probes, migration hook Job, Redis secretRef, `replicaCount: 1`, WP-13 probe URLs, and `/ws` -> `ingest-gateway`; soak ports restricted to `127.0.0.1` with authenticated Redis.
- All 4 TS packages (45/45 Node 22 unit tests) and 3 frontend apps (`apps/public`, `apps/user` PWA, `apps/admin`) pass `pnpm typecheck` and production `vite build`.

## Remaining gaps

| Area | Limitation |
|---|---|
| Physical FIDO2 authenticators | Verified via software ECDSA P-256 authenticator; needs final QA on physical YubiKey / Touch ID / Face ID over production HTTPS RP |
| PMTiles region packs | Protocol + style resolver ready; full region packs remain owner-hosted (not committed to git) |
| CAMARA provider | Simulator only (`CAMARA_MODE=simulator`); real operator onboarding required |
| HTTP `Idempotency-Key` | Accepted by CORS and documented as reserved; server-side HTTP mutation dedup store not yet implemented (UI locks double-submit on place create) |
| Field encryption (`msisdn_enc`) | Honestly reported as inactive in `/api/v1/admin/config`; phone numbers are not persisted |
| Sample admin preview pages | `Subscriptions`, `Events`, `Metrics`, `Backups`, `Config` remain clearly isolated under the `"Not live"` nav group until operator workflows are wired |
| Native mobile QA | Android & iOS scaffolds present; no physical-device QA yet; iOS compile requires a macOS CI runner |
| Scale bench | Optional 50k-device benchmark not run |
| Telemetry legacy ack fields | Transitional `ok`/`mode` fields remain alongside canonical `type`/`kind` for one release per UX-3 rollout plan |

## External approvals still required

- Production HTTPS hosting / DNS & TLS certificates
- Real CAMARA provider onboarding & credentials
- Physical hardware authenticator & mobile device QA
- Any public exposure of the private single-owner deployment
