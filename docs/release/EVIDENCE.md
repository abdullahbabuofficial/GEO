# Release evidence pack

## Commands run (2026-12-15, branch `cursor/complete-live-ops-e2e-930d`, base `develop` @ `d0b99ac`)

```bash
go vet ./...
go vet ./scripts/retention.go
dirs="$(go list -f '{{.Dir}}' ./...)" && out="$(echo "$dirs" | xargs -r gofmt -l)" && test -z "$out"
gofmt -l scripts/retention.go
go test -race ./...
go test -run=^$ -bench=. -benchmem -benchtime=250ms ./services/ingest-gateway ./internal/confidence
go build -o /dev/null ./services/core-api ./services/ingest-gateway ./services/camara-bridge ./simulators/camara
go build -o /dev/null ./scripts/retention.go
pnpm -r --if-present typecheck
pnpm --filter "./packages/*" --if-present test
pnpm -r --filter "./packages/*" --filter "./apps/*" build
npx --yes @redocly/cli@1 lint contracts/openapi/openapi.yaml
docker compose -f infrastructure/docker/docker-compose.yml -f infrastructure/docker/docker-compose.soak.yml config -q
make soak
DATABASE_URL="postgres://geo:...@127.0.0.1:5432/geo_sentinel?sslmode=disable" go run ./scripts/migrate.go verify
MAINTENANCE_DATABASE_URL="postgres://geo_maintenance:...@127.0.0.1:5432/geo_sentinel?sslmode=disable" go run ./scripts/retention.go --dry-run
MAINTENANCE_DATABASE_URL="postgres://geo_maintenance:...@127.0.0.1:5432/geo_sentinel?sslmode=disable" go run ./scripts/retention.go
GEO_TEST_DATABASE_URL="postgres://geo_app:...@127.0.0.1:5432/geo_sentinel?sslmode=disable" go test -race -v ./internal/auth -run TestPostgresStoreIntegration
REDIS_URL="redis://:...@127.0.0.1:6379/0" go test -race -v -tags=live_redis ./tests/integration
GEO_E2E_LIVE=1 GEO_PUBLIC_URL=http://127.0.0.1:4173 GEO_USER_URL=http://127.0.0.1:4174 GEO_ADMIN_URL=http://127.0.0.1:4175 \
  pnpm --filter @geo/e2e exec playwright test --project=mobile-360 --project=laptop-1280
```

## Results (verified in this environment)

