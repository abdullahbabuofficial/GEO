# database/

Ownership: **Agent A6 (Infra/QA)**

PostgreSQL schema for GEO Sentinel: migrations under `migrations/` and non-production fixtures under `fixtures/`.

Apply with:

```bash
make migrate
# or
go run ./scripts up
```

Requires `DATABASE_URL` (see `.env.example`) as the **migration owner** (local Compose user `geo`). Extensions: PostGIS (required), TimescaleDB (optional; guarded), pgcrypto.

`011_app_role.sql` creates `geo_app` (`NOSUPERUSER`, `NOBYPASSRLS`) and is reversible (`011_app_role.down.sql`). Compose services use that role. `go run ./scripts down` reverts the latest applied migration that has a `.down.sql`. Files named `*.down.sql` are not applied by `up`.
