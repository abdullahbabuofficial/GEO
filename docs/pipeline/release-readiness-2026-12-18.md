# Release readiness: develop @ 762eb6b (2026-12-18)

Independent QA and security gate. This run did not merge any pull request, did not push to `develop` or `main`, and did not open a `develop` → `main` release PR.

**Verdict: GO** for opening a `develop` → `main` release PR.

The code gates that this VM can run passed. This VM has no Docker, so QA did not run `make soak` or the live Postgres and Redis drills. Those logs are Addendum A, signed by GEO Backend Engineer in commit `92dc05d05d86201bc3fccb5fca6906c2a376537e`. QA verified that commit's diff, its attribution, and its consistency with the gates in sections 1–6.

(a) The live Docker soak and PG/Redis outage drill evidence is supplied and signed by GEO Backend Engineer in Addendum A (commit `92dc05d`), because the QA VM lacks Docker. QA verified the diff, attribution, and consistency with all QA-executed gates.

(b) When opening the `develop` → `main` release PR, resolve the two conflicts (`services/camara-bridge/config.go` and `services/core-api/handlers/consents.go`) in favor of `develop` (`DatabaseURL`, `consentDTO`) while preserving `trivy-action@0.35.0`.

## 1. Target SHAs

Fetched `origin/develop` and `origin/main` on 2026-12-18. Local `HEAD`, `develop`, and `origin/develop` are the same commit. Local `main` and `origin/main` are the same commit.

| Ref | Expected | Actual | Match |
|---|---|---|---|
| `develop` | `762eb6b` | `762eb6bd3e87bce17d59492cb12a098c797b9347` | yes |
| `main` | `a10adaf` | `a10adaffad34a3922f837b4f18fd1432f78c8609` | yes |
| PR #59 head | `b7eea1d3329ff76cf7bddbbf58e83285fc26ee9d` | same object present | yes |
| PR #58 head | `dde5e7b204bbbe159deb55cb1d2be3fc756f92e9` | same object present | yes |
| QA `94aae34` | step-up DB outage 503 | `94aae34156bf4a707f4d329187ebcd0353cddbf8` | yes |
| QA `139215a` | `/ws/v1/live` DB outage 503 | `139215ac5709367390391f868bffa7428481f170` | yes |
| QA `157a543` | wrapped `redis.Nil` | `157a543eee45c4008482beb28c88adc04ce5c3d9` | yes |
| QA `cbcd02a` | passkey-before-consent + `SOAK_LIVE_TTL_SECONDS` | `cbcd02a222af1f43626d8a77c768fd763392d668` | yes |
| QA `b7eea1d` | broken retained chain `integrity_failed` | `b7eea1d3329ff76cf7bddbbf58e83285fc26ee9d` | yes |

`git rev-list --left-right --count origin/develop...origin/main` → `20	3` (20 commits reachable only from `develop`, 3 reachable only from `main`). Merge base is `71b4e8a498e43e6471d5c85e9402dcf1f214c8e1`.

`develop` tip:

```
762eb6bd3e87bce17d59492cb12a098c797b9347
merge: unify security QA gate (#56), remote HTTPS auth (#58), and outage drill fixes (#59) onto develop + live Docker soak (#61)
```

`main` tip:

```
a10adaffad34a3922f837b4f18fd1432f78c8609
fix(ci): gofmt packages and pin a resolvable trivy-action (#5)
```

## 2. Merge and conflict-resolution integrity

PR #61 (`https://github.com/abdullahbabuofficial/GEO/pull/61`) merged at `762eb6b`. That commit has one parent, `24ca8905390a84667a7f37d0796fc501c3111f7d` (PR #60). It is a squash, not a two-parent merge. `b7eea1d`, `dde5e7b`, and the five QA commits are therefore not ancestors of `develop`. Content was compared by blob, not by ancestry.

`git merge-tree --write-tree b7eea1d 24ca890` conflicts in exactly four files:

- `apps/public/src/components/DemoPage.tsx`
- `apps/user/src/pages/MorePage.tsx`
- `apps/user/src/pages/SecurityPage.tsx`
- `apps/user/src/pages/SettingsPage.tsx`

`apps/user/src/pages/MapPage.tsx` and `apps/user/src/components/SignInRequired.tsx` auto-merge. No conflict markers remain in `762eb6b` (`git grep` for `<<<<<<<` / `=======` / `>>>>>>>` outside docs returned nothing).

Merge base of #59 (`b7eea1d`) and pre-#61 `develop` (`24ca890`) is `670302d76678617d8205252d4869c83abf803127` (PR #57). Relative to that base: 112 files changed on the #58/#59 side, 23 on the #60 side, 132 in the squash. No file from either side is missing on `develop`.

### QA commits from #59

Every file those five commits touched is byte-identical on `develop` (`git rev-parse <commit>:<path>` equals `762eb6b:<path>`).

| Commit | Subject | Files, all identical on `develop` |
|---|---|---|
| `94aae34` | step-up DB outage stays `ErrDBUnavailable` | `internal/auth/webauthn.go`, `internal/auth/stepup_db_test.go` |
| `139215a` | `/ws/v1/live` DB outage is 503 | `services/ingest-gateway/server.go`, `services/ingest-gateway/gateway_test.go` |
| `157a543` | wrapped `redis.Nil` vs transport | `services/core-api/handlers/handlers_test.go` |
| `cbcd02a` | passkey saved before consent; README names `SOAK_LIVE_TTL_SECONDS` | `scripts/soakattest/main.go`, `scripts/soakattest/session_behavior_test.go`, `infrastructure/docker/README.md` |
| `b7eea1d` | rewritten hash or missing middle row is `integrity_failed` | `internal/auth/audit_page_test.go` |

Behavior still in the tree:

