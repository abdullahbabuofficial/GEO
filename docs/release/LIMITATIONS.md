# GEO Sentinel — Remaining Limitations Report

Generated as Phase 6 release evidence. Do not treat simulated capabilities as production carrier readiness.

## Verified in this scaffold

- Monorepo with three Go services, shared internal libraries, Compose/Helm/Nginx skeletons
- OpenAPI 3.1 + AsyncAPI contracts and JSON schemas
- Owner bootstrap, WebAuthn ceremony scaffolds, device enrollment/revoke (in-memory + pgx path)
- Live-only Redis TTL semantics and trip ack-after-commit interfaces
- Confidence engine ruleset v1 with unit tests
- CAMARA r4.3-oriented simulator + bridge webhook auth/dedup
- Installable user PWA with full route inventory and five UI states
- Android/iOS native source scaffolds (iOS requires macOS to compile)

## Explicitly not production-ready yet

| Area | Limitation |
|---|---|
| WebAuthn | Ceremony scaffolds; needs HTTPS RP ID hardening and hardware key UX polish |
| Live map | Uses browser geolocation + mock/demo feeds; production WS fan-out needs long-run soak |
| Terra Draw / PMTiles | Editor UI scaffolded; full self-hosted PMTiles region packs not bundled |
| CAMARA provider | Simulator only — no real telecom credentials |
| Native | Android/iOS not validated on physical devices in this environment |
| Scale bench | 50k-device optional benchmark not executed |
| Backups | Restore drill documented; automated scheduled backups need ops enablement |
| E2E | Playwright live suite gated on `GEO_E2E_LIVE=1` |

## Privacy assertions held

- Live coordinates designed for Redis TTL ≤ 90s only
- Trip storage requires explicit recording mode
- Log redaction helpers reject coordinate/token keys
- Admin UI and CAMARA UI label **simulated** evidence

## External approvals still required

- Production HTTPS hosting / DNS
- Real CAMARA provider onboarding
- Physical device QA labs
- Any public exposure of the private deployment
