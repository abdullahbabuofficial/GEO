# GEO Sentinel — Task Checklist

Phases align with enhanced plan gates **G0–G6**. Only Lead marks items complete after verification evidence.  
Directory ownership: see `AGENTS.md`.

Legend: `[x]` done · `[ ]` pending

---

## Phase 0 — Bootstrap (Gate G0)

- [x] Feature branch `cursor/geo-platform-scaffold-930d`
- [x] Monorepo directory layout
- [x] Pinned Go 1.23 / Node 22 / pnpm 9
- [x] `Makefile` (`bootstrap`, `dev`, `migrate`, `simulate`, `test`, `e2e`, `security`, `verify`)
- [x] `.env.example`, `.gitignore`, `.nvmrc`
- [x] `AGENTS.md`, `CLAUDE.md`, `README.md`, `CONTRIBUTING.md`, `SECURITY.md`
- [x] `make bootstrap` succeeds

---

## Phase 1 — Foundation & specification (Gate G1)

- [x] `docs/SPEC.md` route inventory + five-state matrices
- [x] `docs/ARCHITECTURE.md`
- [x] `docs/DESIGN_SYSTEM.md`
- [x] `docs/DATABASE.md`
- [x] `docs/SECURITY.md`, `PRIVACY.md`, `THREAT_MODEL.md`
- [x] `docs/TEST_PLAN.md`, `DEPLOYMENT.md`, `RUNBOOK.md`
- [x] `docs/API_CONTRACTS.ts`
- [x] ADRs 001–005
- [x] OpenAPI 3.1 + AsyncAPI + JSON schemas
- [x] Database migrations 001–010 + fixtures
- [x] Docker Compose, Nginx, Helm, monitoring skeletons
- [x] CI workflow scaffold
- [x] Device + CAMARA fixture/simulator scaffolding
- [x] `docker compose config` validates

---

## Phase 2 — Backend, security, telecom (Gate G2)

- [x] Owner bootstrap (once-only) + setup disable
- [x] WebAuthn ceremony scaffolds + sessions + admin step-up
- [x] Recovery code hashing scaffolds
- [x] Device enroll / confirm / revoke
- [x] Live-only telemetry ingest + Redis TTL interfaces
- [x] Opt-in trip durable ack interface
- [x] Geospatial geofence + movement helpers
- [x] Confidence engine ruleset v1 + tests
- [x] CAMARA simulator + bridge webhook auth/dedup
- [x] Privacy redaction helpers + location `no-store` middleware
- [x] Go package tests green (`go test ./internal/... ./services/... ./simulators/... ./tests/integration/...`)
- [x] Compose soak path (`make soak`, `scripts/soak.sh`, `docker-compose.soak.yml`) — auth store still partly memory-backed
- [ ] Hardware FIDO2 physical-key UX polish

---

## Phase 3 — Application architecture & design system (Gate G3)

- [x] `@geo/ui` tokens, Radix primitives, five-state components, themes
- [x] `@geo/maps` MapLibre lazy map + accuracy circle
- [x] `@geo/config` shared routes
- [x] `apps/public` auth portal routes
- [x] `apps/user` command center shell (bottom nav + sidebar)
- [x] `apps/admin` step-up gate + admin routes
- [x] PWA manifest + service worker (user app build)
- [x] Five states via `?state=` switcher on routes
- [ ] Live Playwright viewport matrix against running servers (`GEO_E2E_LIVE=1`)

---

## Phase 4 — Complete mobile-first PWA (Gate G4)

- [x] Browser geolocation agent (start/pause/stop/record)
- [x] Map command center with accuracy + recording indicator
- [x] Device list/detail, enroll, places editor scaffold
- [x] Trust explanations, alerts, trips + playback page
- [x] Notifications, privacy, security settings pages
- [x] Admin health/carriers/subscriptions/events/metrics/audit/backups/config
- [x] `@geo/user` production build succeeds (installable PWA)
- [ ] Wire all pages to live APIs (replace remaining mock data)
- [ ] Terra Draw + self-hosted PMTiles region packs
- [ ] Full a11y axe suite in CI

---

## Phase 5 — Native mobile applications (Gate G5)

- [x] Android Kotlin/Compose scaffold (enroll, tracking, permissions, foreground service notes)
- [x] iOS SwiftUI scaffold (Keychain/Core Location structure; macOS build required)
- [x] Device load harness under `simulators/devices`
- [ ] Physical device validation
- [ ] CI macOS iOS compile job green

---

## Phase 6 — Validation & release (Gate G6)

- [x] Unit/integration Go suites
- [x] Contract files present; OpenAPI/AsyncAPI checked in
- [x] Playwright route specs (gated) + viewport smoke scaffold
- [x] k6 smoke script + accessibility README
- [x] Helm manifests present
- [x] Monitoring dashboards without location labels
- [x] `docs/release/EVIDENCE.md` + `LIMITATIONS.md`
- [ ] Optional 50k-device scale bench
- [ ] Production deploy (requires explicit authorization)

---

## Parallelism notes

- Lead owns contracts, docs, lockfiles, TASKS checkboxes, integration merges.
- A1 apps/packages · A2 core-api/auth · A3 ingest/confidence/geospatial/privacy · A4 camara · A5 mobile · A6 infra/tests.

Do not mark a gate complete without verification evidence. Never fabricate readiness for carrier, physical-device, or production hosting.