- Step-up lookup maps a database failure to `ErrDBUnavailable` and a missing session to `ErrInvalidSession` (`internal/auth/webauthn.go` around the `GetSessionByID` call, `internal/auth/stepup_db_test.go` `TestFinishLoginStepUpDatabaseOutageIsUnavailable`).
- A presented session cookie on `/ws/v1/live` that hits a database outage writes HTTP 503 `database_unavailable`. No cookie stays unauthorized (`services/ingest-gateway/server.go` `handleLiveWS`).
- `TestLiveRedisWrappedNilIsEmptyAndWrappedTransportIs503` expects HTTP 200 and an empty `points` array for a wrapped nil, and HTTP 503 `redis_unavailable` without the dial text after the server closes (`services/core-api/handlers/handlers_test.go`).
- `TestSessionWritesPasskeyBeforeConsent` is in `scripts/soakattest/session_behavior_test.go`. README and `docker-compose.soak.yml` share `SOAK_LIVE_TTL_SECONDS` default 15, and the README states ingest still clamps at 90 seconds.
- `TestTamperedRetainedChainIsIntegrityFailed` and `TestTruncatedPageCannotForgeGenesis` require `integrity_failed`. `TestRetainedChainWithoutGenesisIsUnverified` requires `unverified` only for an internally consistent prefix gap (`internal/auth/audit_page_test.go`).

The other #56 / #58 Go, contract, nginx, and soak files that were not in the four UX conflicts are also byte-identical to `b7eea1d`. Eight security-side blobs differ, and each difference is a #60 UX addition or an E2E stabilization, not a removed control:

| File | What `develop` has beyond `b7eea1d` |
|---|---|
| `apps/public/src/components/DemoPage.tsx` | `← Home`, `min-h-11` theme items, `reducedMotion`, `focus:outline-none` on `<main>` |
| `apps/user/src/pages/MorePage.tsx` | Grouped hub with Alerts first, plus Administration → Admin console (`Requires step-up ↗`) |
| `apps/user/src/pages/SecurityPage.tsx` | `rebind=1` banner, `SecurityError` copy, Current badge, confirm `Dialog`, `onCloseAutoFocus` |
| `apps/user/src/pages/SettingsPage.tsx` | Identical to #60. `dirtyFields.theme` guards `setTheme`. `min-h-11` and error `aria-describedby` kept |
| `apps/user/src/pages/MapPage.tsx` | Empty-state map stays mounted; marker `aria-label`s; first remote `flyTo` |
| `apps/user/src/components/SignInRequired.tsx` | Centered gate card plus `locationReturnPath` on the login and setup links |
| `apps/user/vite.config.ts` | Preview proxy for `/api` and `/ws` (`ws: true` to port 8081) |
| `tests/e2e/specs/focus-ring.spec.ts` | Live `storageState` and a pointer click on `h1` before the focus assertion |

### PR #57 and PR #60

PR #57 merged as `670302d` and is an ancestor of `develop`. PR #60 merged as `24ca890`, the parent of the squash. The #57 head `2cf1381fb4b97bd07c839d73f82ff1513fed1b98` and the #60 head `ec4fd16c9fb2c10c6d85344d634cf1be61701843` are not in this clone; those PRs were squash-merged, and the merge commits are.

Seven files changed by #57 differ again at `762eb6b` because #58/#61 edited the admin shell and health summary: `AdminShell.tsx`, `AdminDemoPage.tsx`, `HealthPage.tsx`, `OverviewPage.tsx`, `StepUpPage.tsx`, `adminFormat.ts`, and removal of the legacy admin `DemoPage.tsx`. The WCAG structure from #57 is still present: `Sheet` drawer, `min-h-11` targets, and `aria-current="page"` in `apps/admin/src/layouts/AdminShell.tsx`.

#60 blobs that differ from `develop` are the same conflict set plus `tests/e2e/specs/user-public-audit.spec.ts` (callback audited while signed out, matching the #58 redirect) and `tests/e2e/specs/light-contrast.spec.ts` (one `h1` click before the focus poll). `SettingsPage.tsx` matches #60 exactly.

## 3. Independent gate execution

Host toolchain before this gate: `/usr/bin/go` is `go1.22.2`. This gate installed Go `1.26.12` at `/home/ubuntu/.local/go` and ran every Go command with that binary (`go version go1.26.12 linux/amd64`, `GOTOOLCHAIN=local`). Node is `v22.24.0`. pnpm was activated as `9.15.0` via corepack, matching `packageManager`.

### Docker soak and outage drills

| Check | Result |
|---|---|
| `command -v docker` | not found |
| `docker compose` | not found |
| `/var/run/docker.sock`, `/run/docker.sock` | absent |
| `podman`, `nerdctl` | not found |
| `make soak` | not run |
| Live Postgres stop/recover drill | not run |
| Live Redis stop/recover drill | not run |

No soak status code, TTL, or recovery time is recorded from this VM. PR #61's soak write-up is not evidence for this gate.

In-process substitutes that did run:

| Command | Result |
|---|---|
| `go test -race -count=3 -timeout=10m ./internal/auth -run 'TestRetainedChainWithoutGenesisIsUnverified\|TestTamperedRetainedChainIsIntegrityFailed\|TestTruncatedPageCannotForgeGenesis\|TestFinishLoginStepUp'` | PASS, 4 tests × 3, `AUTH_COUNT3_EXIT=0` |
| `go test -race -count=3 -timeout=10m ./services/core-api/handlers -run TestLiveRedisWrappedNilIsEmptyAndWrappedTransportIs503` | PASS × 3, `REDIS_COUNT3_EXIT=0` |
| `go test -race -count=3 -timeout=10m ./services/ingest-gateway -run 'TestTelemetryHandshakeDatabaseOutageIs503\|TestRecordingControlDatabaseOutageIs503AndMissingSessionStays401\|TestLiveWSDatabaseOutageIs503AndMissingSessionStays401\|TestOpenLiveRedisFailsClosedInProduction'` | PASS, 4 tests × 3, exit 0 |

