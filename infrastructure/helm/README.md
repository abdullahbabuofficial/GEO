# infrastructure/helm/

Ownership: **Agent A6 (Infra/QA)**

Umbrella chart `geo-sentinel` with subcharts for `core-api`, `ingest-gateway`, and `camara-bridge`.

PostgreSQL/Redis are external by default; enable Bitnami (or equivalent) dependencies when ready — see notes in `geo-sentinel/Chart.yaml`. Redis must stay non-persistent for live location.
