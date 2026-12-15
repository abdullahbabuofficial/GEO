# GEO Sentinel — Product Specification

**Status:** Confirmed for scaffold  
**Audience:** Agents, maintainers, reviewers  
**Scope:** Single-owner private location intelligence platform

---

## 1. Product vision

GEO Sentinel is a **private, enterprise-grade location intelligence system** for one owner. It monitors enrolled devices, manages geofences, surfaces location confidence (trust), delivers alerts, and optionally records journeys.

**Live tracking is volatile by default.** Coordinates observed for live presence exist only in Redis (TTL ≤ 90 seconds) and are cleared on session stop or device revoke. Durable route history exists only when the owner explicitly starts a recording session.

The product never presents tracking as guaranteed or fully tamper-proof. Carrier evidence from the CAMARA sandbox is labeled **Simulated** until a real provider is approved.

---

## 2. Non-goals

| Non-goal | Rationale |
|---|---|
| Public registration | Single owner; bootstrap once, then closed |
| Multi-tenant customers / orgs | Out of scope forever for this product |
| Subscriptions / billing | Private deployment |
| Guest / anonymous tracking | Explicit enrollment required |
| Public location share links | Privacy invariant |
| Commercial fleet management | Not a fleet product |
| Always-on durable trail | Live is volatile; trips are opt-in |
| Guaranteed anti-spoofing | Trust scores are advisory, never accusatory automation |

---

## 3. Confirmed decisions

| ID | Decision | Choice | Notes |
|---|---|---|---|
| D1 | Ownership model | Single owner | Registration disabled after bootstrap |
| D2 | Authentication | WebAuthn / FIDO2 passkeys | Recovery codes as backup |
| D3 | Admin step-up | Fresh hardware-backed FIDO2 | Required for `/admin` mutations |
| D4 | Live location storage | Redis only, TTL 90s | No AOF persistence for live keys |
| D5 | Trip recording | Explicit start/pause/stop | Ack after durable commit |
| D6 | Geospatial DB | PostgreSQL + PostGIS + TimescaleDB | `trip_points` as hypertable |
| D7 | Map stack | MapLibre + PMTiles | Offline-capable basemap |
| D8 | Carrier integration | CAMARA R3.2-style events | Simulator default |
| D9 | Services | `core-api`, `ingest-gateway`, `camara-bridge` | Go + Chi |
| D10 | Frontend | React / Vite / Tailwind / Radix | PWA + admin + public shells |
| D11 | Monorepo | pnpm workspaces + Go module | See ADR-004 |
| D12 | Audit log | Hash-chained `audit_events` | Retention 90 days |
| D13 | Backups | Encrypted, retention 7 days | Restore tested in runbook |
| D14 | Trip retention | Default 7 days | Configurable per policy |
| D15 | HTTP caching | Location responses `Cache-Control: no-store` | Never CDN-cache coords |
| D16 | Idempotency | `Idempotency-Key` on mutations | Replay-safe |
| D17 | Theme | Dark default; light + system | Tokens in DESIGN_SYSTEM |
| D18 | Bootstrap | One-time token → `/setup` | Token invalidated after use |

---

## 4. Actors

| Actor | Capabilities |
|---|---|
| **Owner** | Sole authenticated human; passkeys; manage devices, places, trips, alerts, privacy, security |
| **Enrolled device** | Sends telemetry over authenticated WebSocket; confirms enrollment |
| **Admin surface** | Same owner with fresh FIDO2 step-up; health, carriers, audit, backups, config |
| **CAMARA bridge** | Ingests carrier CloudEvents; verifies signatures; deduplicates |
| **Simulators** | Device + CAMARA simulators for local/dev |

---

## 5. Route inventory

Legend for the five-state matrix:

| State | Meaning |
|---|---|
| **Loading** | Skeleton / spinner; no stale data presented as current |
| **Empty** | Valid zero-data; clear CTA |
| **Error** | Recoverable failure; retry + support hint |
| **Active** | Primary happy-path UI with live or loaded data |
| **Partial** | Some data available; degraded indicators shown |

Special states (apply where noted):

| Special | Meaning |
|---|---|
| **permission-denied** | Authenticated but lacking capability (e.g. admin without step-up) |
| **offline** | Client network unavailable; local cache / retry |
| **stale-location** | Last live point older than freshness threshold (≤ TTL) |
| **expired-session** | Session cookie invalid; redirect to `/login` |

---

### 5.1 Auth & shell routes

#### `/` — Landing / gate

