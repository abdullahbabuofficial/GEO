# QA gate: develop @ d0b99ac (2026-12-15)

Gated commit: `d0b99ac5c661848e525177fe40866b358c6ee924`  
`develop` had not moved. All fixes are on `qa/develop-gate-d0b99ac` (not merged, not pushed to `develop` or `main`).

The independent port-gap audit was read against `develop` itself, before this branch. Items it called MISSING were absent on `develop`. Several were already ported on this branch; the rest were finished here.

## Audit cross-check

| Audit | Claim on develop | This branch | Evidence |
|---|---|---|---|
| (1) `crossOrigin: true` | MISSING | PORTED `02888dc` | `TestFinishLoginRejectsCrossOrigin`, `TestFinishRegistrationRejectsCrossOrigin`. go-webauthn v0.12.1 does not reject the flag; `FinishLogin` / `verifyCreationAttestation` do. |
| (2) fmt=none weak COSE keys | MISSING | PORTED `ff5b44c` (check wired in `02888dc`) | `TestValidateCredentialPublicKeyRejectsUnsupportedMaterial`, `TestFinishRegistrationRejectsNoneAttestationWeakKeys`. EdDSA, alg 0, off-curve, and non-COSE bytes are rejected and not stored. |
| (3) Ceremony cap and per-IP budget | MISSING | PORTED `f2cfc0c`, `ea75b17` | `TestCeremonyRateMapStaysBounded`, `TestCeremonyBudgetsDoNotEvictOtherClients`. Rejected IPs are not inserted. Global cap is 48 anonymous + 16 authenticated = 64. Per-IP is 8 / 30. Other clients are not evicted. |
| (4) Proxy hostname, fail closed | PARTIAL | FIXED `59cb529`, `27f5e03` | Compose sets `GEO_TRUSTED_PROXY_HOSTS=nginx` and does not default to trusting loopback as the only proxy. Unresolvable DNS adds no trust and a later miss keeps the last single address. Zero or several addresses add no trust (`TestUnresolvedProxyHostDoesNotTrustEveryone`, `TestSeveralProxyAddressesDoNotTrustEveryone`, `TestSingleProxyAddressTrustsRightmostClient`). |
| (5) Sign-count race | PARTIAL | FIXED `ae730c4` | `UpdateCredentialSignCount` is `sign_count < $new OR (sign_count = 0 AND $new = 0)` in Postgres and the same compare-and-set under the memory lock. `TestConcurrentSignCountDoesNotRegress`. |
| (6) Duplicate credential overwrites the key | MISSING | FIXED `2614ccd`, `ae730c4` | Insert no longer uses `ON CONFLICT DO UPDATE`. Unique violation commits as `ErrTxCommitRollback` and is returned as `ErrConflict` (HTTP 409). `TestSaveCredentialDoesNotOverwriteExistingKey`, `TestDuplicateCredentialDoesNotOverwritePostgres` (live `geo_app`). |
| (7) Startup ping and superuser role | PARTIAL | FIXED `cb18ebb`, `ae730c4`, `27f5e03` | `OpenStore` checks `rolsuper` / `rolbypassrls` and `main` logs `refusing to start` and exits 1. Observed against superuser `geo`. Ping retries 0, 200ms, 400ms, 800ms, 1s, 2s, 2s. Soak `DATABASE_URL` is `geo_app` (`NOSUPERUSER`, `NOBYPASSRLS`). |
| (8) DB errors mapped to 401 | PARTIAL | FIXED `ae730c4` | `lookupAuthErr`: `ErrNotFound` → 401, connection / closed-pool / `ErrDBUnavailable` → 503. `TestLookupAuthErrMapsDatabaseFailureToUnavailable`, `TestResolveSessionClosedPoolIsUnavailable`. |
| (9) recovery 429 | PRESENT | CONFIRMED | `TestRecoveryRateLimitReturns429OnSixthFailure` (handler) and `TestRecoveryLimiterReturns429OnSixthFailure`. |
| (10) form CSRF without header | PRESENT | CONFIRMED | `TestCSRFMatrixAcrossContentTypes` includes `application/x-www-form-urlencoded` with the cookie and no `X-CSRF-Token` → 403 `csrf_required`. |
| (11) login / step-up without assertion | PRESENT | CONFIRMED | `TestAuditRepro1ForgedOrMissingAssertionLoginRejected`, `TestAuditRepro2ForgedStepUpRejectedAndAdminDenied`. |
| (11 audit) down migrations 011 and 012 | MISSING | FIXED `55cc412` | `database/migrations/011_remediation_schema.down.sql`, `012_roles_rls_retention.down.sql`. `migrate down` twice then `up` on `geo_sentinel_test`: owner `Round Trip` and device `Round Phone` survived; `webauthn_ceremonies` dropped then recreated; `geo_app` stayed non-superuser. `.down.sql` is excluded from `up` (`TestListMigrationsSkipsDownFiles`). |
| (12) pooled owner GUC | PARTIAL | FIXED `ae730c4` | Pool `AfterRelease` runs `set_config('app.current_owner_id', '', false)`. `TestRLSCrossOwnerAndPooledGUCReset`: a session-level GUC does not survive release (`MaxConns=1`); owner B cannot see owner A's devices; FORCE RLS on 15 application tables; `geo_app` is not superuser or BYPASSRLS. |
| (15) empty `REDIS_URL` in production | PARTIAL | FIXED `51cf07d` | `openLiveRedis("", true)` errors. Development still gets the in-memory map. `TestOpenLiveRedisFailsClosedInProduction`. |
| CORS on 503 | PRESENT | CONFIRMED | `cors.Handler` is on the router in `routes.go` before handlers, so `writeJSON` 503 responses are inside that middleware. |
| Geofence cache ordering | skip | CONFIRMED N/A on the DB path | With `API.DB` set, list/get/delete use Postgres under `app.current_owner_id`. There is no post-commit process cache in front of those reads, so an older snapshot cannot be served and a deleted row is gone. `8648289` only versions the in-memory store used when `DB` is nil. |

