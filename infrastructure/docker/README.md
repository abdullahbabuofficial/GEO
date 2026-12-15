# infrastructure/docker/

Ownership: **Agent A6 (Infra/QA)**

- `docker-compose.yml` — local stack (PostGIS, volatile Redis, services, nginx, OTel, Prometheus, Grafana)
- `docker-compose.override.example.yml` — copy to `docker-compose.override.yml` for published ports
- `Dockerfile.golang` — multi-stage Go 1.23 image (`ARG SERVICE=core-api|ingest-gateway|camara-bridge`)

`infrastructure/go.mod` is a nested module so `Dockerfile.golang` is not parsed by the root Go toolchain.
