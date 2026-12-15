# GEO Sentinel — Task Checklist

Phases align with enhanced plan gates **G0–G6**. Only Lead marks items complete after verification evidence.  
Directory ownership: see `AGENTS.md`.

Legend: `[x]` done · `[ ]` pending

---

## Phase 0 — Bootstrap (Gate G0)

- [x] Feature branch `cursor/geo-platform-scaffold-930d`
- [x] Monorepo directory layout
- [x] Pinned Go 1.23 / Node 22 / pnpm 9
- [x] `Makefile` (`bootstrap`, `dev`, `migrate`, `simulate`, `soak`, `test`, `e2e`, `security`, `verify`)
- [x] `.env.example`, `.gitignore`, `.nvmrc`
- [x] `AGENTS.md`, `CLAUDE.md`, `README.md`, `CONTRIBUTING.md`, `SECURITY.md`
- [x] `make bootstrap` succeeds

---

## Phase 1 — Foundation & specification (Gate G1)

- [x] Specs, ADRs, OpenAPI/AsyncAPI/schemas
- [x] Database migrations 001–010 + fixtures
- [x] Docker Compose, Nginx, Helm, monitoring skeletons
- [x] CI workflow scaffold
- [x] Device + CAMARA simulator scaffolding
- [x] `docker compose config` validates

---

## Phase 2 — Backend, security, telecom (Gate G2)

- [x] Owner bootstrap, cryptographic WebAuthn (`go-webauthn/webauthn`), sessions, FIDO2 step-up & server-side `step-up/clear` (WP-01, UXP-21)
- [x] Fail-closed `PostgresStore` + non-superuser `geo_app` RLS + `011`/`012` migrations (WP-02, WP-08)
- [x] Consent persistence & enforcement on live, trip, and CAMARA paths (WP-03)
- [x] Device enroll confirm returns `device_id` + one-time `device_token`/`ingest_secret`; per-frame HMAC & session-authed `/ws/v1/live` (WP-06)
- [x] Live-only telemetry ingest + Redis TTL (authenticated Redis); revoke clears live keys
- [x] Durable Postgres `trip_points` ack-after-commit + idempotent `seq` + dual-field transitional ack (WP-04)
- [x] Geospatial helpers + live `DetectTransition` geofence evaluation & `alert.event` emission + confidence engine v1 (WP-09)
- [x] CAMARA simulator + bridge atomic `TryClaim` Postgres/memory webhook dedup + consent gating (WP-12)
- [x] Concurrent cached `GET /api/v1/admin/health` probes (`ingest-gateway`, `camara-bridge`, simulated CAMARA upstream, Postgres, Redis) with latency/timeout budgets (WP-13)
- [x] Non-JSON CSRF closure, `__Host-` prod cookies, recovery 429 throttle, `MaxBytesReader`, trusted-proxy RealIP (WP-05, WP-12)
- [x] Privacy redaction (attributes + log message body), location `no-store`, Prometheus `/metrics`, hash-chained `audit_events` (WP-11)
- [x] Go package tests green under `-race` + live non-superuser `geo_app` PostGIS RLS test
- [x] Compose soak (`make soak`) — loopback-only ports, authenticated Redis, `geo_app` DB, `/readyz` + `/metrics` + 401 recording guard + migrate verify
- [ ] Hardware FIDO2 physical-key UX polish on real authenticators

---

## Phase 3 — Application architecture & design system (Gate G3)

- [x] `@geo/ui` / `@geo/maps` / `@geo/config` / `@geo/api-client`
- [x] Focus rings surviving elevation + 44px hit targets + verified WCAG AA light-theme contrast pairs + `--on-accent` (UXP-05, UXP-06)
- [x] Public / user / admin shells with five-state UI, single `<h1>`, `<SkipLink>`, `<main id="main-content">`, and screen titles (UXP-14, UXP-15, UXP-19, UXP-20)
- [x] PWA installable build with product-mark + separate safe-zone maskable icons and lazy-split user bundle (< 200 KB gzip entry, 0 `maplibre` in entry) (UXP-18, UXP-22)
- [x] Vite proxies to core-api / ingest-gateway
- [x] Live Playwright viewport matrix against running servers (`GEO_E2E_LIVE=1`)

---

## Phase 4 — Complete mobile-first PWA (Gate G4)

- [x] Browser geolocation agent + map recording indicator + empty-state actions, non-obscuring Devices sheet, keyboard Zoom/Recenter, token Legend, and on-origin/blank basemap (UXP-01, UXP-04)
- [x] Wire Home/Devices/Places/Alerts/Trips/Trust/Enroll/Map to live APIs (TanStack Query), including real enrollment token + scannable SVG QR (UXP-03)
- [x] Setup/Login/Recovery public pages wired with copy/download/ack recovery codes and clean owner copy (UXP-02, UXP-07, UXP-11, UXP-12)
- [x] Admin Overview/Health/Carriers/Audit wired with live vs "Not live" sample nav split, 360px wrapping/disclosed nav, WP-13 health probe UI, and reload-persistent server-authoritative step-up (UXP-13, UXP-17, UXP-21)
- [x] Real WebAuthn attestation/assertion serialization, `__Host-geo_csrf`, `503` vs offline reload guidance, `429`/`consent_denied` UX, session-cookie `/ws/v1/live` + live marker pulse + `alert.event` (UX-1..UX-11, UXP-08..UXP-11, UXP-16)
- [x] Terra Draw circle geofence editor + keyboard coordinate form (empty initial center, save lock while pending)
- [x] Production-shaped geofence (circle + PostGIS polygon `geom`)/trip/alert handlers + Redis live locations + trust
- [x] Bugbot P1 infra/security fixes (nginx ws routing, geolocation policy, webhook hardening)
- [x] Wire Settings/Notifications/Privacy/Security to live auth/consents/sessions APIs
- [x] PMTiles protocol + `resolveBasemapStyle` / `VITE_PMTILES_URL` hook (region packs owner-hosted; never precached in SW)
- [x] Axe smoke Playwright specs (`tests/e2e/specs/axe-smoke.spec.ts`) + `@geo/api-client` (31) and `@geo/maps` (14) Node 22 unit test suites

---

## Phase 5 — Native mobile applications (Gate G5)

- [x] Android + iOS scaffolds with permission/stream fixes
- [x] Device load harness
- [ ] Physical device validation
- [ ] CI macOS iOS compile job

---

## Phase 6 — Validation & release (Gate G6)

- [x] Unit/integration Go suites (`go test -race ./...` + live PostGIS RLS + live authenticated Redis TTL)
- [x] OpenAPI/AsyncAPI reconciled with `chi.Walk` contract test (`TestOpenAPICoversAllCoreAPIRoutes`) & Redocly lint (0 errors) (WP-07, WP-13)
- [x] Playwright scaffold + hardened soak script evidence
- [x] Helm probes, pre-install/upgrade migrate hook Job, `/ws` -> `ingest-gateway`, Redis secretRef, `replicaCount: 1`, WP-13 probe URLs (WP-10, WP-13)
- [x] `docs/release/EVIDENCE.md` + `LIMITATIONS.md`
- [ ] Optional 50k-device scale bench
- [ ] Production deploy (requires explicit authorization)
- [ ] GitHub Actions green on consolidated PR (verifying upon push)

---

## Parallelism notes

Lead owns contracts, docs, lockfiles, TASKS checkboxes, integration merges.
Do not mark a gate complete without verification evidence. Never fabricate readiness for carrier, physical-device, or production hosting.