`TestNginxAdminRedirectKeepsQueryAndHostIsNormalized` passed its static config checks and then skipped: `nginx_redirect_test.go:59: docker not available for the live redirect check`.

### Go gates

`gofmt -l` on `go list -f '{{.Dir}}' ./...` and on `scripts/retention.go` printed no files. `GOFMT_RESULT=PASS`.

`go vet ./...` exit 0. `go vet ./scripts/retention.go` exit 0.

`go test -race -count=1 -timeout=20m ./...` exit 0. Fourteen packages:

| Package | Result |
|---|---|
| `internal/auth` | ok 98.482s |
| `internal/confidence` | ok 1.026s |
| `internal/geospatial` | ok 1.011s |
| `internal/observability` | ok 1.099s |
| `internal/privacy` | ok 1.034s |
| `scripts` | ok 1.020s |
| `scripts/soakattest` | ok 15.506s |
| `services/camara-bridge` | ok 1.156s |
| `services/core-api` | ok 1.100s |
| `services/core-api/handlers` | ok 303.673s |
| `services/core-api/middleware` | ok 1.073s |
| `services/ingest-gateway` | ok 1.598s |
| `simulators/camara` | ok 1.043s |
| `tests/integration` | ok 1.120s |

A second `-count=3` of the full module was not run. The focused `-count=3` commands above passed.

### Vulnerability and secret scans

`govulncheck` v1.11.0, Go `go1.26.12`, vuln DB updated `2026-12-16 21:59:06 +0000 UTC`. Command `govulncheck ./...` printed `No vulnerabilities found.` Exit 0.

`pnpm install --frozen-lockfile` with pnpm `9.15.0`: 517 packages, `INSTALL_EXIT=0`.

`pnpm audit`: `No known vulnerabilities found`. `AUDIT_EXIT=0`.

`gitleaks` `8.30.1`:

| Scan | Result |
|---|---|
| `gitleaks detect --source . --log-opts="origin/main..origin/develop" --redact` | 16 commits, 1 finding, exit 1 |
| `gitleaks detect --source . --no-git --redact` | 2 findings, exit 1 |

Both findings are `generic-api-key` on test fixtures, not credentials:

- `packages/api-client/test/client.test.ts` (range hit at line 59, commit `d0b99ac`; tree hit at line 66). Sample WebAuthn assertion bytes (`SAMPLE_ASSERTION`), entropy 3.51.
- `internal/privacy/privacy_test.go` line 10. Fixture string fed to `TestRedactString_LatLonMSISDNToken` so the redactor is asserted to remove it. Entropy 3.94. This line is outside `main..develop` (the range scan did not report it).

No production secret was reported.

### Web, OpenAPI, and Playwright

| Command | Result |
|---|---|
| `pnpm -r --if-present typecheck` | exit 0. `@geo/config`, `@geo/api-client`, `@geo/maps`, `@geo/ui`, `@geo/public`, `@geo/admin`, `@geo/user` |
| `pnpm --filter "./packages/*" --if-present test` | exit 0. config 6/6, maps 14/14, api-client 37/37, 0 failed, 0 skipped |
| `pnpm --filter @geo/admin test` | 4/4 `summarizeServiceHealth`, 0 failed |
| `pnpm -r --filter "./packages/*" --filter "./apps/*" build` | exit 0 |
| User entry bundle | `apps/user/dist/assets/index-B1krPu42.js` gzip 79098 bytes, `maplibre` count 0, `apps/user/dist/sw.js` `pmtiles` count 0. Limit is 204800 |
| `npx --yes @redocly/cli@1 lint contracts/openapi/openapi.yaml` | exit 0, valid, 6 warnings, 0 errors |
| `go test -count=1 ./tests/integration -run 'TestOpenAPICoversAllCoreAPIRoutes\|TestSchemasAreValidJSON\|...'` | `TestOpenAPICoversAllCoreAPIRoutes` PASS. Six JSON schemas PASS |

Redocly warnings (non-blocking): `no-server-example.com` on `https://localhost:8443`; `operation-4xx-response` on `GET /healthz`, `GET /readyz`, `GET /metrics`, and `GET /api/v1/auth/me`; `no-unused-components` on `Forbidden`.

`pnpm -r --if-present test` then ran `@geo/e2e` with no browser installed and `GEO_E2E_LIVE` unset: **252 failed, 306 skipped, 0 passed**, exit 1. Every failure is `browserType.launch: Executable doesn't exist` for `chromium_headless_shell-1259`. The skips are the live specs. That run is an environment miss, not a product failure.

Live Playwright, after `pnpm --filter @geo/e2e exec playwright install chromium` (Chrome Headless Shell `160.0.8195.19`) and after the preview scripts were started with their package `GEO_BASE`:

```
pnpm --filter @geo/public preview --host 127.0.0.1 --port 4173 --strictPort
pnpm --filter @geo/user preview --host 127.0.0.1 --port 4174 --strictPort
pnpm --filter @geo/admin preview --host 127.0.0.1 --port 4175 --strictPort
```

Readiness: `http://127.0.0.1:4173/` 200, `http://127.0.0.1:4174/app/` 200, `http://127.0.0.1:4175/admin/` 200. User HTML references `/app/assets/index-B1krPu42.js`, which returned 200. An earlier attempt started Vite without `GEO_BASE=/app/` and `/admin/` and was discarded; it is not this count.

