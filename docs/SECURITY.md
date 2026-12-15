# GEO Sentinel — Security

**Companion:** Root `SECURITY.md` (reporting); [THREAT_MODEL.md](./THREAT_MODEL.md); [PRIVACY.md](./PRIVACY.md)

---

## 1. Security objectives

1. Protect the single owner’s authentication material and session integrity.
2. Prevent unauthorized access to device telemetry, geofences, trips, and alerts.
3. Keep live location **volatile** and non-cacheable.
4. Authenticate and deduplicate carrier webhooks.
5. Make administrative actions step-up gated and auditable.
6. Fail closed: prefer availability loss over silent data exposure.

---

## 2. Authentication

### 2.1 Owner — WebAuthn / FIDO2

- Passkeys are the primary authenticator (see ADR-001).
- `/setup` consumes a one-time `GEO_OWNER_BOOTSTRAP_TOKEN`; registration is disabled afterward.
- Recovery codes are single-use, hashed at rest, rate-limited.
- Session cookie: `HttpOnly`, `Secure`, `SameSite=Lax` (or `Strict` where compatible), name `geo_session`.
- Session server-side record stores **token hash only**.

### 2.2 Admin step-up

- `/admin` and `/api/v1/admin/*` mutations (and sensitive reads) require fresh hardware-backed assertion.
- Step-up TTL is short (5–15 minutes); stored on `sessions.step_up_expires_at`.
- Soft authenticators alone are insufficient for step-up when a hardware-bound credential exists.

### 2.3 Device authentication

- Devices receive enrollment-bound credentials after confirm.
- Ingest-gateway rejects unknown/revoked devices.
- Revoke immediately deletes live Redis keys and invalidates device credentials.

---

## 3. Browser security controls

| Control | Requirement |
|---|---|
| **TLS** | HTTPS only in deployed environments; local via Nginx |
| **HSTS** | `Strict-Transport-Security` on HTTPS responses |
| **CSP** | Strict Content-Security-Policy; no inline scripts in production builds; MapLibre/PMTiles allowlisted |
| **CSRF** | Double-submit cookie (`geo_csrf`) on cookie-authenticated mutations |
| **Frame** | `X-Frame-Options: DENY` / `frame-ancestors 'none'` |
| **Referrer** | `Referrer-Policy: no-referrer` or `same-origin` |
| **Permissions-Policy** | Disable unused powerful APIs |
| **Cache** | Location APIs: `Cache-Control: no-store` |

---

## 4. API security

- All `/api/v1/*` owner routes require valid session except auth bootstrap/login/recovery.
- Mutations accept `Idempotency-Key` (UUID/string); replay returns first result.
- Typed errors (`unauthorized`, `forbidden`, `validation_error`, `conflict`, `rate_limited`, `step_up_required`).
- Rate limits on auth, recovery, enroll, and webhook endpoints.
- No coordinates, MSISDN, tokens, or location URLs in logs or traces.

---

## 5. CAMARA webhook authentication

- `POST /webhooks/camara` verifies shared secret and/or signature headers before parse.
- Deduplicate on CloudEvent `id` via `camara_events_dedup`.
- Reject unsigned events in provider mode; simulator mode uses dedicated secret.
- Bridge never trusts client-supplied owner_id without subscription mapping.

---

## 6. Data protection

| Data | Control |
|---|---|
| Live location | Redis TTL ≤ 90s; explicit DEL on stop/revoke |
| Trip points | Opt-in; encrypted backups; retention 7d default |
| Field secrets | AES-GCM with `FIELD_ENCRYPTION_KEY` |
| Backups | Encrypted at rest; **7-day** retention |
| Audit | Hash chain; **90-day** retention |
| Redis | No AOF reliance for live keys; no session secrets in Redis |

---

## 7. Secrets management

- Secrets via environment / secret manager — never committed.
- `.env` is gitignored; `.env.example` has empty placeholders.
- Rotate `FIELD_ENCRYPTION_KEY`, webhook secrets, and bootstrap tokens per RUNBOOK.
- CI scans: gitleaks, dependency audit, container scan (`make security`).

---

## 8. Supply chain & infrastructure

- Pin toolchains (`.nvmrc`, Go toolchain, pnpm).
- Minimal container images; non-root users.
- Network policies: only Nginx exposes public ports; DB/Redis internal.
- Helm values separate secrets from config.

---

## 9. Logging & monitoring

- Structured logs with request IDs; PII/location scrubbers mandatory.
- Alert on: auth anomaly rates, webhook verify failures, audit chain breaks, backup failures.
- Admin health aggregates dependency probes without leaking secrets.

---

## 10. Vulnerability handling

1. Report privately to repository owner (see root SECURITY.md).
2. Assess impact on location confidentiality and auth bypass first.
3. Patch, rotate affected credentials, document in audit log.
4. Do not open public issues that disclose exploitability of tracking data.
