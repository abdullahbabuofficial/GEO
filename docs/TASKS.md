# GEO Sentinel — Task Checklist

Phases align with enhanced plan gates **G0–G6**. Only Lead marks items complete after verification evidence.  
Directory ownership: see `AGENTS.md`.

Legend: `[x]` done · `[ ]` pending

---

## Phase 0 — Bootstrap (Gate G0)

- [x] Feature branch `cursor/geo-platform-scaffold-930d`
- [x] Monorepo directory layout
- [x] Pinned Go 1.26.12 / Node 22 / pnpm 9
- [x] `Makefile` (`bootstrap`, `dev`, `migrate`, `simulate`, `soak`, `test`, `e2e`, `security`, `verify`)
- [x] `.env.example`, `.gitignore`, `.nvmrc`
- [x] `AGENTS.md`, `CLAUDE.md`, `README.md`, `CONTRIBUTING.md`, `SECURITY.md`
- [x] `make bootstrap` succeeds

---

## Phase 1 — Foundation & specification (Gate G1)

- [x] Specs, ADRs, OpenAPI/AsyncAPI/schemas
- [x] Database migrations 001–012 (up + down) + fixtures
- [x] Docker Compose, Nginx, Helm, monitoring skeletons
- [x] CI workflow scaffold
- [x] Device + CAMARA simulator scaffolding
- [x] `docker compose config` validates

---

## Phase 2 — Backend, security, telecom (Gate G2)

- [x] Owner bootstrap, cryptographic WebAuthn (`go-webauthn/webauthn`), weak COSE key / `crossOrigin: true` rejection, bounded per-IP ceremony limits, multi-origin HTTPS RP ID, sessions, FIDO2 step-up & server-side `step-up/clear` (WP-01, UXP-21)
- [x] Fail-closed `PostgresStore` + non-superuser `geo_app` RLS (refuses superuser/`BYPASSRLS` at startup) + `011`/`012` up/down migrations + pooled GUC reset + full Postgres RLS persistence for `trips`, `trip_points`, `alerts`, and `camara_subscriptions` (WP-02, WP-08)
- [x] Consent persistence & enforcement on live, trip, and CAMARA paths (WP-03)
- [x] Device enroll confirm returns `device_id` + one-time `device_token`/`ingest_secret`; per-frame HMAC & session-authed `/ws/v1/live` (WP-06)
- [x] Live-only telemetry ingest + Redis TTL (authenticated Redis, fails closed when `REDIS_URL` is empty in production or Redis/Postgres is unreachable); revoke clears live keys
- [x] Durable Postgres `trip_points` ack-after-commit + idempotent `seq` + dual-field transitional ack (WP-04)
- [x] Geospatial helpers + live `DetectTransition` geofence evaluation (versioned cache snapshots) & `alert.event` emission + confidence engine v1 integrating persisted `camara_evidence` (WP-09)
- [x] CAMARA simulator + bridge atomic `TryClaim` Postgres/memory webhook dedup + consent gating (WP-12)
- [x] Concurrent cached `GET /api/v1/admin/health` probes (`ingest-gateway`, `camara-bridge`, simulated CAMARA upstream, Postgres, Redis) + live admin ops endpoints (`/carriers`, `/subscriptions`, `/events`, `/metrics`, `/backups`, `/config`, `/audit` with truncated-page `unverified` vs `integrity_failed` chain verification) (WP-13)
- [x] Non-JSON CSRF closure, `__Host-` prod cookies, recovery 429 throttle, `MaxBytesReader`, fail-closed `GEO_TRUSTED_PROXY_HOSTS` RealIP, and owner-scoped server-side `Idempotency-Key` middleware (24h replay / 409 conflict) (WP-05, WP-12)
- [x] Privacy redaction (attributes + log message body), location `no-store`, Prometheus `/metrics`, hash-chained `audit_events` (WP-11)
- [x] Least-privilege `geo_maintenance` retention purge CLI (`scripts/retention.go`) + Helm daily `CronJob` (`retention-cronjob.yaml`) + `make retention-purge`
- [x] Go package tests green under `-race` on Go 1.26.12 + live non-superuser `geo_app` PostGIS RLS & pooled GUC reset tests + live `geo_maintenance` retention test + Go throughput benchmarks
- [x] Compose soak (`make soak`) — loopback-only ports, authenticated Redis, `geo_app` DB, `/readyz` + `/metrics` + 401 recording guard + real WebAuthn passkey bootstrap/ingest/TTL<=15s + CAMARA `simulated` label + migrate verify
- [ ] Hardware FIDO2 physical-key UX polish on real authenticators

---

## Phase 3 — Application architecture & design system (Gate G3)