```
GEO_E2E_LIVE=1 \
  GEO_PUBLIC_URL=http://127.0.0.1:4173 \
  GEO_USER_URL=http://127.0.0.1:4174 \
  GEO_ADMIN_URL=http://127.0.0.1:4175 \
  pnpm --filter @geo/e2e exec playwright test --project=mobile-360 --project=laptop-1280
```

**186 passed, 0 failed, 0 skipped, 0 flaky. Duration 2.1m. `PW_EXIT=0`.**

### GitHub CI on `develop` `762eb6b`

Workflow run `50186924954` (`https://github.com/abdullahbabuofficial/GEO/actions/runs/50186924954`), event `push`, head branch `develop`, head SHA `762eb6bd3e87bce17d59492cb12a098c797b9347`, conclusion `success`.

Commit statuses API: `state=pending`, `statuses=[]` (no external statuses). Check runs, 8 of 8 `completed` / `success`:

| Job | Conclusion |
|---|---|
| lint-go | success |
| test-go | success |
| web-verify | success |
| contracts | success |
| migrate | success |
| playwright | success |
| security | success |
| ios-compile | success |

There is no soak job in that run.

## 4. Residual P2 assessment

### (a) `chain_status: unverified` has no stored retention-purge anchor

Current behavior (`internal/auth/audit.go`):

- `VerifyAuditPage` treats a `limit+1` row as a truncation probe. The oldest returned row must still link to that probe. Clearing `PrevHash` and recomputing the hash does not become genesis (`TestTruncatedPageCannotForgeGenesis`).
- `ChainStatus` returns `integrity_failed` when the page hashes do not match, including a rewritten hash and a missing middle row (`TestTamperedRetainedChainIsIntegrityFailed`).
- `ChainStatus` returns `unverified` when the page is internally valid and the oldest row still has a `PrevHash` (`audit.go` lines 78–92). `TestRetainedChainWithoutGenesisIsUnverified` drops the genesis row the way `retention_purge_audit_events` does and expects `unverified`.
- `retention_purge_audit_events` (`database/migrations/012_roles_rls_retention.sql`) deletes rows older than `retention_days` under `app.retention_purge=on`. It does not insert a checkpoint row holding the hash of the last deleted event.

Threat model:

- `geo_app` has `SELECT, INSERT` on `audit_events` and no `UPDATE` or `DELETE` (`012_roles_rls_retention.sql` grants). The append-only trigger rejects delete unless `app.retention_purge=on`.
- `EXECUTE` on `retention_purge_audit_events` is revoked from `PUBLIC` and granted to `geo_maintenance` only.
- `OpenStore` reads `rolsuper, rolbypassrls` and refuses a superuser or `BYPASSRLS` role (`internal/auth/postgres.go`). `core-api` exits instead of listening (`services/core-api/main.go` `refuseToStart`).

A `geo_app` session cannot delete a prefix and relabel it as retention. `geo_maintenance` can delete by age, and a superuser can delete outside the function. After either deletion, a consistent surviving suffix is `unverified`, the same status as a legitimate purge. There is no stored anchor that would let a reader prove the surviving `PrevHash` was the recorded purge point.

**Acceptable tracked P2. It does not block this release.** `unverified` means genesis is not in the returned page. It is not a clean bill of health, and it is not `verified`. Tampering inside the retained page stays `integrity_failed`. A later change can store the purged predecessor hash in a row the app role cannot rewrite.

### (b) Port-80 redirect uses `$host`

`infrastructure/nginx/nginx.conf` lines 55–67:

```
server {
  listen 80;
  server_name _;
  location / {
    return 301 https://$host$request_uri;
  }
}
```

`$host` is the request hostname, lowercased, port stripped. `server_name _` accepts any Host, which is what MagicDNS needs. A client that sends `Host: evil.example` receives `Location: https://evil.example$request_uri`. That is an open redirect on the HTTP listener. Nginx rejects CR/LF in Host, so this is not a response-splitting bug. The HTTPS server does not redirect off-host. `/admin` and `/app` use `return 301 /admin/$is_args$args` and `return 301 /app/$is_args$args`. Upstream `Host` and `X-Forwarded-Host` use `$geo_forwarded_host` (`$host`, or `$host:$server_port` when the listen port is not 80 or 443), and the config comments say not to forward raw `$http_host`.

WebAuthn does not accept an arbitrary forwarded host. `ResolveRPIDForContext` (`internal/auth/origin.go`) requires the origin to be in `RPOrigins` and otherwise returns unauthorized. A reflected Host on port 80 does not by itself mint a passkey.

**Acceptable tracked P2. It does not block this release.** The follow-up is an allowlist or a fixed public hostname for the port-80 redirect if that listener is ever reachable by untrusted clients. The static nginx contract test passed; the live container redirect was skipped because Docker is absent.

## 5. `main` (`a10adaf`) versus `develop` (`762eb6b`)

`git log --oneline origin/develop..origin/main`:

| Commit | Parents | What it is |
|---|---|---|
| `029b917a0aecca32e92fd44fc649a18890ebf11f` | `cc5711298f900df5fdfd51348f6e8face55d0906` `ee8b5894913d1c946065f506c7ee594f6cdb1c33` | Merge PR #1, scaffold, onto `main`. Historical merge commit. Its tree content is already in the ancestry of the merge base. |
| `c244db3ad3c1a4b83f6fec2b77e99032dc59427d` | `029b917a0aecca32e92fd44fc649a18890ebf11f` `71b4e8a498e43e6471d5c85e9402dcf1f214c8e1` | Merge PR #4, `develop` at the merge base, onto `main`. No file content beyond that develop snapshot. |
| `a10adaffad34a3922f837b4f18fd1432f78c8609` | `c244db3ad3c1a4b83f6fec2b77e99032dc59427d` | `fix(ci): gofmt packages and pin a resolvable trivy-action (#5)`. Same patch-id as `6b6ef52f205434f512bf19adc4e5148a336aba4c`, which is an ancestor of `develop`. |