| Check | Result |
|---|---|
| `go vet ./...`, `go vet ./scripts/retention.go` & `gofmt -l` | PASS (0 issues, 0 unformatted files) |
| `go test -race ./...` (all 11 Go packages) | PASS (0 data races) |
| Cryptographic WebAuthn & FIDO2 step-up + `step-up/clear` (WP-01, UXP-21) | PASS (`go-webauthn/webauthn v0.12.1`; audit repros 1 & 2 return 401/403) |
| Non-superuser `geo_app` PostgresStore + RLS + `trips`/`trip_points`/`alerts`/`camara_subscriptions` (WP-02, WP-08, W4-A) | PASS (`TestPostgresStoreIntegration` 21.59s against live PostGIS 16 + `011`/`012` migrations) |
| Migration advisory lock & SHA-256 checksums (`migrate.go verify`) | PASS (`12 migrations verified`) |
| Least-privilege `geo_maintenance` retention CLI (`scripts/retention.go`) | PASS (live `--dry-run` + live execution against PostGIS 16: `functions_verified: true`, `status: ok`, `17ms`) |
| Server-side HTTP `Idempotency-Key` middleware (`24h` TTL, replay + `409 idempotency_conflict`) | PASS (`services/core-api/middleware/idempotency_test.go` + `ops_live_test.go`) |
| Consent enforcement on live, trip, and CAMARA paths + `camara_evidence` trust fusion (WP-03, W4-A) | PASS (revokes clear live/recording keys; `consent_denied` enforced; Simulated vs Provider labels preserved) |
| Durable `trip_points` ack-after-commit + dual-shape ack (WP-04) | PASS (`PostgresTripStore` + idempotent `seq`) |
| Non-JSON CSRF closure, `__Host-` prod cookies, recovery 429 (WP-05) | PASS (48-case CSRF matrix + middleware suite) |
| Enrolled device per-frame HMAC, 401 recording guard, owner-session `/ws/v1/live` (WP-06) | PASS (`ingest-gateway` tests + live soak 401 check) |
| OpenAPI/AsyncAPI reconciliation + `chi.Walk` route coverage (WP-07, WP-13, W4-A) | PASS (`TestOpenAPICoversAllCoreAPIRoutes`, 6/6 JSON schemas, Redocly 0 errors) |
| Live geofence `DetectTransition` & `alert.event` emission (WP-09) | PASS (circle + polygon transitions + consent gating) |
| Loopback soak ports, Redis auth, Helm probes/migrate-job/retention-CronJob/`/ws` ingress (WP-10, W4-C) | PASS (`docker compose config` + `make soak` + `retention-cronjob.yaml`) |
| Redacting logger (attrs + message), Prometheus `/metrics`, hash-chained `audit_events` (WP-11) | PASS (all 3 services serve `/metrics` with zero coordinate labels) |
| Atomic `TryClaim` CAMARA dedup, `MaxBytesReader` (413), WS read deadline, `(0,0)` bounds (WP-12) | PASS (concurrent dedup test + live soak) |
| Live Admin Console endpoints (`health`, `carriers`, `subscriptions`, `events`, `metrics`, `audit`, `backups`, `config`) (WP-13, W4-A/B) | PASS (`ops_live_test.go` + all 9 live screens verified in Playwright E2E) |
| Workspace TypeScript typecheck & production builds | PASS (all 4 packages + `apps/public`, `apps/user` PWA SW, `apps/admin`) |
| Node 22 package unit suites (`@geo/api-client` + `@geo/maps`) | PASS (**49/49 tests**: 35 `@geo/api-client` + 14 `@geo/maps`) |
| User bundle split & PWA icons (UXP-18, UXP-22) | PASS (entry **73,339 bytes gzip** / 73.34 kB < 204,800 bytes, `0` `maplibre` hits in entry, `0` `pmtiles` hits in `sw.js`, distinct `pwa-512.png` + `pwa-512-maskable.png`) |
| Full live Playwright E2E + axe WCAG 2.2 AA matrix (9 specs, `mobile-360` & `laptop-1280`) | PASS (**118/118 tests**, 0 failed, 0 skipped; includes UXP-07 virtual WebAuthn recovery codes, UXP-11/16 503 vs offline, UXP-21 admin reload, UXP-22 manifest icons, all 9 live Admin screens, and mobile `AppShell` scroll fix) |
| Compose soak (`make soak`) | PASS (all 6 containers healthy; `/healthz`, `/readyz`, `/metrics`, 401 guard, CAMARA sim, authenticated Redis TTL) |
| Live `live_redis` tagged integration suite | PASS (`TestLiveRedisRequired`, `TestLiveLocationTTLContract`, `TestLiveTTLClampContract`) |
| CAMARA production carrier | Disabled (simulator only — requires explicit carrier onboarding) |
| iOS compile (`ios-compile` on GitHub Actions `macos-15`) | PASS (`xcodebuild build-for-testing` for iOS Simulator passed in 1m23s on GitHub Actions) |

## Go Throughput Benchmarks (`linux/amd64`, Intel Xeon 2.30GHz, `-benchmem -benchtime=250ms`)

