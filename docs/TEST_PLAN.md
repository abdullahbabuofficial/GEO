# GEO Sentinel — Test Plan

**Gates:** Align with [TASKS.md](./TASKS.md) phases G0–G6  
**Commands:** `make test`, `make e2e`, `make security`, `make verify`

---

## 1. Test layers

| Layer | Location | Purpose |
|---|---|---|
| Unit | `services/*`, `internal/*`, `packages/*` | Pure logic, geo, crypto helpers |
| Integration | `tests/integration` | API + DB + Redis |
| Contract | OpenAPI/AsyncAPI + generated client | Schema conformance |
| E2E | `tests/e2e` (Playwright) | Critical owner journeys |
| A11y | `tests/accessibility` | WCAG 2.2 AA smoke |
| Performance | `tests/performance` | Ingest throughput, map load |
| Security | `make security` + negative tests | Secrets, headers, authz |

---

## 2. Priority journeys (E2E)

| ID | Journey | Acceptance |
|---|---|---|
| E1 | Bootstrap owner | `/setup` once; second attempt denied |
| E2 | Passkey login | `/login` → `/app` |
| E3 | Enroll device | Pending → active with simulator |
| E4 | Live map | Point appears; expires/stales ≤ 90s without refresh |
| E5 | Geofence alert | Enter triggers alert; ack works |
| E6 | Trip record | Start → points → stop; ack after durable commit |
| E7 | Privacy stop | Stop session clears live |
| E8 | Admin step-up | Health denied then allowed after FIDO2 |
| E9 | Recovery | One code works; reuse fails |
| E10 | Offline shell | `/offline` renders without coords cache |

---

## 3. API / integration cases

### Auth

- Setup with valid/invalid/expired bootstrap token
- Login options/verify success and failure
- Logout revokes session
- CSRF missing → 403
- Rate limit recovery

### Devices

- List empty/active
- Enroll start idempotency
- Confirm wrong code → error
- Revoke clears Redis live key

### Sessions & live

- Start/pause/stop
- `GET /api/v1/locations/live` returns `Cache-Control: no-store`
- TTL expiry removes presence

### Geofences / trips / alerts / consents

- CRUD validation (geometry)
- Trip points pagination
- Alert ack/dismiss
- Consent revoke stops enrichment

### Admin

- Without step-up → `step_up_required`
- Health aggregate
- Audit chain verify endpoint/logic
- Backup trigger (stub/local)

### Webhooks

- Valid signature accepted
- Invalid signature rejected
- Duplicate `id` → idempotent 200

---

## 4. WebSocket / AsyncAPI

| Case | Expect |
|---|---|
| Telemetry auth failure | Close / reject |
| Live ack | Immediate after Redis accept |
| Trip ack | Only after DB commit |
| Fan-out to owner live WS | Update matches schema `LiveUpdate` |
| Malformed TelemetryPoint | Error frame; no write |

---

## 5. UI state matrix

For each route in [SPEC.md](./SPEC.md), automated or checklist coverage of:

- loading, empty, error, active, partial
- permission-denied (admin), offline, stale-location, expired-session where applicable

Viewports: **320, 375, 768, 1280, 1920**.

---

## 6. Accessibility

- Keyboard path: login, enroll, alerts ack, place create
- Focus visible; contrast AA on dark/light
- Touch targets ≥ 44px on mobile nav
- Live region announces new alerts and offline

---

## 7. Security tests

| Test | Expect |
|---|---|
| Location response headers | `Cache-Control: no-store` |
| Admin without step-up | Forbidden / step_up_required |
| Webhook without secret | 401/403 |
| Session cookie flags | HttpOnly Secure |
| Log fixture under ingest | No lat/lon substrings |
| gitleaks / trivy | Clean or waived with reason |

---

## 8. Performance (smoke)

| Metric | Target (local/dev) |
|---|---|
| Telemetry ingest | ≥ 50 pts/s single device sustained without ack errors |
| Live WS latency | p95 < 500ms local |
| Map first paint | Basemap interactive < 3s on desktop cold cache |

Not production SLOs until DEPLOYMENT baselines exist.

---

## 9. Privacy regression

- After stop/revoke: Redis key absent
- Service worker cache audit: no coordinate JSON
- Simulated badge present whenever `mode=simulator`

---

## 10. Exit criteria per gate

| Gate | Evidence |
|---|---|
| G0 | Scaffold docs/contracts present; `make bootstrap` documented |
| G1 | Design tokens + route shells five states |
| G2 | Auth E2E green |
| G3 | Live TTL + geofence alert integration green |
| G4 | CAMARA webhook auth+dedup green |
| G5 | Native/simulator enroll path green |
| G6 | `make verify` + security scans + runbook drill notes |