`git diff origin/develop...origin/main` (merge base to `main`) is only that gofmt/trivy patch, 18 insertions and 18 deletions:

| File | Change on `main` since the merge base |
|---|---|
| `.github/workflows/ci.yml` | `aquasecurity/trivy-action` `0.28.0` → `0.35.0` |
| `services/camara-bridge/config.go` | gofmt alignment of `Addr` and `Mode` |
| `services/core-api/handlers/auth.go` | gofmt alignment of the `Me` composite literal |
| `services/core-api/handlers/consents.go` | gofmt alignment of `validConsentPurposes` |

`develop` already has `trivy-action@0.35.0` at `.github/workflows/ci.yml:268` (`main` has it at line 164). `develop` then rewrote those Go files. A trial merge of `762eb6b` into `a10adaf` (`git merge --no-commit --no-ff` in a detached worktree, then aborted) auto-merged `ci.yml` and `auth.go` to blobs identical to `develop`, and conflicted only in:

- `services/camara-bridge/config.go` — alignment plus the comment arrow (`→` on `main`, `->` on `develop`). `DatabaseURL` is on `develop` at lines 18 and 34.
- `services/core-api/handlers/consents.go` — the same key alignment. `develop`'s side of the hunk includes `consentDTO` at line 24. Taking `main`'s side of that hunk deletes `consentDTO`.

**A `develop` → `main` PR must keep `develop`'s text for both conflicted files, keep `trivy-action@0.35.0`, and keep `develop`'s CI, auth, and consent behavior.** The two merge commits on `main` do not carry unique file content to port. The twenty commits on `develop` since the merge base are the release payload, including #54–#61.

`develop` commits not on `main`:

```
762eb6b merge: unify security QA gate (#56), remote HTTPS auth (#58), and outage drill fixes (#59) onto develop + live Docker soak (#61)
24ca890 fix(user,public,maps): User PWA & Public E2E UI/UX, mobile responsiveness & WCAG 2.2 AA audit remediation (#60)
670302d fix(admin,ui): Admin E2E UI/UX, mobile responsiveness & WCAG 2.2 AA audit remediation (#57)
40ab971 feat: complete live admin ops, Postgres RLS persistence, Idempotency-Key, retention CronJob, iOS CI & live Playwright E2E (#55)
d0b99ac feat: complete GEO Sentinel remediation & UX completion (WP-01..WP-13, UXP-01..UXP-22) (#54)
8eb997d UXP-04: map empty-state actions and device sheet layout (#52)
3513672 UXP-06: AA-contrast light theme tokens and primary button labels (#53)
9e4a541 UXP-03: show enrollment token and send CSRF on enroll confirm (#49)
fef732e UXP-05: visible focus rings and 44px targets on shared controls (#51)
71e9d6f feat(maps): keep the basemap on-origin or blank (#50)
ae56be8 Merge pull request #45 from abdullahbabuofficial/cursor/ux-plan-2026-12-15-ffcb
1728256 docs(pipeline): link UX plan work packages to issues #23-#44
be12412 docs(pipeline): add UX remediation plan for 2026-12-15
bc07631 Merge pull request #20 from abdullahbabuofficial/cursor/ci-gofmt-trivy-pin-b6f2
2245efd Merge pull request #21 from abdullahbabuofficial/cursor/ux-audit-2026-12-15-a9ae
8588ee6 docs: add 2026-12-15 GEO Sentinel UX audit
6b6ef52 fix(ci): gofmt packages and pin a resolvable trivy-action
66a3978 Merge pull request #19 from abdullahbabuofficial/cursor/backend-audit-2026-12-15-0f7d
37f2678 docs: link backend plan to work-package issues
e1a291f docs: add backend audit and remediation plan
```

## 6. Privacy invariants

| Invariant | Evidence on `762eb6b` |
|---|---|
| Live coordinates expire within 90s | `privacy.LiveLocationMaxTTL` is 90s. `ClampLiveTTL` caps any larger or non-positive TTL at 90s and floors sub-second values at 1s (`internal/privacy/retention.go`). Ingest writes use `privacy.ClampLiveTTL(g.LiveTTL)` in `services/ingest-gateway/telemetry.go` and `server.go`. `TestLiveTTLClampContract` PASS (`0` and `180s` → `90s`, `30s` stays `30s`). |
| Production `REDIS_URL` fails closed | `openLiveRedis` returns an error when the URL is empty and `GEO_ENV` is production (`services/ingest-gateway/main.go`). `TestOpenLiveRedisFailsClosedInProduction` PASS × 3. Development may still use the in-memory map. `core-api` does not keep a process-memory live store: an empty `REDIS_URL` logs and live reads return an empty list (`services/core-api/main.go`, `location.go`). |
| No trip history without `trip_recording` | Ingest checks `trip_recording` before `AppendPoint` and returns `consent_denied` otherwise (`services/ingest-gateway/telemetry.go`). `gateway_test.go` asserts no trip point is stored when that consent is missing. Session start and trip create return 403 `consent_denied` without it (`services/core-api/handlers/sessions.go`, `trips.go`). |
| Simulated carrier data is labeled | `modeLabel` returns `provider` only for provider mode and `simulated` otherwise (`services/camara-bridge/webhook.go`). Status JSON sets `evidenceLabel` from that (`services/camara-bridge/server.go`). Soak requires `evidenceLabel=simulated` (`scripts/soak.sh`). User Trust and Admin carrier screens render a Simulated badge distinct from Provider. |

Live HTTP responses set `Cache-Control: no-store` on the live location read (`services/core-api/handlers/location.go`).

## 7. Verdict

**GO** for opening a `develop` → `main` release PR.

