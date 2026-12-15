# infrastructure/

Ownership: **Agent A6 (Infra/QA)**

| Path | Purpose |
|---|---|
| `docker/` | Compose stack + multi-stage Go image |
| `nginx/` | TLS-terminating reverse proxy |
| `helm/` | Kubernetes chart `geo-sentinel` |
| `monitoring/` | Prometheus + Grafana provisioning |

Local stack:

```bash
cp infrastructure/docker/docker-compose.override.example.yml \
   infrastructure/docker/docker-compose.override.yml
make dev
```
