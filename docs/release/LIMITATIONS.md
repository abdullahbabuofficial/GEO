# GEO Sentinel — Remaining Limitations Report

Do not treat simulated capabilities as production carrier readiness.

## Verified

- Three Go services + shared libraries; Compose soak healthy
- OpenAPI/AsyncAPI contracts; migrations applied in soak
- Owner bootstrap; enroll returns `device_id` + one-time `device_token`
- Live Redis TTL ≤ 90s; revoke clears live keys; trip ack-after-commit interfaces
- Confidence engine v1; CAMARA simulator + hardened webhook dedupe
- Installable PWA with live API wiring for primary routes + settings/privacy/security
- Terra Draw circle editor; PMTiles protocol hook; Android/iOS scaffolds with permission/stream fixes

## Remaining gaps

| Area | Limitation |
|---|---|
| WebAuthn | Scaffold ceremonies; needs hardware-key polish on HTTPS RP |
| PMTiles | Protocol + style resolver ready; full region packs stay owner-hosted (not in git) |
| CAMARA provider | Simulator only |
| Auth Postgres writes | Some paths still memory-fallback — restart loses owner state until fully wired |
| Native | No physical-device validation; iOS needs macOS CI |
| E2E / axe | Specs present; gated on `GEO_E2E_LIVE=1` |
| Scale bench | Optional 50k-device benchmark not run |
| GitHub Actions | Account billing blocks runners |

## External approvals still required

- Production HTTPS hosting / DNS
- Real CAMARA provider onboarding
- Physical device QA
- Any public exposure of the private deployment
