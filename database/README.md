# database/

Ownership: **Agent A6 (Infra/QA)**

PostgreSQL schema for GEO Sentinel: migrations under `migrations/` and non-production fixtures under `fixtures/`.

Apply with:

```bash
make migrate
# or
go run ./scripts/migrate.go up
```

Requires `DATABASE_URL` (see `.env.example`). Extensions: PostGIS (required), TimescaleDB (optional; guarded), pgcrypto.