## Part A (original regression list)

| # | Behavior | Result | Commit |
|---|---|---|---|
| 1 | `crossOrigin: true` rejected | PORTED | `02888dc` |
| 2 | fmt=none EdDSA / alg 0 / off-curve / non-COSE rejected | PORTED | `ff5b44c`, `02888dc` |
| 3 | Ceremony rate map bounded under rejected IPs | PORTED | `f2cfc0c` |
| 4 | Per-IP limit, separate session budget, global cap 64, no eviction | PORTED | `f2cfc0c`, `ea75b17` |
| 5 | XFF only from the configured proxy; unresolvable or multi-address fails closed; leftmost spoof ignored | PORTED | `59cb529`, `27f5e03` |
| 6 | Duplicate credential is 409, not 503, on `ErrTxCommitRollback`, and the key is not replaced | PORTED | `2614ccd`, `ae730c4` |
| 7 | core-api exits non-zero on superuser or BYPASSRLS | PORTED | `cb18ebb` (backoff in `ae730c4`) |
| 8 | Versioned geofence cache / tombstones | N/A on DB reads | DB is authoritative. In-memory guard: `8648289` |
| 9 | Recovery codes rate-limited 429 | PRESENT | existing handler tests |
| 10 | form-urlencoded mutation with CSRF cookie and no header rejected | PRESENT | existing middleware test |
| 11 | Login and step-up require a real assertion | PRESENT | existing handler tests |

## Part B

| Check | Result | Evidence |
|---|---|---|
| gofmt | PASS | `gofmt -l` clean on the touched trees |
| `go vet` / `go build ./...` | PASS | exit 0 on this branch before the last doc commit |
| `go test -race -count=1` | PASS | First full `./...` race run exit 0. Final race on auth, core-api, ingest, camara-bridge, internals, scripts, and `tests/integration` exit 0 with live `geo_app` and Redis (`FINAL_RACE:0`). |
| `-tags integration` | PASS with a caveat | No `//go:build integration` files. The tag re-runs the same tests. The first tagged rerun failed `TestPostgresStoreIntegration` with `setup already completed` because the previous run left an owner and `GEO_TEST_ADMIN_URL` was unset. `resetTestOwners` plus the admin URL; the final race run passed. |
| `-tags live_redis` | PASS | `tests/integration` with `REDIS_URL` set |
| `make soak` | NOT RUN as compose | Docker is not available (`docker info` fails, no sudo docker). Host substitute: PostgreSQL 16 + PostGIS and Redis 7 on localhost. `core-api` with `DATABASE_URL` as `geo_app` listened (`APP_EXIT` 124 from `timeout`, log `core-api listening`). Superuser URL exited 1 with `refusing to start`. Simulator, bridge, and `scripts/soak.sh` were not started. |
| Migration down/up with data | PASS | On `geo_sentinel_test`: insert owner `Round Trip` and device `Round Phone`, `migrate down` (012), `migrate down` (011), both rows still present, `webauthn_ceremonies` gone, `migrate up`, both rows present, ceremonies table back, `geo_app` `rolsuper=f rolbypassrls=f`. |
| `seed_dev.sql` `ON_ERROR_STOP` | PASS | Loaded as superuser `geo` on `geo_sentinel` (6 inserts). |
| RLS | PASS | Every application table has `relrowsecurity` and `relforcerowsecurity`. Exceptions: `schema_migrations` (migration bookkeeping) and PostGIS `spatial_ref_sys`. `geo_app` is not superuser or BYPASSRLS. Cross-owner counts are 0. After commit, the same session sees 0 rows. Credential, session, and recovery rows inserted under the owner GUC are visible only to that owner. Pooled no-leak test passed. |
| OpenAPI drift | PASS | `tests/integration` (`TestOpenAPICoversAllCoreAPIRoutes`) passed in the race run. |
| Fuzz ingest parsers | PASS | `FuzzParseTelemetry` 120s, 2,744,542 execs, PASS. `FuzzParseGeoJSONPolygon` 120s, 2,812,193 execs, PASS. |
| Ingest load | PASS | In-process `GEO_LOAD=1`: 6,980,987 ops, 0 errors, p50 3.346µs, p95 5.538µs, p99 8.529µs. This is not an HTTP soak. |
| Failure injection | PARTIAL | Superuser DB URL: process exit 1, `refusing to start`. Closed pool on `ResolveSession`: `ErrDBUnavailable` (503), not 401. Live HTTP 503 while Postgres or Redis is stopped, and recovery after restart, was not run (no compose stack). |
| Stale / duplicate webhooks | PASS in unit tests | `services/camara-bridge` race tests passed, including dedup. No live webhook was sent to a running bridge. |
| govulncheck | FAIL | `golang.org/x/vuln/cmd/govulncheck@v1.1.4` with Go 1.23.4: 60 reachable findings, mostly the standard library fixed in later 1.23 patch releases (example: `net/http` fixed in go1.23.5 / go1.23.7). v1.11.0 of the tool requires Go 1.26 and did not load this module. |
| pnpm audit | FAIL | 10 advisories: 1 critical (`maplibre-gl` XSS sanitizer bypass), 2 high (`zod` memory, `react-router` ReDoS), 7 moderate (glob/minimatch and further react-router). |
| gitleaks | PASS as fixtures | 2 hits, both tests: `internal/privacy/privacy_test.go:10` (redaction fixture) and `packages/api-client/test/client.test.ts:59` (sample WebAuthn bytes). No production secret. |
| Playwright `GEO_E2E_LIVE=1` | NOT RUN | Apps were not served and Playwright browsers were not installed. Specs skip unless that env is set. |
| Privacy | PASS on the contracts that ran | Live TTL clamp is ≤ 90s (`TestLiveTTLClampContract`). `TestLiveLocationTTLContract` ran under `-tags live_redis` with Redis. Live coordinates are Redis/in-memory, not Postgres. Trip recording is a separate consent path. Seed marks CAMARA `simulated=true`. UI labeling was not clicked through. |