- [x] `@geo/ui` / `@geo/maps` / `@geo/config` / `@geo/api-client`
- [x] Focus rings surviving elevation + 44px hit targets + verified WCAG AA light-theme contrast pairs + `--on-accent` (UXP-05, UXP-06)
- [x] Public / user / admin shells with five-state UI, single `<h1>`, `<SkipLink>`, `<main id="main-content">`, independent mobile scroll container (`AppShell`), and screen titles (UXP-14, UXP-15, UXP-19, UXP-20)
- [x] PWA installable build with product-mark + separate safe-zone maskable icons and lazy-split user bundle (< 200 KB gzip entry, 0 `maplibre` in entry) (UXP-18, UXP-22)
- [x] Vite proxies to core-api / ingest-gateway
- [x] Live Playwright viewport matrix against running servers (`GEO_E2E_LIVE=1` — 186/186 passing across all 34 web routes on `mobile-360` & `laptop-1280`, plus `320px`/`768px` responsive sweeps)

---

## Phase 4 — Complete mobile-first PWA (Gate G4)

- [x] Browser geolocation agent + map recording indicator + empty-state actions (mounted basemap with overlay), non-obscuring Devices sheet, keyboard Zoom/Recenter, token Legend, and on-origin/blank basemap (UXP-01, UXP-04)
- [x] Wire Home/Devices/Places/Alerts/Trips/Trust/Enroll/Map to live APIs (TanStack Query), including real enrollment token + scannable SVG QR (UXP-03)
- [x] Setup/Login/Recovery public pages wired with copy/download/ack recovery codes, HTTPS context warnings, `next` return-path preservation, and clean owner copy (UXP-02, UXP-07, UXP-11, UXP-12)
- [x] Admin Console fully live across all 10 screens (Step-up, Overview, Health, Carriers, Subscriptions CRUD, Events, Metrics, Audit, Backups, Config) with 360px primary+More nav, unsigned vs setup-required vs step-up separation, probe-derived health summary, Simulated vs Provider badges, and reload-persistent server-authoritative step-up (UXP-13, UXP-17, UXP-21)
- [x] Real WebAuthn attestation/assertion serialization, `__Host-geo_csrf`, `503` vs offline reload guidance, `429`/`consent_denied` UX, session-cookie `/ws/v1/live` + live marker pulse + `alert.event` (UX-1..UX-11, UXP-08..UXP-11, UXP-16)
- [x] Terra Draw circle geofence editor + keyboard coordinate form (empty initial center, save lock while pending)
- [x] Production-shaped geofence (circle + PostGIS polygon `geom`)/trip/alert handlers + Redis live locations + trust
- [x] Bugbot P1 infra/security fixes (nginx ws routing, geolocation policy, webhook hardening)
- [x] Wire Settings/Notifications/Privacy/Security to live auth/consents/sessions APIs (including destructive confirmation dialogs & recovery passkey rebind banner)
- [x] PMTiles protocol + `resolveBasemapStyle` / `VITE_PMTILES_URL` hook (region packs owner-hosted; never precached in SW)
- [x] Full live Playwright E2E + axe WCAG 2.2 AA suites (12 specs, 186/186 tests across all 34 web routes) + Node 22 unit suites (`@geo/api-client`, `@geo/maps`, `@geo/config`, `@geo/admin`)

---

## Phase 5 — Native mobile applications (Gate G5)

- [x] Android + iOS scaffolds with permission/stream fixes (including Swift 5.9/6 `AgentLocationManager` concurrency fixes)
- [x] Device load harness + `k6-smoke.js` aligned to live contract endpoints
- [ ] Physical device validation
- [x] CI macOS iOS compile job (`ios-compile` passed on `macos-15` Xcode Simulator build in GitHub Actions)

---

## Phase 6 — Validation & release (Gate G6)

- [x] Unit/integration Go suites (`go test -race ./...` across 14 packages on Go 1.26.12 + live PostGIS RLS/pooled GUC reset + live authenticated Redis TTL + Go throughput benchmarks)
- [x] OpenAPI/AsyncAPI reconciled with `chi.Walk` contract test (`TestOpenAPICoversAllCoreAPIRoutes`) & Redocly lint (0 errors) (WP-07, WP-13)
- [x] Live Playwright E2E + axe CI workflow (186/186 tests) & full live Docker Compose soak verification (`make soak`)
- [x] Helm probes, pre-install/upgrade migrate hook Job, daily `retention` CronJob, `/ws` -> `ingest-gateway`, Redis secretRef, `replicaCount: 1`, WP-13 probe URLs (WP-10, WP-13)
- [x] `docs/release/EVIDENCE.md` + `LIMITATIONS.md`
- [x] GitHub Actions green on consolidated completion PRs (#54, #55, #57, #60) & unified security/auth/outage integration
- [ ] Optional 50k-device scale bench
- [ ] Production deploy (requires explicit authorization)

---

## Parallelism notes

Lead owns contracts, docs, lockfiles, TASKS checkboxes, integration merges.
Do not mark a gate complete without verification evidence. Never fabricate readiness for carrier, physical-device, or production hosting.
