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

## Re-gate after dependency upgrades

Go 1.23.12 still had reachable standard-library findings. These are fixed only in Go 1.26, not in 1.24.13:

- Fixed only in go1.26.12: `GO-2026-7052`, `GO-2026-7051`, `GO-2026-7049`, `GO-2026-7039`, `GO-2026-7037` (`net/http`, `mime/multipart`).
- Fixed in go1.26.9 through go1.26.11, with no 1.24 or 1.25 fix: `GO-2026-6859`, `GO-2026-6809`, `GO-2026-6617`, `GO-2026-6613`, `GO-2026-6612`, `GO-2026-6611`, `GO-2026-6610`, `GO-2026-6608`, `GO-2026-6607`, `GO-2026-6605`, `GO-2026-6603`.

The toolchain is therefore Go 1.26.12 (`go 1.26.12` in the root module; `toolchain go1.26.12` in `infrastructure/go.mod`). `go mod tidy` drops a redundant `toolchain` line from the root module when the compiler is already 1.26.12. CI reads `go-version-file: go.mod`.

| Package | Before | After |
|---|---|---|
| Go | 1.23.4 | 1.26.12 |
| pgx | v5.7.2 | v5.13.0 |
| chi | v5.2.1 | v5.5.0 |
| go-redis | v9.7.0 | v9.24.1 |
| golang.org/x/crypto | v0.34.0 | v0.61.0 |
| golang.org/x/text | v0.22.0 | v0.45.0 |
| golang.org/x/sync | v0.11.0 | v0.25.0 |
| golang.org/x/sys | v0.30.0 | v0.51.0 |
| klauspost/compress | v1.17.11 | v1.20.2 |
| golang-jwt/jwt/v5 | v5.2.1 | v5.2.2 |
| maplibre-gl | 4.7.1 | 5.24.2 |
| zod | 3.25.76 | 4.6.7 |
| react-router-dom | 6.30.6 | 7.18.7 |
| @hookform/resolvers | 3.9.1 | 5.9.2 |

| Check | Before | After |
|---|---|---|
| gofmt, vet, build | PASS | PASS |
| `go test -race -count=1 ./...` with live `geo_app` and Redis | PASS | PASS (`RACE:0` on Go 1.26.12) |
| OpenAPI test | PASS | PASS |
| Fuzz, 60s each | PASS at 120s | PASS (`FuzzParseTelemetry` 867,667 execs, `FuzzParseGeoJSONPolygon` 879,506 execs) |
| govulncheck reachable | 60 on Go 1.23.4; 53 on Go 1.23.12 | 0. No non-reachable findings either |
| pnpm audit critical / high | 1 critical, 2 high, 7 moderate | 0 total (`No known vulnerabilities found`) |
| Frontend typecheck, lint, unit tests, build | not re-run | typecheck, lint, package unit tests, and `pnpm build` PASS. `pnpm test` also launches Playwright, which needs the browser install |
| Playwright `GEO_E2E_LIVE=1` | NOT RUN | **294 passed, 0 failed, 18 skipped** |
| Postgres then Redis stop/start | NOT RUN | PASS. Both `readyz` endpoints returned 503 while each dependency was down and 200 after it started |

Playwright rerun after the root-cause fixes, `GEO_E2E_LIVE=1`, host Vite on localhost:5173/5174/5175 and core-api on a fresh `geo_sentinel_e2e`:

| Result | Count |
|---|---|
| passed | 294 |
| failed | 0 |
| skipped | 18 |

Every skip is an intentional viewport filter, not a missing server:

- Enrollment token, 3 skips (mobile-320, mobile-375, desktop-1920): the spec runs at 360, 768, and 1280.
- Focus rings, 6 skips (2 tests × those same three widths): UXP-05 runs at 360, 768, and 1280.
- Light contrast, 9 skips (3 tests × those same three widths): UXP-06 runs at 360, 768, and 1280.

What was wrong, and whether the frontend majors caused it:

- Map tools: the UX plan (criterion 2.1.1 / UXP-04) names the group "Map tools". The page said "Map controls". The label is now "Map tools". The empty map also mounts the basemap, so `.maplibregl-canvas` is present for the axe case. That was a product mismatch, not a maplibre 5 API break. The places editor canvas already rendered on 5.24.2.
- Enrollment: the spec posted a fake attestation, which the security fixes correctly reject, and core-api was on a database that had already finished setup. Global setup now truncates `owners` through `GEO_E2E_ADMIN_URL` and bootstraps with a virtual authenticator. The saved storage state is what the enrollment and focus specs use.
- Focus rings: `Button.tsx` and `styles.css` are unchanged from `develop` at `d0b99ac`. The Theme control was absent because there was no owner session, not because react-router 7, maplibre 5, or zod 4 dropped the outline. With the owner session, the outline assertions pass.

