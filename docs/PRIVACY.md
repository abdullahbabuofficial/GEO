# GEO Sentinel — Privacy

**Product stance:** Live-only by default; durable history is an explicit choice.

---

## 1. Privacy principles

1. **Data minimization** — collect only what the feature requires.
2. **Live-only default** — presence coordinates are volatile (Redis ≤ 90s).
3. **Purpose limitation** — consents gate live tracking, trip recording, and carrier enrichment.
4. **Owner control** — the single owner can stop sessions, revoke devices, delete trips, and adjust retention.
5. **Transparency** — Simulated vs Provider carrier evidence is always labeled.
6. **No public sharing** — no public location links, guest access, or marketing telemetry of coordinates.

---

## 2. Data categories

| Category | Examples | Storage | Default lifetime |
|---|---|---|---|
| Account | Display name, passkey public material | Postgres | Until owner deletes / redeploy |
| Auth recovery | Recovery code hashes | Postgres | Until rotated/consumed |
| Device metadata | Label, platform, status | Postgres | Until revoke + purge policy |
| **Live location** | Lat/lon, accuracy | **Redis only** | **≤ 90 seconds** |
| Trip geometry | Points along a journey | Timescale `trip_points` | **7 days** default |
| Geofences | Named places | Postgres | Until deleted |
| Alerts | Enter/exit notices | Postgres | Until dismiss + retention |
| Consents | Purpose flags | Postgres | Until changed |
| Audit | Security/ops actions | Postgres hash chain | **90 days** |
| Carrier events | Dedup ids, redacted meta | Postgres | ≥ 7 days dedup window |
| Backups | Encrypted DB dumps | Object storage | **7 days** |

---

## 3. Live-only tracking

- Starting a live session writes presence to Redis with TTL 90s.
- Refreshing telemetry renews TTL.
- Stopping a session or revoking a device **deletes** live keys immediately.
- UI must not persist coordinates in `localStorage`, IndexedDB, or service-worker caches.
- HTTP responses that include location use `Cache-Control: no-store`.

Live ack on the device WebSocket means **volatile accept**, not durable storage.

---

## 4. Trip recording (opt-in)

- Recording starts only via explicit `POST /api/v1/sessions/start` with record intent (or equivalent trip API).
- Trip point ack is sent **after** durable commit to Postgres/Timescale.
- Default retention **7 days**; owner may shorten via `/app/privacy`.
- Deleting a trip deletes its points.

---

## 5. Consents

Managed at `/app/privacy` and `/api/v1/consents/*`:

| Purpose | Meaning |
|---|---|
| `live_tracking` | Allow enrolled devices to publish live presence |
| `trip_recording` | Allow durable trip points when recording |
| `camara_enrichment` | Allow carrier signals for trust assessment |
| `notifications` | Allow alert delivery channels |

Revoking consent stops the corresponding processing promptly (live keys cleared; new trip points rejected; enrichment paused).

---

## 6. Carrier (CAMARA) data

- Default mode is **simulator**; UI/API label **Simulated**.
- Provider mode requires explicit configuration and consent.
- Missing carrier coverage never auto-accuses spoofing.
- Webhook payloads are verified, deduplicated, and stored in redacted form.

---

## 7. Logging & observability

Forbidden in logs, traces, metrics labels, and exception reports:

- Coordinates and geohashes of live/trip points
- MSISDN / phone numbers
- Session tokens, recovery codes, bootstrap tokens
- Location-bearing URLs or map deep links with coordinates

---

## 8. Access & disclosure

- Only the authenticated owner (and step-up admin surface of the same owner) can access personal location data.
- No third-party analytics SDKs that exfiltrate location.
- Exports (if offered) are owner-initiated, encrypted in transit, and audited.

---

## 9. Deletion & retention summary

| Action | Effect |
|---|---|
| Stop live session | DEL Redis live keys |
| Revoke device | Credentials invalid; live cleared; enrollment secrets wiped |
| Delete trip | Points removed |
| Retention job | Enforces 7d trips, 90d audit, 7d backups |
| Full wipe | Runbook procedure for redeploy / owner offboarding |

---

## 10. User-facing privacy copy (guidelines)

- Prefer “Live location expires within 90 seconds” over vague “we don’t store location.”
- Prefer “Recording saves this journey until [date]” when trips are active.
- Always show Simulated/Provider badges on trust views.