| Aspect | Spec |
|---|---|
| Purpose | Public entry; redirect authenticated owners to `/app`; others to `/login` or `/setup` |
| Auth | Public |
| Loading | Brand shell + pulse |
| Empty | N/A (always decides destination) |
| Error | Bootstrap/status check failed — retry |
| Active | Brief splash then redirect |
| Partial | N/A |
| Special | `offline` → `/offline`; `expired-session` clears and offers login |

#### `/setup` — Owner bootstrap

| Aspect | Spec |
|---|---|
| Purpose | One-time passkey registration with bootstrap token |
| Auth | Bootstrap token required; disabled after first owner |
| Loading | Form skeleton while checking setup availability |
| Empty | Setup form (display name + passkey create) |
| Error | Invalid/expired token; already bootstrapped; WebAuthn failure |
| Active | Success → redirect `/login` or auto-session → `/app` |
| Partial | Token valid but platform authenticator unavailable — show guidance |
| Special | `permission-denied` if setup already completed; `offline` blocks ceremony |

#### `/login` — Passkey sign-in

| Aspect | Spec |
|---|---|
| Purpose | WebAuthn authentication |
| Auth | Public (unauthenticated) |
| Loading | Checking session / preparing options |
| Empty | Sign-in CTA (passkey) + link to recovery |
| Error | Assertion failed; no credentials; rate limited |
| Active | Ceremony in progress → redirect `/app` |
| Partial | Conditional UI mediation unsupported — fallback instructions |
| Special | `expired-session` message banner; `offline` blocks |

#### `/recovery` — Recovery codes

| Aspect | Spec |
|---|---|
| Purpose | Account recovery when passkey unavailable |
| Auth | Public; rate-limited; consumes one recovery code |
| Loading | Validating rate-limit / preparing form |
| Empty | Code entry form |
| Error | Invalid code; locked out; exhausted codes |
| Active | Success → force passkey re-bind flow |
| Partial | Valid code but WebAuthn re-registration deferred |
| Special | `offline` blocks; never show remaining code count beyond existence |

#### `/auth/callback` — WebAuthn / OAuth-style return

| Aspect | Spec |
|---|---|
| Purpose | Complete browser-mediated auth return (if used) and finalize session cookie |
| Auth | Transient |
| Loading | Completing sign-in… |
| Empty | N/A |
| Error | State mismatch / CSRF / expired challenge |
| Active | Set session → redirect intended destination |
| Partial | N/A |
| Special | `expired-session` if challenge TTL elapsed |

#### `/offline` — Offline shell

| Aspect | Spec |
|---|---|
| Purpose | PWA offline fallback |
| Auth | N/A |
| Loading | N/A |
| Empty | Offline illustration + retry |
| Error | N/A |
| Active | Cached shell with last-known non-sensitive UI |
| Partial | Service worker present but API unreachable |
| Special | Always `offline`; no coordinates shown from cache |

---

### 5.2 App routes (`apps/user`)

All `/app*` routes require a valid owner session unless noted. Default specials: `expired-session` → `/login`; `offline` shows banner + limited cached UI.

#### `/app` — Home overview

| Aspect | Spec |
|---|---|
| Purpose | Snapshot: live devices, open alerts, trust summary, quick actions |
| Loading | Cards skeleton |
| Empty | No devices — CTA enroll |
| Error | Aggregate fetch failure |
| Active | Live counts + map teaser |
| Partial | Some device live feeds missing → stale badges |
| Special | `stale-location` on device chips; `permission-denied` N/A |

#### `/app/map` — Live map

| Aspect | Spec |
|---|---|
| Purpose | MapLibre map of live devices + geofences |
| Loading | Map chrome + basemap load |
| Empty | No live points — “Start a session or wait for telemetry” |
| Error | Tile/API failure |
| Active | Markers, accuracy circles, geofence polygons |
| Partial | Basemap OK but live WS degraded |
| Special | `stale-location`; `offline` (last non-coord chrome only) |

#### `/app/devices` — Device list

| Aspect | Spec |
|---|---|
| Purpose | List enrolled devices and status |
| Loading | Table/list skeleton |
| Empty | No devices — enroll CTA |
| Error | List API failure |
| Active | Devices with online/offline/revoked |
| Partial | Status unknown for some |
| Special | — |

#### `/app/devices/:id` — Device detail

| Aspect | Spec |
|---|---|
| Purpose | Device metadata, last live (if any), trust, revoke, sessions |
| Loading | Detail skeleton |
| Empty | N/A (404 if missing) |
| Error | Fetch/revoke failure |
| Active | Detail + actions |
| Partial | Live missing but history of trips exists |
| Special | `stale-location`; `permission-denied` on revoke if step-up required by policy |

#### `/app/enroll` — Enroll device

