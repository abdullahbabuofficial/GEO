# infrastructure/docker/

Ownership: **Agent A6 (Infra/QA)**

- `docker-compose.yml` — local stack (PostGIS, volatile Redis, services, nginx, OTel, Prometheus, Grafana)
- `docker-compose.soak.yml` — TLS-free published ports for local soak (`make soak`)
- `docker-compose.override.example.yml` — copy to `docker-compose.override.yml` for published ports
- `Dockerfile.golang` — multi-stage Go 1.26.12 image (`ARG PACKAGE=./services/core-api|./simulators/camara|…`)

`infrastructure/go.mod` is a nested module so `Dockerfile.golang` is not parsed by the root Go toolchain.

TLS-free soak (direct localhost ports):

```bash
cp .env.example .env   # set GEO_OWNER_BOOTSTRAP_TOKEN + FIELD_ENCRYPTION_KEY
make soak              # postgres/redis → migrate → services → scripts/soak.sh
```

Ports: `8080` core-api, `8081` ingest, `8082` camara-bridge, `8090` simulator, `5432` postgres, `6379` redis.
Nginx/TLS is available via `make dev` (`--profile tls`).
