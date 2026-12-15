# GEO Sentinel

Private, enterprise-grade location intelligence for a single owner.

Monitor enrolled devices, manage geofences, inspect location confidence, receive alerts, and optionally record journeys. Live tracking is volatile by default; route history requires explicit recording.

## Stack

| Layer | Technology |
|---|---|
| Web | React, TypeScript, Vite, Tailwind, Radix, MapLibre |
| API | Go, Chi, pgx — `core-api`, `ingest-gateway`, `camara-bridge` |
| Data | PostgreSQL + PostGIS + TimescaleDB, volatile Redis |
| Auth | WebAuthn / FIDO2 passkeys |
| Infra | Docker Compose, Nginx, Helm, OpenTelemetry |

## Quick start

```bash
cp .env.example .env
make bootstrap
make bootstrap-owner   # writes .secrets/bootstrap.token
# put token into .env as GEO_OWNER_BOOTSTRAP_TOKEN
make migrate
make dev
```

Open the PWA at the URL printed by Compose (HTTPS via Nginx). Complete `/setup` once, then use passkeys at `/login`.

## Make targets

| Target | Purpose |
|---|---|
| `make bootstrap` | Install deps, validate compose |
| `make bootstrap-owner` | One-time owner bootstrap token |
| `make dev` | Run local stack |
| `make migrate` | Apply DB migrations |
| `make simulate` | Device + CAMARA simulators |
| `make test` | Unit / package tests |
| `make e2e` | Playwright |
| `make security` | Secret / container scans |
| `make verify` | Local quality gate |

## Documentation

Start with [`docs/SPEC.md`](docs/SPEC.md), [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md), and [`docs/TASKS.md`](docs/TASKS.md). Agent rules: [`AGENTS.md`](AGENTS.md).

## Privacy highlights

- Live coordinates live in Redis only (≤ 90 seconds) and are cleared on stop/revoke.
- Trip points are stored only when you explicitly start recording.
- Carrier evidence from the CAMARA sandbox is labeled **Simulated** until a real provider is approved.

## License

Private. All rights reserved by the repository owner.