| Aspect | Spec |
|---|---|
| Purpose | Start enrollment; show code/QR; await device confirm |
| Loading | Creating enrollment challenge |
| Empty | Start form (label, platform) |
| Error | Challenge create/confirm failure |
| Active | Waiting for device confirmation (poll/WS) |
| Partial | Challenge created but device not yet online |
| Special | `offline` blocks start |

#### `/app/places` — Geofences list

| Aspect | Spec |
|---|---|
| Purpose | List geofences (“places”) |
| Loading | List skeleton |
| Empty | No places — create CTA |
| Error | List failure |
| Active | Named places with type/radius |
| Partial | Geometry unloadable for some |
| Special | — |

#### `/app/places/new` — Create geofence

| Aspect | Spec |
|---|---|
| Purpose | Draw/define geofence on map |
| Loading | Map + form init |
| Empty | Blank map editor |
| Error | Validation / create failure |
| Active | Editing geometry + save |
| Partial | Map OK, save disabled until valid polygon/circle |
| Special | `offline` blocks save |

#### `/app/places/:id` — Edit geofence

| Aspect | Spec |
|---|---|
| Purpose | View/edit/delete place |
| Loading | Load geometry |
| Empty | 404 |
| Error | Update/delete failure |
| Active | Editor with save/delete |
| Partial | Stale geometry vs server ETag conflict |
| Special | — |

#### `/app/alerts` — Active alerts

| Aspect | Spec |
|---|---|
| Purpose | Geofence and trust alerts |
| Loading | List skeleton |
| Empty | No active alerts |
| Error | Fetch failure |
| Active | Alert cards with ack/dismiss |
| Partial | Some alerts missing enrichment |
| Special | — |

#### `/app/trust` — Trust / confidence

| Aspect | Spec |
|---|---|
| Purpose | Aggregate and per-device trust assessments |
| Loading | Charts skeleton |
| Empty | No assessments yet |
| Error | Fetch failure |
| Active | Scores, signals, Simulated vs Provider labels |
| Partial | Device GPS only (no carrier) — not an accusation |
| Special | Never auto-accuse spoofing |

#### `/app/trips` — Trip list

| Aspect | Spec |
|---|---|
| Purpose | Recorded journeys |
| Loading | List skeleton |
| Empty | No trips — explain opt-in recording |
| Error | Fetch failure |
| Active | Trip list with duration/distance |
| Partial | Trip metadata without points yet |
| Special | — |

#### `/app/trips/:id` — Trip detail

| Aspect | Spec |
|---|---|
| Purpose | Replay path, export metadata, delete |
| Loading | Path fetch |
| Empty | 404 |
| Error | Points fetch failure |
| Active | Map polyline + stats |
| Partial | Truncated points (retention) |
| Special | — |

#### `/app/notifications` — Notification preferences / inbox

| Aspect | Spec |
|---|---|
| Purpose | In-app notification center + channel prefs |
| Loading | Inbox skeleton |
| Empty | No notifications |
| Error | Fetch/update failure |
| Active | Inbox + toggles |
| Partial | Prefs saved, push registration pending |
| Special | `permission-denied` for browser notification permission |

#### `/app/settings` — General settings

| Aspect | Spec |
|---|---|
| Purpose | Display name, theme, units, map prefs |
| Loading | Form skeleton |
| Empty | N/A |
| Error | Save failure |
| Active | Editable settings |
| Partial | Theme applied locally, sync pending |
| Special | `offline` — local theme only |

#### `/app/privacy` — Privacy controls

| Aspect | Spec |
|---|---|
| Purpose | Consents, retention, live-session controls, data export/delete |
| Loading | Consent load |
| Empty | Defaults shown |
| Error | Update failure |
| Active | Consent toggles + retention policy |
| Partial | Some consents pending confirmation |
| Special | — |

#### `/app/security` — Security & passkeys

| Aspect | Spec |
|---|---|
| Purpose | Manage passkeys, recovery codes, sessions |
| Loading | Credential list |
| Empty | Only bootstrap credential |
| Error | Ceremony / revoke failure |
| Active | Credential management |
| Partial | New recovery codes generated — must confirm download |
| Special | `offline` blocks WebAuthn |

---

### 5.3 Admin routes (`apps/admin`)

All `/admin*` require valid session **plus** fresh FIDO2 step-up (TTL short, e.g. 5–15 minutes). Without step-up → `permission-denied` challenge UI.

#### `/admin` — Admin home

| Aspect | Spec |
|---|---|
| Purpose | Ops overview: health, open incidents, last backup |
| Loading | Dashboard skeleton |
| Empty | Healthy empty state |
| Error | Health probe failure |
| Active | Status tiles |
| Partial | Some probes timeout |
| Special | `permission-denied` (no step-up) |

#### `/admin/health` — Service health