What passed on this VM: merge-content integrity for #56–#61, gofmt, `go vet`, `go test -race -count=1` (14 packages), focused `-count=3` outage and audit tests, `govulncheck` clean on Go 1.26.12, frozen pnpm install, `pnpm audit` clean, typecheck, package and admin unit tests, production builds, Redocly (0 errors), OpenAPI route coverage, and live Playwright **186/186** on ports 4173/4174/4175. GitHub Actions on `762eb6b` is 8/8 success. The two P2 items above are accepted and tracked. Privacy invariants above hold in code. gitleaks exits 1 only on the two test fixtures.

(a) The live Docker soak and PG/Redis outage drill evidence is supplied and signed by GEO Backend Engineer in Addendum A (commit `92dc05d05d86201bc3fccb5fca6906c2a376537e`), because the QA VM lacks Docker. QA verified the diff, attribution, and consistency with all QA-executed gates. `make soak` exited 0 with 6/6 healthy containers, `/healthz` and `/readyz` 200, ingest `ok: true` / `mode: volatile`, Redis TTL 15 (`> 0`, `<= SOAK_LIVE_TTL_SECONDS` 15, `<= 90`), a geofence created, and `evidenceLabel=simulated`. Postgres and Redis outages returned 503 on the authenticated fail-closed routes and 401 when the session was absent, then recovered in 427 ms and 294 ms with app `RestartCount` 0. The stack was removed with `docker compose down -v`.

(b) When opening the `develop` → `main` release PR, resolve the two conflicts (`services/camara-bridge/config.go` and `services/core-api/handlers/consents.go`) in favor of `develop` (`DatabaseURL`, `consentDTO`) while preserving `trivy-action@0.35.0`.

---

## Addendum A — Live Docker verification

Signed: **GEO Backend Engineer**
Addendum written: `2026-12-18T04:31:12Z` / `2026-12-18T10:31:12+06:00`
Tested SHA: `762eb6bd3e87bce17d59492cb12a098c797b9347` (detached checkout of `origin/develop`)
Note branch at the start of this run: `cursor/release-readiness-2026-12-18-ac1b` @ `3a30ad68e93f82892d6987d3817dbfcec68bf364`

`git fetch origin` confirmed `origin/develop` is `762eb6bd3e87bce17d59492cb12a098c797b9347` and `origin/cursor/release-readiness-2026-12-18-ac1b` is `3a30ad68e93f82892d6987d3817dbfcec68bf364`. `git diff --name-status 762eb6bd3e87bce17d59492cb12a098c797b9347 origin/cursor/release-readiness-2026-12-18-ac1b` listed only `A docs/pipeline/release-readiness-2026-12-18.md`. The live checks ran on the detached SHA. This addendum was appended after switching back to `cursor/release-readiness-2026-12-18-ac1b`. No merge was made. `main` and `develop` were not updated. Section 7 above remains the QA verdict.

### Environment

| Item | Observed |
|---|---|
| Host | Ubuntu 24.04.5, kernel `6.12.120+` |
| Go used by `make migrate` and `scripts/soakattest` | `go1.26.12 linux/amd64` |
| Docker client / server | `29.1.3` (`docker.io 29.1.3-0ubuntu3~24.04.2`) |
| Compose | `2.40.3+ds1-0ubuntu1~24.04.1` |
| systemd | `offline`. `containerd` and `dockerd` were started directly |
| `docker info` | Server `29.1.3`, storage driver `overlayfs`, Firewall Backend `iptables` |

Docker was absent at the start of this run (`docker: command not found`). `docker.io`, `docker-compose-v2`, and `iptables` were installed from Ubuntu 24.04 packages.

`iptables-legacy -S` showed `-P FORWARD DROP`, with `DOCKER-FORWARD` accepting `docker0`. The `iptables` alternative pointed at `iptables-nft`. That is the bridge-drop case in `infrastructure/docker/README.md`. Before `dockerd` listened, the alternatives were switched and the daemon was started as:

```
update-alternatives --set iptables /usr/sbin/iptables-legacy
update-alternatives --set ip6tables /usr/sbin/ip6tables-legacy
dockerd --iptables=true --ip6tables=false --firewall-backend=iptables
```

`iptables --version` then reported `iptables v1.8.10 (legacy)`. A user-defined network (`geo-fw-test`) carried a TCP connection between two `busybox:1.36` containers: `wget` to a non-HTTP listener returned `Connection reset by peer`, which means the dial reached the peer.

The compose project was `geo-sentinel` (`infrastructure/docker/docker-compose.yml` plus `docker-compose.soak.yml`). After the drills, `docker compose down -v --remove-orphans` removed all six containers, volume `geo-sentinel_geo_pgdata`, and network `geo-sentinel_default`. `docker ps -a --filter name=geo-sentinel` was empty.

### Check 1 — `make soak`

Window: `2026-12-18T04:27:04Z` (`2026-12-18T10:27:04+06:00`) through `2026-12-18T04:28:30Z` (`2026-12-18T10:28:30+06:00`).

`make soak` exit code: **0** (`SOAK_EXIT=0`).

`docker compose ps` immediately after the soak, before either drill:

| Container | Image | Status |
|---|---|---|
| `geo-sentinel-core-api-1` | `geo-sentinel-core-api` | Up (healthy), `127.0.0.1:8080->8080/tcp` |
| `geo-sentinel-ingest-gateway-1` | `geo-sentinel-ingest-gateway` | Up (healthy), `127.0.0.1:8081->8081/tcp` |
| `geo-sentinel-camara-bridge-1` | `geo-sentinel-camara-bridge` | Up (healthy), `127.0.0.1:8082->8082/tcp` |
| `geo-sentinel-camara-simulator-1` | `geo-sentinel-camara-simulator` | Up (healthy), `127.0.0.1:8090->8090/tcp` |
| `geo-sentinel-postgres-1` | `postgis/postgis:16-3.4` | Up (healthy), `127.0.0.1:5432->5432/tcp` |
| `geo-sentinel-redis-1` | `redis:7.4-alpine` | Up (healthy), `127.0.0.1:6379->6379/tcp` |

