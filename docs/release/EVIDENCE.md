# Release evidence pack (scaffold milestone)

## Commands run

```bash
export PATH="$HOME/.local/go/bin:$PATH"
go test ./internal/... ./services/... ./simulators/... ./tests/integration/...
pnpm install
pnpm --filter @geo/user typecheck && pnpm --filter @geo/user build
pnpm --filter @geo/admin typecheck
pnpm --filter @geo/public typecheck
sudo docker compose -f infrastructure/docker/docker-compose.yml config -q
```

## Results (this environment)

| Check | Result |
|---|---|
| Go unit/integration packages | PASS |
| `@geo/user` typecheck + PWA build | PASS (service worker generated) |
| `@geo/admin` / `@geo/public` typecheck | PASS |
| Compose config validation | PASS |
| Docker Engine | Installed; daemon started manually (no systemd) |
| Go toolchain | Pinned go1.23.4 under `~/.local/go` |
| Node | 22.x + pnpm 9.15.0 |
| CAMARA production | Disabled (simulator) |
| iOS compile | Not run (Linux host) |

## Branch

`cursor/geo-platform-scaffold-930d`