| Benchmark | ns/op | Throughput (approx.) | B/op | allocs/op |
|---|---:|---:|---:|---:|
| `BenchmarkSignAndVerifyTelemetryFrame-2` | 10,208 | ~97,960 ops/s | 2,320 | 60 |
| `BenchmarkHandleTelemetryLive-2` | 7,375 | ~135,590 ops/s | 1,632 | 14 |
| `BenchmarkGeofenceEvalCircle-2` | 134.9 | ~7,412,900 ops/s | 0 | 0 |
| `BenchmarkGeofenceEvalPolygon-2` (16v) | 296.7 | ~3,370,400 ops/s | 0 | 0 |
| `BenchmarkConfidenceAssess-2` | 2,720 | ~367,650 ops/s | 1,576 | 18 |

## Branches

- Prior consolidated remediation & UX completion (PR #54, merged to `develop` @ `d0b99ac`): `cursor/complete-geo-sentinel-930d`
- Live ops, RLS persistence, retention CronJob, CI hardening & full Playwright E2E (PR #55, merged to `develop` @ `40ab971`): `cursor/complete-live-ops-e2e-930d`
- Admin Console 10-screen UI/UX & WCAG 2.2 AA E2E audit (PR #57, merged to `develop` @ `670302d`): `cursor/admin-ux-e2e-audit-930d`
- User PWA (18 screens), Public Gateway (6 screens) & Maps UI/UX & WCAG 2.2 AA E2E audit (PR #60, merged to `develop` @ `24ca890`): `cursor/user-public-ux-e2e-audit-930d`
- Unified Security QA Gate (#56), Remote HTTPS Auth Hardening (#58), Postgres/Redis Fail-Closed Outage Drills (#59) & Live Docker Soak integration: `cursor/integrate-security-auth-drill-930d`

---

## 2026-12-17 Unified Security, Auth, Outage Drill, 34-Route UX & Live Docker Soak Verification (`cursor/integrate-security-auth-drill-930d`)

| Check | Verified Result |
|---|---|
| Go 1.26.12 `-race` across all 14 Go packages + `go vet ./...` + `go vet ./scripts/retention.go` | **PASS** (0 data races, 0 vet issues) |
| Live Docker Compose soak (`make soak` on PostGIS 16 + authenticated Redis 7 + Go 1.26.12 images) | **PASS** (`/healthz`, `/readyz`, `/metrics`, `401` recording guard, WebAuthn bootstrap + consent + device enroll + geofence via `scripts/soakattest`, live volatile ingest `ok=true mode=volatile`, Redis `ttl=14 <= 15 <= 90`, CAMARA `evidenceLabel=simulated`) |
| Migration verification (`scripts/migrate.go verify`) & `geo_maintenance` retention (`scripts/retention.go --dry-run` + live) | **PASS** (`12 migrations verified`, `functions_verified: true`, `16ms`/`17ms`) |
| Live non-superuser `geo_app` PostGIS RLS & pooled GUC reset (`TestRLSCrossOwnerAndPooledGUCReset`, `TestPostgresStoreIntegration`) | **PASS** (`0.09s` / `12.32s` under `-race`) |
| Live authenticated Redis TTL, OpenAPI route coverage & Nginx redirect tests (`-tags=live_redis ./tests/integration`) | **PASS** (all 7 tests green) |
| OpenAPI contract lint (`@redocly/cli@1 lint contracts/openapi/openapi.yaml`) | **PASS** (`0` errors) |
| Web workspace (`pnpm install --frozen-lockfile`, typecheck, package + `@geo/admin` unit tests, all 3 app builds) | **PASS** (React Router 7, Zod 4, MapLibre 5 upgraded & clean) |
| UXP-18 User PWA entry bundle gate (`< 204,800 B` gzip) | **PASS** (**79,187 B gzip**, `0` `maplibre` in entry, `0` `pmtiles` in `sw.js`) |
| Full live Playwright E2E + WCAG 2.2 AA Axe matrix (12 specs, all 34 web routes, `mobile-360` + `laptop-1280` + `320px`/`768px` sweeps) | **PASS** (**186 / 186 tests**, `0` failures, `0` WCAG 2.2 AA violations; stabilized focus-ring & light-contrast specs verified `30 / 30` across 3× repeats) |