## Bugs

| Severity | Bug | Status |
|---|---|---|
| High | `crossOrigin: true` accepted by go-webauthn v0.12.1 | Fixed on this branch |
| High | fmt=none stored EdDSA, alg 0, off-curve, and non-COSE keys | Fixed on this branch |
| High | Ceremony map unbounded; no per-IP or global cap | Fixed on this branch |
| High | Duplicate credential `ON CONFLICT DO UPDATE` replaced `public_key` and `sign_count` | Fixed on this branch |
| High | Sign-count update was check-then-set | Fixed on this branch |
| High | Superuser / BYPASSRLS could serve with RLS bypassed; single 5s ping | Fixed on this branch |
| Medium | Session and owner DB failures became 401 | Fixed on this branch |
| Medium | Owner GUC could stick on a pooled connection if set session-wide | Fixed on this branch |
| Medium | Empty `REDIS_URL` used an in-memory live map in production | Fixed on this branch |
| Medium | Proxy trust was loopback CIDR only; a multi-address name could be treated as several trusted hops | Fixed: multi-address adds no trust; compose resolves `nginx` |
| Medium | No down path for migrations 011 and 012 | Fixed on this branch |
| High (dependencies) | Go 1.23.4 standard library vulnerabilities reported by govulncheck | Open. Not patched in this branch. |
| High (dependencies) | `maplibre-gl` critical advisory and other pnpm audit findings | Open. Not upgraded in this branch. |

## Design notes (not redesigned)

- Postgres reads of geofences are the source of truth. A versioned process cache in front of those reads was not added. The in-memory resource store, used only when `DB` is nil, applies monotonic versions and tombstones.
- `schema_migrations` and PostGIS `spatial_ref_sys` are not FORCE RLS. Application tables are.
- `geo_app` is cluster-wide. `012` down drops the role only when `pg_shdepend` is empty, so another database that still grants it does not block the down. `012` up is idempotent if the role remains.
- Ceremony admission on `PostgresStore` is a process-local gate plus the memory-store gate. It resets on process restart.
- govulncheck and pnpm audit need a toolchain bump and dependency upgrades. That is a release decision, not a behavior change hidden in this gate.

## Not run, and why

- `make soak` via Docker Compose. The daemon is not available in this environment. Host Postgres and Redis were used instead. `scripts/soak.sh` was not executed because camara-simulator and the bridge were not started.
- HTTP failure injection (stop Postgres, expect 503, start it, expect recovery; same for Redis) on a running multi-service stack.
- Playwright with `GEO_E2E_LIVE=1`.
- A full HTTP ingest latency soak. The load numbers above are in-process.

## Verdict

**NO-GO** as a release candidate.

`develop` at `d0b99ac` is not release-candidate quality: the audit's missing WebAuthn, credential, ceremony, RLS, and Redis checks were real. `qa/develop-gate-d0b99ac` fixes those code gaps and the tests above passed, including a live down/up and RLS no-leak check.

The branch is still not a release candidate. govulncheck reports reachable standard-library issues in Go 1.23.4, pnpm audit reports a critical `maplibre-gl` advisory, Playwright was not run, and the compose soak and live dependency-failure drill were not run. Those are the remaining gates.
