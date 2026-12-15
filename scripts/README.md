# scripts/

Ownership: **Agent A6 (Infra/QA)**

| Script | Purpose |
|---|---|
| `migrate.go` | Apply `database/migrations/*.sql` via pgx |
| `bootstrap_check.sh` | Validate local toolchain + compose config |
| `generate_bootstrap_token.sh` | One-time owner bootstrap token → `.secrets/` |
| `generate_dev_certs.sh` | Self-signed TLS for local nginx |
| `redaction_check.sh` | Fail if sample logs contain lat/lon patterns |
| `soak.sh` | Minimal compose soak: healthz, bootstrap, enroll, simulate path, Redis TTL |
