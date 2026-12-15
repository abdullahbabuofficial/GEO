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

- [x] Owner bootstrap, WebAuthn scaffolds, sessions, admin step-up
- [x] Device enroll confirm returns `device_id` + one-time `device_token`
- [x] Live-only telemetry ingest + Redis TTL; revoke clears live keys
- [x] Opt-in trip durable ack interface
- [x] Geospatial helpers + confidence engine v1
- [x] CAMARA simulator + bridge webhook auth/dedup (mark-after-ingest)
- [x] Privacy redaction + location `no-store`
- [x] Go package tests green
- [x] Compose soak (`make soak`) — postgres/redis/core/ingest/camara healthy + migrate
- [ ] Hardware FIDO2 physical-key UX polish on real authenticators

---

## Phase 3 — Application architecture & design system (Gate G3)

- [x] `@geo/ui` / `@geo/maps` / `@geo/config` / `@geo/api-client`
- [x] Public / user / admin shells with five-state UI
- [x] PWA installable build
- [x] Vite proxies to core-api / ingest-gateway
- [ ] Live Playwright viewport matrix against running servers (`GEO_E2E_LIVE=1`)

---

## Phase 4 — Complete mobile-first PWA (Gate G4)

- [x] Browser geolocation agent + map recording indicator
- [x] Wire Home/Devices/Places/Alerts/Trips/Trust/Enroll/Map to live APIs (TanStack Query)
- [x] Setup/Login public pages wired; admin Overview/Health/Carriers wired
- [x] Terra Draw circle geofence editor + keyboard coordinate form
- [x] Production-shaped geofence/trip/alert handlers + Redis live locations + trust
- [x] Bugbot P1 infra/security fixes (nginx ws routing, geolocation policy, webhook hardening)
- [x] Wire Settings/Notifications/Privacy/Security to live auth/consents/sessions APIs
- [x] PMTiles protocol + `resolveBasemapStyle` / `VITE_PMTILES_URL` hook (region packs owner-hosted)
- [x] Axe smoke Playwright specs (`tests/e2e/specs/axe-smoke.spec.ts`; full CI gated on billing)

---

## Phase 5 — Native mobile applications (Gate G5)

- [x] Android + iOS scaffolds with permission/stream fixes
- [x] Device load harness
- [ ] Physical device validation
- [ ] CI macOS iOS compile job

---

## Phase 6 — Validation & release (Gate G6)

- [x] Unit/integration Go suites
- [x] Contract files present
- [x] Playwright scaffold + soak script evidence
- [x] Helm + monitoring without location labels
- [x] `docs/release/EVIDENCE.md` + `LIMITATIONS.md`
- [ ] Optional 50k-device scale bench
- [ ] Production deploy (requires explicit authorization)
- [ ] GitHub Actions green (currently blocked by account billing)

---

## Parallelism notes

Lead owns contracts, docs, lockfiles, TASKS checkboxes, integration merges.
Do not mark a gate complete without verification evidence. Never fabricate readiness for carrier, physical-device, or production hosting.