Compose `make soak` is still not run. Docker is not available here.

## Merge of develop @ 40ab971 (#55)

Merged `40ab971` with a merge commit. #55 did not implement the WebAuthn, ceremony, credential, proxy, or pooled-GUC checks. Its new handler transactions set `app.current_owner_id` with `set_config(..., true)`, which is transaction-local and stays beside the pool `AfterRelease` reset.

| # | Item | Overlap with #55 |
|---|---|---|
| 1 | `crossOrigin: true` rejected | kept-from-branch |
| 2 | Weak fmt=none keys rejected | kept-from-branch |
| 3 | Ceremony cap, per-IP budget, bounded rate map | kept-from-branch |
| 4 | Proxy hostname, fail closed | kept-from-branch |
| 5 | Sign-count compare-and-set | kept-from-branch |
| 6 | Duplicate credential is 409 and does not replace the key | kept-from-branch. #55 still had `ON CONFLICT DO UPDATE` |
| 7 | Startup ping and superuser / BYPASSRLS exit | kept-from-branch. #55 also checks `rolsuper` in the retention job and CI |
| 8 | Database errors return 503, not 401 | kept-from-branch |
| 9 | Recovery 429 | already-in-#55 |
| 10 | Form CSRF without the header | already-in-#55 |
| 11 | Login and step-up need a real assertion | already-in-#55 |
| 11 audit | Down migrations 011 and 012 | kept-from-branch. #55 had no `.down.sql` |
| 12 | Pooled owner GUC does not leak | kept-from-branch. #55's `set_config(..., true)` is the in-transaction half |
| 15 | Empty `REDIS_URL` fails closed in production | kept-from-branch |
| — | CORS on 503 | already-in-#55 |
| — | Geofence cache ordering | already-in-#55. DB reads stay authoritative |

#55's enrollment spec is the one that runs. It stubs the API and checks the SVG QR, the copy status, axe, and that `device_public_key` is not sent. The map group name in that spec is "Map controls", so the page uses that name. The user preview proxies `/api` and is served with `GEO_BASE=/app/` so `/app/manifest.webmanifest` is JSON.

Re-gate on the merged tree: gofmt, vet, build, and `go test -race -count=1 ./...` passed with live `geo_app` and Redis. OpenAPI passed. Migrations up, down 012, down 011, and up again passed on `geo_sentinel_merge`. `seed_dev.sql` is now `database/fixtures/seed_dev.sql` and loaded. FORCE RLS is on the same 15 tables. `geo_app` is not superuser or BYPASSRLS. govulncheck reported no vulnerabilities. pnpm audit reported no vulnerabilities. Frontend typecheck, lint, package tests, and build passed. Playwright `GEO_E2E_LIVE=1`: **333 passed, 0 failed, 21 skipped**. Postgres then Redis stop/start: both `/readyz` endpoints returned 503, then 200.

The 21 skips are viewport filters only:

- Enrollment token, 6 skips (2 tests × 320, 375, and 1920).
- Focus rings, 6 skips (2 tests × those widths).
- Light contrast, 9 skips (3 tests × those widths).

## GitHub Actions on `efb573e`

Head `efb573e97816c87c6092e146cd8da2ddd5dc61d0`.

| Check | Conclusion |
|---|---|
| web-verify | success |
| test-go | success |
| lint-go | success |
| playwright | success |
| contracts | success |
| migrate | success |
| security | success |
| ios-compile | success |
| Cursor Bugbot | neutral (review finished, 2 notes, not a failed check) |
| GitGuardian Security Checks | success |

Preview-only CI sets `GEO_E2E_LIVE=1` and has no Postgres. Global setup writes an empty session file unless `GEO_E2E_ADMIN_URL` and `GEO_OWNER_BOOTSTRAP_TOKEN` are both set.

## Verdict

**GO to merge this PR into `develop`.** Actions on `efb573e` succeeded. Bugbot's conclusion is neutral, not a failure. It left two notes: a revoke error after a resolved session can still be written as 500, and an empty map that stays mounted may not fly to the first remote fix.

**NO-GO for a production release** until a Compose soak has run. Docker is not available in this environment.

