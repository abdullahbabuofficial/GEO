# GEO Sentinel — Runbook

Operational procedures for local and single-owner deployments.

---

## 1. On-call quick reference

| Symptom | First check |
|---|---|
| Cannot login | Session store, WebAuthn RP ID/origins, clock skew |
| No live points | ingest-gateway, device auth, Redis, TTL |
| Stale map | Redis TTL, WS fan-out, client offline banner |
| Alerts missing | Geofence enabled, geospatial eval, alerts table |
| Admin 403 | Step-up expired — re-assert passkey |
| Webhook failures | Secret mismatch, dedup, bridge logs (redacted) |
| Audit integrity fail | Freeze writes; verify chain; restore from backup if needed |

---

## 2. Health checks

1. Open `/admin/health` (after step-up) or query `/api/v1/admin/health`.
2. Expect dependencies: `core-api`, `ingest-gateway`, `camara-bridge`, `postgres`, `redis`.
3. Amber = degraded (e.g. CAMARA simulator down); red = serving path broken.

Local:

```bash
docker compose -f infrastructure/docker/docker-compose.yml ps
curl -fsS https://localhost:8443/api/v1/admin/health  # needs auth in real deploy
```

---

## 3. Bootstrap (first install)

1. `make bootstrap && make bootstrap-owner`
2. Set `GEO_OWNER_BOOTSTRAP_TOKEN` in `.env`
3. `make migrate && make dev`
4. Visit `/setup`; create passkey
5. Confirm setup endpoint now rejects; store recovery codes offline
6. Clear bootstrap token from env after success

---

## 4. Live location incidents

### 4.1 Presence not updating

1. Confirm device status `active` and not revoked.
2. Check ingest-gateway connections / auth errors (no coords in logs).
3. `EXISTS` Redis key `live:device:{id}` — do not print value in shared logs.
4. Confirm `LIVE_LOCATION_TTL_SECONDS=90` and device send interval < TTL.
5. Verify owner `/ws/v1/live` subscription.

### 4.2 Emergency clear live state

```text
DEL live:device:{device_id}
# refresh owner index membership
```

Prefer API: stop session + revoke device for forensic-safe handling.

---

## 5. Device revoke

1. Owner: `/app/devices/:id` → Revoke (or API).
2. Confirm: device status `revoked`; Redis live deleted; WS disconnected.
3. Audit event recorded.
4. If compromise suspected: rotate field encryption only if enrollment secrets may exist; rotate session by logout-all.

---

## 6. CAMARA webhook failures

1. Check `CAMARA_MODE` and webhook secret sync with carrier/simulator.
2. Inspect recent `/admin/events` (redacted).
3. Duplicate storms → verify dedup table growth; confirm 200 idempotent responses.
4. Signature failures → rotate secret with dual-accept window if supported; else coordinated cutover.
5. Ensure Simulated/Provider label matches mode.

---

## 7. Backups

### 7.1 Take backup

- Trigger from `/admin/backups` or scheduled job.
- Retention **7 days**.
- Store encrypted; verify object exists.

### 7.2 Restore drill (quarterly recommended)

1. Provision isolated Postgres.
2. Restore dump; run migrations if needed.
3. Point staging services at restored DB (not production Redis).
4. Verify login, device list, latest trip sample.
5. Record drill in audit / ops notes.
6. Destroy isolated environment.

### 7.3 Production restore

1. Announce maintenance; stop writers (ingest/API).
2. Restore to new volume or verified point-in-time.
3. Start API; invalidate all sessions; owner re-login.
4. Live state starts empty (expected).
5. Audit the restore action.

---

## 8. Audit chain break

1. Mark `/admin/audit` integrity status critical.
2. Stop non-essential admin mutations.
3. Export current chain segment; compare to last known-good backup hash checkpoint.
4. If disk corruption: restore DB; if malicious write: treat as intrusion — rotate credentials, revoke devices, force passkey review.
5. Do not “repair” by rewriting history without an explicit owner decision.

---

## 9. Key rotation

| Secret | Procedure |
|---|---|
| `FIELD_ENCRYPTION_KEY` | Dual-key decrypt; re-encrypt rows; drop old key |
| `CAMARA_WEBHOOK_SECRET` | Dual-accept or maintenance window |
| Session signing / cookie | Invalidate sessions; owner re-login |
| Bootstrap token | Single-use; never reuse |

---

## 10. Retention jobs

Confirm cron/worker:

- Trips / points past `retention_until` (default 7d)
- Audit > 90d
- Backups > 7d
- CAMARA dedup cleanup

On failure: alert; do not disable jobs silently.

---

## 11. Paging / severity

| Sev | Example | Response |
|---|---|---|
| SEV1 | Auth total outage; data leak suspicion | Immediate; revoke sessions; patch |
| SEV2 | Ingest down; live unavailable | Fix service; owner notify |
| SEV3 | Simulator down; metrics lag | Business hours |
| SEV4 | Cosmetic admin UI | Backlog |

---

## 12. Contacts

Private single-owner project: repository owner is the escalation path. Do not file public issues for location exposure incidents.