`scripts/soak.sh` prints `OK` only after HTTP 200. It printed `OK` for `/healthz` on core, ingest, bridge, and the simulator; `/readyz` and `/metrics` on core, ingest, and bridge. A direct curl in that same window returned:

| URL | HTTP | Body |
|---|---|---|
| `http://127.0.0.1:8080/healthz` | 200 | `{"status":"ok"}` |
| `http://127.0.0.1:8080/readyz` | 200 | `{"status":"ready"}` |
| `http://127.0.0.1:8081/healthz` | 200 | `{"ok":true,"service":"ingest-gateway"}` |
| `http://127.0.0.1:8081/readyz` | 200 | `{"ok":true,"service":"ingest-gateway"}` |
| `http://127.0.0.1:8082/healthz` | 200 | `{"mode":"simulator","status":"ok"}` |
| `http://127.0.0.1:8082/readyz` | 200 | `{"mode":"simulator","status":"ready"}` |
| `http://127.0.0.1:8090/healthz` | 200 | `{"mode":"simulated","status":"ok"}` |

Further soak lines:

- `GET /api/v1/auth/me` HTTP 200, `setup_required=True`, `authenticated=False` before bootstrap.
- Unauthenticated `POST /v1/devices/soak-device/recording/start` HTTP 401.
- Simulator path: `OK`.
- WebAuthn bootstrap: `bootstrapped 702b83a5-b07c-45f7-a946-f8812deb5f31`, `enrolled e8ecb044-b450-42f6-8035-69093c300724`, `SESSION_OK`.
- Geofence: `geofence_created 296f2ebb-7a9a-450c-af74-5342c6d702bb`, `GEOFENCE_OK`. `soakattest geofence` prints `GEOFENCE_OK` after the create response and a following read whose `id` matches.
- Ingest ack:

```
{"type":"telemetry.ack","kind":"live","device_id":"e8ecb044-b450-42f6-8035-69093c300724","seq":1797568110082739360,"server_time":"2026-12-18T04:28:30Z","ok":true,"mode":"volatile","message":"accepted"}
```

- `SOAK_LIVE_TTL_SECONDS` cap: **15**. The ingest container's `LIVE_LOCATION_TTL_SECONDS` was `15`. Soak printed `redis live:device:e8ecb044-b450-42f6-8035-69093c300724 ttl=15 soak_cap=15` and `OK live TTL 15 is > 0 and <= soak cap 15 and <= 90`.
- `evidenceLabel=simulated` (`GET /admin/status` HTTP 200; soak.sh exits unless that field is `simulated`).

### Check 2 — Postgres outage and recovery

Postgres was stopped with `docker compose stop -t 8 postgres` at `2026-12-18T04:29:41.714Z` (`2026-12-18T10:29:41.714+06:00`). The stop command returned in **197 ms**. Container status was `exited`, exit code 0, `RestartCount` 0. Compose showed `Exited (0)`. Core, ingest, bridge, simulator, and Redis stayed `Up (healthy)` with `RestartCount` 0.

Requests while Postgres was stopped. The timed pass and an immediate second stop (used only to read raw bytes) returned the same status codes. Bodies below are the raw bytes from that second read. Where the timed log and the raw read differ, the difference is a trailing newline the timed logger stripped.

| Request | HTTP | Content-Type | Raw body |
|---|---|---|---|
| `GET /api/v1/geofences/296f2ebb-7a9a-450c-af74-5342c6d702bb` with `geo_session` | 503 | `application/json` | `{"error":{"code":"service_unavailable","message":"database_unavailable"}}` |
| `GET /api/v1/geofences` with no cookie | 401 | `application/json` | `{"error":"unauthorized"}` |
| `GET /ws/v1/telemetry` with enrolled device HMAC headers | 503 | `application/json` | `{"ok":false,"error":"database_unavailable"}` |
| `POST /v1/devices/e8ecb044-b450-42f6-8035-69093c300724/recording/start` with `geo_session` and `{"trip_id":"trip-1"}` | 503 | `text/plain; charset=utf-8` | `database_unavailable\n` |
| `POST /api/v1/auth/login/verify` body `{"step_up":true}` with `geo_session` and `X-CSRF-Token` | 503 | `application/json` | `{"error":{"code":"service_unavailable","message":"database_unavailable"}}\n` |
| `POST /api/v1/auth/login/verify` body `{"step_up":true}` with no cookie | 401 | `application/json` | `{"error":{"code":"unauthorized","message":"unauthorized"}}\n` |
| `GET /ws/v1/live` with `geo_session` | 503 | `application/json` | `{"ok":false,"error":"database_unavailable"}` |
| `GET /ws/v1/live` with no cookie | 401 | `text/plain; charset=utf-8` | `unauthorized\n` |
| `GET /readyz` on core (same window) | 503 | `application/json` | `{"status":"not_ready"}\n` |

On the timed pass those nine responses returned in 1–32 ms (the authenticated geofence read was 32 ms; the others were 1–2 ms).

Recovery timer start, the instant `docker compose start postgres` was issued: `2026-12-18T04:29:42.187Z` (`2026-12-18T10:29:42.187+06:00`).

| Marker | Elapsed from timer start |
|---|---|
| `compose start` returned | 198 ms |
| core `GET /readyz` HTTP 200, body `{"status":"ready"}` | **410 ms** |
| authenticated `GET /api/v1/geofences/296f2ebb-7a9a-450c-af74-5342c6d702bb` HTTP 200, returned `id` matched `296f2ebb-7a9a-450c-af74-5342c6d702bb` | **427 ms** |
| Both conditions true | **427 ms** |

