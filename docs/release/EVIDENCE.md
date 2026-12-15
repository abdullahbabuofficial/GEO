# Release evidence pack

## Commands run (2026-12-15, branch `cursor/complete-geo-sentinel-930d`)

```bash
go mod tidy
go vet ./...
dirs="$(go list -f '{{.Dir}}' ./...)" && out="$(echo "$dirs" | xargs -r gofmt -l)" && test -z "$out"
go test -race ./...
go build -o /dev/null ./services/core-api ./services/ingest-gateway ./services/camara-bridge ./simulators/camara
pnpm -r --if-present typecheck
pnpm --filter "./packages/*" --if-present test
pnpm -r --filter "./packages/*" --filter "./apps/*" build
npx --yes @redocly/cli@1 lint contracts/openapi/openapi.yaml
docker compose -f infrastructure/docker/docker-compose.yml -f infrastructure/docker/docker-compose.soak.yml config -q
make soak
DATABASE_URL="postgres://geo:...@127.0.0.1:5432/geo_sentinel?sslmode=disable" go run ./scripts/migrate.go verify
GEO_TEST_DATABASE_URL="postgres://geo_app:...@127.0.0.1:5432/geo_sentinel?sslmode=disable" go test -race -v ./internal/auth -run TestPostgresStoreIntegration
REDIS_URL="redis://:...@127.0.0.1:6379/0" go test -race -v -tags=live_redis ./tests/integration
```

## Results (verified in this environment)

| Check | Result |
|---|---|
| `go vet ./...` & `gofmt -l` | PASS (0 issues, 0 unformatted files) |
| `go test -race ./...` (all 11 Go packages) | PASS (0 data races) |
| Cryptographic WebAuthn & FIDO2 step-up + `step-up/clear` (WP-01, UXP-21) | PASS (`go-webauthn/webauthn v0.12.1`; audit repros 1 & 2 return 401/403) |
| Non-superuser `geo_app` PostgresStore + RLS + `ClearStepUp` (WP-02, WP-08) | PASS (`TestPostgresStoreIntegration` 11.76s against live PostGIS 16 + `011`/`012` migrations) |
| Migration advisory lock & SHA-256 checksums (`migrate.go verify`) | PASS (`12 migrations verified`) |
| Consent enforcement on live, trip, and CAMARA paths (WP-03) | PASS (revokes clear live/recording keys; `consent_denied` enforced) |
| Durable `trip_points` ack-after-commit + dual-shape ack (WP-04) | PASS (`PostgresTripStore` + idempotent `seq`) |
| Non-JSON CSRF closure, `__Host-` prod cookies, recovery 429 (WP-05) | PASS (48-case CSRF matrix + middleware suite) |
| Enrolled device per-frame HMAC, 401 recording guard, owner-session `/ws/v1/live` (WP-06) | PASS (20/20 `ingest-gateway` tests + live soak 401 check) |
| OpenAPI/AsyncAPI reconciliation + `chi.Walk` route coverage (WP-07, WP-13) | PASS (`TestOpenAPICoversAllCoreAPIRoutes`, 6/6 JSON schemas, Redocly 0 errors) |
| Live geofence `DetectTransition` & `alert.event` emission (WP-09) | PASS (circle + polygon transitions + consent gating) |
| Loopback soak ports, Redis auth, Helm probes/migrate-job/`/ws` ingress (WP-10) | PASS (Compose config + Helm template YAML render + `make soak`) |
| Redacting logger (attrs + message), Prometheus `/metrics`, hash-chained `audit_events` (WP-11) | PASS (all 3 services serve `/metrics` with zero coordinate labels) |
| Atomic `TryClaim` CAMARA dedup, `MaxBytesReader` (413), WS read deadline, `(0,0)` bounds (WP-12) | PASS (concurrent dedup test + live soak) |
| Concurrent cached `GET /api/v1/admin/health` probes (WP-13) | PASS (7/7 probe/cache/timeout/step-up tests; `simulated: true` on simulator upstream) |
| Workspace TypeScript typecheck & production builds | PASS (all 4 packages + `apps/public`, `apps/user` PWA SW, `apps/admin`) |
| Node 22 package unit suites (`@geo/api-client` + `@geo/maps`) | PASS (45/45 tests: 31 api-client + 14 maps) |
| User bundle split & PWA icons (UXP-18, UXP-22) | PASS (entry **73.35 kB gzip**, 0 `maplibre` in entry, 0 `pmtiles` in `sw.js`, Inter 600 preloaded, distinct `pwa-512.png` + `pwa-512-maskable.png`) |
| Public routes Playwright + axe WCAG 2.2 AA (UXP-02, 05, 06, 07, 11, 12, 14, 15, 19) | PASS (0 axe violations across all 6 routes in dark & light themes at 360px & 1280px) |
| Compose soak (`make soak`) | PASS (all 6 containers healthy; `/healthz`, `/readyz`, `/metrics`, 401 guard, CAMARA sim, authenticated Redis TTL) |
| Live `live_redis` tagged integration suite | PASS (`TestLiveRedisRequired`, `TestLiveLocationTTLContract`, `TestLiveTTLClampContract`) |
| CAMARA production carrier | Disabled (simulator only — requires explicit carrier onboarding) |
| iOS compile | Not run (Linux host; requires macOS runner) |

## Branches

- Consolidated remediation & UX completion branch: `cursor/complete-geo-sentinel-930d` (base: `develop`)