| Aspect | Spec |
|---|---|
| Purpose | core-api, ingest-gateway, camara-bridge, Postgres, Redis |
| Loading | Probing |
| Empty | N/A |
| Error | Aggregate unreachable |
| Active | Green/amber/red per dependency |
| Partial | Degraded dependency |
| Special | `permission-denied` |

#### `/admin/carriers` — Carrier / CAMARA status

| Aspect | Spec |
|---|---|
| Purpose | Mode (simulator/provider), connectivity, label policy |
| Loading | Fetch config |
| Empty | No subscriptions |
| Error | Bridge unreachable |
| Active | Carrier panel |
| Partial | Simulator OK, provider unset |
| Special | `permission-denied` |

#### `/admin/subscriptions` — CAMARA subscriptions

| Aspect | Spec |
|---|---|
| Purpose | List/create/revoke location / geofence subscriptions |
| Loading | List |
| Empty | None — create |
| Error | CRUD failure |
| Active | Subscription table |
| Partial | Remote sync lag |
| Special | `permission-denied` |

#### `/admin/events` — Inbound CAMARA events

| Aspect | Spec |
|---|---|
| Purpose | Recent CloudEvents (redacted); dedup hits |
| Loading | Feed |
| Empty | No events |
| Error | Query failure |
| Active | Event stream (no raw MSISDN/coords in UI logs) |
| Partial | Dedup table lag |
| Special | `permission-denied` |

#### `/admin/metrics` — Operational metrics

| Aspect | Spec |
|---|---|
| Purpose | Ingest rate, WS clients, alert rate, error budgets |
| Loading | Charts |
| Empty | No samples in window |
| Error | Metrics backend down |
| Active | Charts |
| Partial | Partial series |
| Special | `permission-denied` |

#### `/admin/audit` — Audit log

| Aspect | Spec |
|---|---|
| Purpose | Hash-chained audit_events viewer |
| Loading | Page |
| Empty | No events in filter |
| Error | Integrity check fail (critical banner) |
| Active | Filterable log |
| Partial | Chain verified to checkpoint only |
| Special | `permission-denied` |

#### `/admin/backups` — Backups

| Aspect | Spec |
|---|---|
| Purpose | List backups (7d retention), trigger, verify restore job |
| Loading | Inventory |
| Empty | No backups yet |
| Error | Backup job failure |
| Active | Inventory + actions |
| Partial | Backup exists, verify pending |
| Special | `permission-denied` |

#### `/admin/config` — Runtime config

| Aspect | Spec |
|---|---|
| Purpose | Safe runtime knobs (TTL display, retention, CAMARA mode read) |
| Loading | Load |
| Empty | N/A |
| Error | Save failure |
| Active | Form (secrets never shown) |
| Partial | Read-only secrets indicators |
| Special | `permission-denied`; mutations need step-up |

---

## 6. Cross-cutting UX requirements

1. Every interactive screen implements the five-state matrix.
2. Touch targets ≥ 44×44 CSS px (see DESIGN_SYSTEM).
3. WCAG 2.2 AA for contrast, focus, names, and motion preferences.
4. Live coordinates never written to `localStorage` / IndexedDB.
5. Simulated carrier evidence always visually distinct from Provider.
6. Missing carrier coverage must not imply spoofing.
7. Location-bearing HTTP uses `Cache-Control: no-store`.

---

## 7. Success criteria (product)

- Owner can bootstrap once, enroll a device, see live presence, create a geofence, receive an enter/exit alert, optionally record a trip, and manage privacy.
- Stopping a live session or revoking a device clears Redis live keys within TTL.
- Admin actions require fresh FIDO2 step-up and appear in the audit chain.
- CAMARA webhooks authenticate and dedupe; simulator mode is unmistakable.

---

## 8. Related documents

- [ARCHITECTURE.md](./ARCHITECTURE.md)
- [DESIGN_SYSTEM.md](./DESIGN_SYSTEM.md)
- [DATABASE.md](./DATABASE.md)
- [SECURITY.md](./SECURITY.md)
- [PRIVACY.md](./PRIVACY.md)
- [THREAT_MODEL.md](./THREAT_MODEL.md)
- [TEST_PLAN.md](./TEST_PLAN.md)
- [DEPLOYMENT.md](./DEPLOYMENT.md)
- [RUNBOOK.md](./RUNBOOK.md)
- [TASKS.md](./TASKS.md)
- [API_CONTRACTS.ts](./API_CONTRACTS.ts)
- [../contracts/openapi/openapi.yaml](../contracts/openapi/openapi.yaml)
- [../contracts/asyncapi/asyncapi.yaml](../contracts/asyncapi/asyncapi.yaml)