The geofence read body contains the fence geometry. That payload is omitted here. The id match is the check `soakattest` uses.

App container `RestartCount` stayed **0** through the stop and the recovery. `StartedAt` for core-api (`2026-12-18T04:28:20.04109476Z`), ingest-gateway (`2026-12-18T04:28:20.040964998Z`), camara-bridge (`2026-12-18T04:28:25.14591428Z`), and camara-simulator (`2026-12-18T04:28:19.538013448Z`) did not change. Postgres `RestartCount` stayed 0 because `compose stop` is an explicit stop. Its `StartedAt` after `compose start` was `2026-12-18T04:29:42.286989766Z`. Docker still showed Postgres `health: starting` at the moment core `/readyz` and the authenticated read were already 200.

### Check 3 — Redis outage and recovery

Redis was stopped with `docker compose stop -t 5 redis` at `2026-12-18T04:29:43.034Z` (`2026-12-18T10:29:43.034+06:00`). Container status was `exited`, exit code 0, `RestartCount` 0. The four app containers stayed up, `RestartCount` 0, same `StartedAt` as above.

| Request | HTTP | Elapsed | Body and headers |
|---|---|---|---|
| core `GET /readyz` | 503 | 416 ms | `{"status":"not_ready"}`. Same `Readyz` writer as the byte-captured Postgres-down `/readyz`, whose raw body is that JSON plus `\n` |
| `GET /api/v1/locations/live` with `geo_session` | 503 | 411 ms | `{"error":{"code":"service_unavailable","message":"redis_unavailable"}}`. `Cache-Control: no-store`. `Pragma: no-cache`. Written by `writeJSON`, which appends `\n` |
| ingest live point (`soakattest ingest`) | WebSocket ack | — | see below |

Ingest ack while Redis was stopped (`ok: false`):

```
{"type":"telemetry.ack","device_id":"e8ecb044-b450-42f6-8035-69093c300724","seq":1797568184864355621,"server_time":"2026-12-18T04:29:44Z","ok":false,"mode":"error","message":"failed to store live location","error":"live_store_failed"}
```

`soakattest ingest` exit code 0 (it prints the ack; the ack itself is fail-closed).

Recovery timer start, the instant `docker compose start redis` was issued: `2026-12-18T04:29:46.093Z` (`2026-12-18T10:29:46.093+06:00`).

| Marker | Elapsed from timer start |
|---|---|
| `compose start` returned | 189 ms |
| core `GET /readyz` HTTP 200, body `{"status":"ready"}` | **292 ms** |
| ingest `GET /readyz` HTTP 200, body `{"ok":true,"service":"ingest-gateway"}` | **294 ms** |
| Both `/readyz` probes 200 | **294 ms** |

Post-recovery `GET /api/v1/locations/live` with the same session: HTTP **200** in 4 ms, `Cache-Control: no-store`, `Pragma: no-cache`, body:

```
{"generated_at":"2026-12-18T04:29:46.589329661Z","points":[]}
```

`points` is empty. Redis was started with no AOF and no RDB (`appendonly no`, `--save ""`), so the pre-outage live key was gone.

Post-recovery ingest ack:

```
{"type":"telemetry.ack","kind":"live","device_id":"e8ecb044-b450-42f6-8035-69093c300724","seq":1797568186594684788,"server_time":"2026-12-18T04:29:46Z","ok":true,"mode":"volatile","message":"accepted"}
```

`TTL live:device:e8ecb044-b450-42f6-8035-69093c300724` = **15**. Cap `SOAK_LIVE_TTL_SECONDS` = 15. `15 > 0`, `15 <= 15`, and `15 <= 90`.

App `RestartCount` values were still **0** after Redis recovery, and the four app `StartedAt` timestamps were unchanged. Redis `RestartCount` stayed 0. Its `StartedAt` after `compose start` was `2026-12-18T04:29:46.192561949Z`. Docker still showed Redis `health: starting` when both `/readyz` probes had already returned 200.

### Privacy checks on this run

| Check | Result |
|---|---|
| Soak live TTL | 15 seconds, greater than 0, within the 15 second soak cap, and within 90 seconds |
| Post-recovery live TTL | 15 seconds, same bounds |
| Ingest container `LIVE_LOCATION_TTL_SECONDS` | 15 |
| Live read cache headers | `Cache-Control: no-store` and `Pragma: no-cache` on the Redis-down 503 and on the post-recovery 200 |
| Carrier label | `evidenceLabel=simulated` |
| Live read after Redis recovery | HTTP 200, `points: []` |
| Coordinates, MSISDN, session cookies, bootstrap token, device ingest secret | omitted from this addendum. The Postgres volume that held the soak owner and geofence was removed with `down -v` |

### What this addendum leaves in place

Section 7 stays **NO-GO** until QA updates it. Items 1 and 2 in that section are the logs above, taken on this host against `762eb6bd3e87bce17d59492cb12a098c797b9347`. Item 3 (the `develop` → `main` conflict text) is unchanged by this run.

Signed: GEO Backend Engineer, `2026-12-18T04:31:12Z` UTC, `2026-12-18T10:31:12+06:00`.

## QA acceptance of Addendum A

QA reviewed commit `92dc05d05d86201bc3fccb5fca6906c2a376537e`. The diff adds only this file and leaves sections 1–6 byte-for-byte as first written. The Docker run is attributed to GEO Backend Engineer, not to the QA VM. The logs cover every soak and outage item section 7 required. Section 7 is now **GO**. Note (b) still applies when the `develop` → `main` release PR is opened.
