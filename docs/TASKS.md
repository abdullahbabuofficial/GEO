# GEO Sentinel — Task Checklist

Phases align with gates **G0–G6**. Only Lead marks items complete after verification evidence.  
Directory ownership: see `AGENTS.md`.

Legend: `[x]` done · `[ ]` pending

---

## Phase 0 — Scaffold & contracts (Gate G0)

**Gate G0:** Repository scaffold, docs, and API contracts exist; bootstrap path documented; agents can orient without inventing routes.

### Docs & decisions

- [x] `docs/SPEC.md` — vision, non-goals, decisions, route inventory + five-state matrices
- [x] `docs/ARCHITECTURE.md` — services, Redis TTL, mermaid sequences
- [x] `docs/DESIGN_SYSTEM.md` — tokens, layout, a11y, viewports
- [x] `docs/DATABASE.md` — tables, RLS, retention, encryption
- [x] `docs/SECURITY.md`
- [x] `docs/PRIVACY.md`
- [x] `docs/THREAT_MODEL.md`
- [x] `docs/TEST_PLAN.md`
- [x] `docs/DEPLOYMENT.md`
- [x] `docs/RUNBOOK.md`
- [x] `docs/TASKS.md` (this file)
- [x] `docs/API_CONTRACTS.ts`
- [x] ADRs 001–005 under `docs/decisions/`

### Contracts

- [x] `contracts/openapi/openapi.yaml`
- [x] `contracts/asyncapi/asyncapi.yaml`
- [x] `contracts/schemas/*.json` (TelemetryPoint, LiveUpdate, TrustAssessment, CamaraCloudEvent, Geofence, Device)

### Repo scaffold (present on branch)

- [x] Root `README.md`, `AGENTS.md`, `CLAUDE.md`, `CONTRIBUTING.md`, `SECURITY.md`
- [x] `Makefile` targets (`bootstrap`, `dev`, `migrate`, `test`, …)
- [x] `.env.example`, `.gitignore`, `.nvmrc`
- [x] `package.json` + `pnpm-workspace.yaml`
- [x] `go.mod` module
- [x] Directory layout: `apps/`, `services/`, `packages/`, `database/`, `infrastructure/`, `tests/`, `simulators/`, `internal/`

### G0 verification

- [x] Agents instructed to read SPEC/ARCHITECTURE/TASKS before coding
- [ ] `make bootstrap` succeeds in a clean environment (execute when toolchains ready)
- [ ] Generated `packages/api-client` from OpenAPI (Phase 1+)

---

## Phase 1 — Design system, shells & PWA (Gate G1)

**Gate G1:** Public/user/admin shells render all routes with five UI states; tokens applied; a11y baselines.

- [ ] `packages/ui` tokens (colors, type, spacing, touch 44px)
- [ ] Theme: light / dark / system
- [ ] `packages/maps` MapLibre + PMTiles chrome
- [ ] `apps/public` routes: `/`, `/setup`, `/login`, `/recovery`, `/auth/callback`, `/offline`
- [ ] `apps/user` routes under `/app/*` per SPEC
- [ ] `apps/admin` routes under `/admin/*` with step-up gate UI
- [ ] Mobile bottom nav + desktop sidebar
- [ ] Five-state components (loading/empty/error/active/partial)
- [ ] Viewport checks 320 / 375 / 768 / 1280 / 1920
- [ ] PWA offline shell without caching coordinates

---

## Phase 2 — Auth & owner core API (Gate G2)

**Gate G2:** Bootstrap, WebAuthn login, sessions, CSRF, recovery; `/api/v1/auth/*` and `/api/v1/consents/*` green.

- [ ] DB migrations for owners, webauthn_credentials, recovery_codes, sessions, consents, audit_events
- [ ] RLS policies by `owner_id`
- [ ] `core-api` auth: setup, login/options, login/verify, recovery, logout, me
- [ ] Session cookies + CSRF
- [ ] Admin step-up binding on session
- [ ] Audit hash chain on auth/admin events
- [ ] E2E: E1 bootstrap, E2 login, E9 recovery
- [ ] Consent CRUD APIs

---

## Phase 3 — Devices, live telemetry, geofences, trips (Gate G3)

**Gate G3:** Enroll → live Redis ≤90s → geofence alert; trip ack after durable commit; location `no-store`.

- [ ] Migrations: devices, geofences, trips, trip_points (hypertable), alerts_active
- [ ] Device enroll start/confirm/revoke APIs
- [ ] `ingest-gateway` `/ws/v1/telemetry` + live ack (volatile)
- [ ] Redis live keys TTL 90s + clear on stop/revoke
- [ ] Owner `/ws/v1/live` fan-out
- [ ] `GET /api/v1/locations/live` + `Cache-Control: no-store`
- [ ] Sessions start/pause/stop; trip point durable ack
- [ ] Geofence CRUD + enter/exit alerts
- [ ] Trust assessment stub wired to UI labels
- [ ] Integration + E2E: E3–E7

---

## Phase 4 — CAMARA bridge (Gate G4)

**Gate G4:** Webhook auth, dedup, subscriptions admin; Simulated vs Provider labels enforced.

- [ ] Migrations: camara_subscriptions, camara_events_dedup
- [ ] `camara-bridge` `POST /webhooks/camara`
- [ ] Signature/secret verify + idempotent dedup
- [ ] Admin carriers/subscriptions/events APIs
- [ ] Simulator under `simulators/camara`
- [ ] Confidence engine enrichment path
- [ ] Tests: invalid signature, duplicate event
- [ ] UI badges Simulated / Provider

---

## Phase 5 — Native / device clients (Gate G5)

**Gate G5:** Android/iOS (or simulator device app) enroll + telemetry against ingest; explicit tracking authorization.

- [ ] `apps/mobile/android` enroll + telemetry
- [ ] `apps/mobile/ios` enroll + telemetry
- [ ] `simulators/devices` for CI without hardware
- [ ] OS permission UX; deny path tested
- [ ] Background policy documented (no silent tracking)
- [ ] E2E against simulator device

---

## Phase 6 — Hardening, backups, verify (Gate G6)

**Gate G6:** `make verify` green; security scans; backup/restore drill notes; retention jobs; production-shaped Helm.

- [ ] CSP / HSTS / cookie flags verified
- [ ] Backup job + 7-day retention
- [ ] Retention workers: trips 7d, audit 90d
- [ ] Helm charts + network policies
- [ ] Observability dashboards / alerts
- [ ] Accessibility suite smoke
- [ ] Performance smoke
- [ ] `make security` clean or waived
- [ ] Runbook restore drill documented
- [ ] `make verify` exit 0

---

## Parallelism notes

- Phase 1 (A1) may proceed once G0 contracts are stable.
- Phase 2 (A2) owns `core-api` / `internal/auth`.
- Phase 3 (A3) owns ingest + geospatial + privacy internals.
- Phase 4 (A4) owns camara-bridge + simulator.
- Phase 5 (A5) owns native apps.
- Phase 6 (A6) owns infra/QA; Lead merges integration.

Do not mark a phase gate complete without the verification evidence listed in [TEST_PLAN.md](./TEST_PLAN.md).
