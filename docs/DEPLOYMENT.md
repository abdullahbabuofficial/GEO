# GEO Sentinel — Deployment

**Local:** Docker Compose + Nginx TLS  
**Prod-shaped:** Helm charts under `infrastructure/helm`

---

## 1. Environments

| Env | Purpose | Notes |
|---|---|---|
| `development` | Laptop / CI compose | Simulator CAMARA default |
| `staging` | Pre-prod | Provider optional; synthetic devices |
| `production` | Single-owner deploy | Secrets from vault; backups on |

---

## 2. Dependencies

| Component | Requirement |
|---|---|
| PostgreSQL | 16+ with PostGIS + TimescaleDB |
| Redis | 7+; live keys ephemeral (no durable reliance) |
| Nginx | TLS termination, CSP, HSTS, WS upgrade |
| OTEL collector | Optional but recommended |

Services: `core-api`, `ingest-gateway`, `camara-bridge`.

### WebAuthn behind nginx or Tailscale

Set `GEO_RP_ID` to the site hostname only, for example `host.tailnet.ts.net`. Do not include a scheme or port.

Set `GEO_RP_ORIGINS` to every browser origin, comma-separated. Omit the port on 443 and 80. Keep it when the browser uses another port, for example `https://host.tailnet.ts.net,https://host.tailnet.ts.net:8443,https://localhost:8443`.

Compose nginx forwards `Host` and `X-Forwarded-Host` as `$host` (lowercased, no port). It appends `:$server_port` only when nginx itself listens on a port other than 80 or 443. A Docker publish of `8443:443` still listens on 443 inside the container, so the forwarded host has no port; the browser `Origin` (`https://localhost:8443`) is what WebAuthn checks and must be listed in `GEO_RP_ORIGINS`. The Helm ingress uses the controller default `$host` and must not be switched to `$http_host`.

---

## 3. Configuration

Copy `.env.example` → `.env` (never commit).

Critical variables:

| Variable | Purpose |
|---|---|
| `GEO_OWNER_BOOTSTRAP_TOKEN` | One-time setup (empty after use) |
| `GEO_BASE_URL` / `GEO_RP_ID` / `GEO_RP_ORIGINS` | WebAuthn RP. There is no separate `GEO_WEBAUTHN_*` variable. |
| `DATABASE_URL` | Postgres |
| `REDIS_URL` | Live state |
| `LIVE_LOCATION_TTL_SECONDS` | Default `90` |
| `FIELD_ENCRYPTION_KEY` | AES-GCM field encryption |
| `CAMARA_MODE` | `simulator` \| `provider` |
| `CAMARA_WEBHOOK_SECRET` | Webhook auth |
| `SESSION_TTL_SECONDS` | Session lifetime |

See [SECURITY.md](./SECURITY.md) for cookie/CSP expectations.

---

## 4. Local deploy

```bash
cp .env.example .env
make bootstrap
make bootstrap-owner   # write token into .env
make migrate
make dev
```

Optional: `make simulate` for device + CAMARA simulators.

Open HTTPS URL from Compose/Nginx. Complete `/setup`, then `/login`.

---

## 5. Migrations

```bash
make migrate
```

- Run migrator job before rolling new API versions that need schema.
- Forward-only; backup before migrate in staging/production.

---

## 6. Helm (outline)

Charts expected under `infrastructure/helm`:

- Deployments for three services
- Postgres/Redis (or external managed)
- Ingress with TLS
- NetworkPolicies restricting DB/Redis
- Resource limits; probes on `/healthz` (service-local)

Values must not contain raw secrets — use sealed secrets / external secrets operator / cloud secret refs.

---

## 7. TLS & edge

- Terminate TLS at Nginx/Ingress.
- Enable HSTS on HTTPS.
- WebSocket upgrade for `/ws/v1/*`.
- Do not put CDN caching in front of `/api/v1/locations/*` or WS.

---

## 8. Backups

| Policy | Value |
|---|---|
| Frequency | At least daily (+ pre-migrate) |
| Retention | **7 days** |
| Encryption | At rest with dedicated backup key |
| Contents | Postgres logical dump (exclude ephemeral Redis) |
| Verify | Periodic restore drill (RUNBOOK) |

---

## 9. Retention jobs

Schedule:

- Trip purge where `retention_until < now()` (default 7d)
- Audit purge > 90d (after optional export)
- CAMARA dedup cleanup
- Backup lifecycle 7d

---

## 10. Observability

- OTLP endpoint via `OTEL_EXPORTER_OTLP_ENDPOINT`
- Metrics: ingest rate, WS clients, webhook failures, auth failures
- Alerts: webhook auth fail spike, audit chain break, backup failure, disk

---

## 11. Rollout strategy

1. Backup
2. Migrate
3. Deploy `camara-bridge` → `core-api` → `ingest-gateway` (or simultaneous if compatible)
4. Smoke: login, live point, health
5. Watch error budgets 30–60 minutes

Rollback: previous container images; DB rollback only with tested down-migration or restore (prefer restore).

---

## 12. CAMARA mode switch

1. Confirm consent `camara_enrichment`
2. Set secrets; `CAMARA_MODE=provider`
3. Create subscriptions via admin
4. Verify events; ensure UI shows **Provider** not Simulated
5. Document in audit log

Never silently switch labels.
