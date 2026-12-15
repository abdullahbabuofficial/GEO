# infrastructure/monitoring/

Ownership: **Agent A6 (Infra/QA)**

- `prometheus.yml` — scrape jobs without location label keys
- `otel-collector-config.yaml` — OTLP → Prometheus / debug
- `grafana/` — datasource + overview dashboard (service up / RPS / latency)

Never add latitude/longitude (or raw geohash) as metric labels.
