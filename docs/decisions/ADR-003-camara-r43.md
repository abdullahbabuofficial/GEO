# ADR-003 — CAMARA carrier events (R3.x / CloudEvents)

## Status

Accepted

## Context

Location confidence improves when network-derived signals corroborate device GNSS. GSMA CAMARA APIs expose operator capabilities via event-driven patterns. GEO Sentinel must integrate without treating carrier data as ground truth or enabling silent spoofing accusations. Local development needs a simulator.

## Decision

- Implement `camara-bridge` to ingest **CAMARA-style CloudEvents** at `POST /webhooks/camara`.
- Align event envelopes with CAMARA **Release 3.x**-era patterns (CloudEvents JSON; subscription-based location / geofencing notifications). Exact provider field mapping is versioned in schemas (`CamaraCloudEvent`).
- Default `CAMARA_MODE=simulator` with dedicated simulator service.
- Authenticate webhooks (shared secret / signature); **durable dedup** on event `id`.
- Persist subscription metadata in `camara_subscriptions`; never log raw MSISDN or coordinates.
- Feed a **TrustAssessment** enrichment path that labels evidence **Simulated** vs **Provider**.
- Missing carrier coverage must **not** auto-accuse spoofing.

## Consequences

- Bridge is a separate deployable for blast-radius isolation.
- Provider onboarding requires secret management and consent `camara_enrichment`.
- Schema evolution must remain backward compatible for simulator fixtures.
- Admin UI needs carriers, subscriptions, and events views.

## Alternatives considered

| Alternative | Why rejected |
|---|---|
| Direct device-only trust | Weaker signal; still needed as fallback |
| Polling operator APIs only | Poor real-time; more credentials on core-api |
| Storing full raw payloads indefinitely | Privacy / retention risk |

## References

- [ARCHITECTURE.md](../ARCHITECTURE.md) CAMARA webhook sequence
- `contracts/schemas/CamaraCloudEvent.json`
- OpenAPI `/webhooks/camara` and `/api/v1/admin/*`
