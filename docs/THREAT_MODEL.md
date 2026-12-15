# GEO Sentinel — Threat Model

**Method:** Practical STRIDE-oriented review for a single-owner private deployment  
**Assets:** Owner account, live location, trip history, geofences, admin controls, audit integrity

---

## 1. Scope

**In scope:** Web apps, Go services, Redis live plane, Postgres, CAMARA webhook path, device ingest WS, backups.

**Out of scope:** Physical seizure of a powered-on enrolled phone (mitigate via OS controls); nation-state TRA against TLS endpoints without additional hardening assumptions.

---

## 2. Trust boundaries

```
[Owner browser] --TLS--> [Nginx] --> [core-api / ingest / camara-bridge]
[Enrolled device] --WSS--> [Nginx] --> [ingest-gateway]
[CAMARA/sim] --TLS--> [Nginx] --> [camara-bridge]
[Services] --> [Postgres] ; [Redis]
```

Untrusted: public network, device OS compromise, carrier/simulator network, malicious browser extensions.

---

## 3. Assets & impact

| Asset | Confidentiality | Integrity | Availability |
|---|---|---|---|
| Live location | Critical | High | Medium |
| Trip history | Critical | High | Medium |
| Passkeys / sessions | Critical | Critical | High |
| Geofences | High | High | Medium |
| Audit chain | Medium | Critical | Medium |
| Admin config | High | Critical | High |
| Backups | Critical | High | Medium |

---

## 4. Adversaries

| Adversary | Goals |
|---|---|
| External anonymous | Account takeover, scrape location APIs |
| Stolen session cookie | Impersonate owner until expiry |
| Malicious/compromised device | Inject false telemetry |
| Webhook spoofing | Forge carrier evidence |
| Insider with host access | Read DB/Redis/backups |
| Curious CDN/cache | Retain location responses |

---

## 5. STRIDE summary

### Spoofing

| Threat | Mitigation |
|---|---|
| Fake owner login | WebAuthn; no password DB; recovery rate limits |
| Fake device | Enrollment confirm + device credentials; revoke |
| Fake CAMARA events | Webhook secret/signature; dedup |
| Fake admin | Fresh FIDO2 step-up bound to session |

### Tampering

| Threat | Mitigation |
|---|---|
| Modify trip points | AuthZ + RLS; audit on delete; TLS |
| Break audit history | Hash chain; integrity check in admin |
| Replay mutations | Idempotency-Key + CSRF |

### Repudiation

| Threat | Mitigation |
|---|---|
| Deny admin action | Hash-chained `audit_events` with actor metadata |

### Information disclosure

| Threat | Mitigation |
|---|---|
| Live coords in logs/CDN | Scrubbers; `Cache-Control: no-store`; Redis TTL |
| DB dump exposure | Encrypted backups; 7d retention; access control |
| Cross-owner leak | Single owner + RLS defense-in-depth |
| Error messages leak | Typed errors; no stack traces to clients |

### Denial of service

| Threat | Mitigation |
|---|---|
| Auth flooding | Rate limits |
| WS flood | Per-device quotas; connection limits |
| Webhook flood | Auth fail-fast + rate limits |

### Elevation of privilege

| Threat | Mitigation |
|---|---|
| Call admin APIs without step-up | `step_up_required` enforced server-side |
| Device reads owner data | Devices cannot call owner REST with device creds |
| Setup after bootstrap | Setup endpoint disabled |

---

## 6. Location-specific threats

| Threat | Notes | Mitigation |
|---|---|---|
| Stale map as “current” | UX risk | `stale-location` state; TTL 90s |
| Spoofed GPS | Not fully solvable | TrustAssessment advisory; no auto-accusation |
| Simulated evidence mistaken for real | Safety/privacy UX | Mandatory Simulated label |
| Trip recorded without consent | Privacy | Explicit session start + consent |

---

## 7. Residual risks (accepted)

1. A compromised enrolled device can emit false live points until revoke.
2. Hardware passkey phishing resistance depends on RP ID / origin configuration.
3. Host-level attackers with decryption keys can read durable trips/backups — mitigate with key management and host hardening.
4. Trust scores are probabilistic; product must not claim tamper-proof tracking.

---

## 8. Security test alignment

See [TEST_PLAN.md](./TEST_PLAN.md): WebAuthn flows, CSRF negatives, webhook auth negatives, Redis TTL expiry, audit chain verify, `no-store` headers, step-up enforcement.
