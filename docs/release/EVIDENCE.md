# Release evidence pack

## Commands run

```bash
export PATH="/usr/local/go1.23.4/bin:$PATH"
go test ./...
pnpm install
pnpm --filter @geo/user typecheck && pnpm --filter @geo/user build
pnpm --filter @geo/admin typecheck && pnpm --filter @geo/public typecheck
sudo docker compose -f infrastructure/docker/docker-compose.yml config -q
make soak   # deps + migrate + healthz + enroll/TTL checks
```

## Results (this environment)

| Check | Result |
|---|---|
| Go unit/integration packages | PASS |
| `@geo/user` typecheck + PWA build | PASS (service worker generated) |
| `@geo/admin` / `@geo/public` typecheck | PASS |
| Compose config validation | PASS |
| Compose soak (`make soak`) | PASS — postgres/redis/core/ingest/camara/sim healthy |
| Live API wiring (TanStack Query) | PASS — primary user/admin/public + Settings/Notifications/Privacy/Security |
| Terra Draw circle editor | PASS — packages/maps GeofenceDraw |
| PMTiles basemap hook | PASS — `resolveBasemapStyle` + optional `VITE_PMTILES_URL` |
| Bugbot P1 security/infra fixes | Addressed in branch commits |
| Live Playwright (`GEO_E2E_LIVE=1`, laptop-1280 routes + axe) | PASS — 34 tests |
| E2E CSRF on auth POSTs + setup-complete UX + unauth gate | PASS — browser re-verify |
| CAMARA production | Disabled (simulator) |
| GitHub Actions | Blocked by account billing / spending limit |
| iOS compile | Not run (Linux host) |

## Branch

`cursor/geo-platform-scaffold-930d` — PR https://github.com/abdullahbabuofficial/GEO/pull/1  
Follow-up: `cursor/e2e-setup-fixes-930d` (CSRF / setup / auth-gate fixes)
