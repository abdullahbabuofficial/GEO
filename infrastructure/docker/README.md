# infrastructure/docker/

Ownership: **Agent A6 (Infra/QA)**

- `docker-compose.yml` — local stack (PostGIS, volatile Redis, services, nginx, OTel, Prometheus, Grafana)
- `docker-compose.soak.yml` — TLS-free published ports for local soak (`make soak`)
- `docker-compose.override.example.yml` — copy to `docker-compose.override.yml` for published ports
- `Dockerfile.golang` — multi-stage Go 1.26.12 image (`ARG PACKAGE=./services/core-api|./simulators/camara|…`)

`infrastructure/go.mod` is a nested module so `Dockerfile.golang` is not parsed by the root Go toolchain.

TLS-free soak (direct localhost ports):

```bash
cp .env.example .env   # set GEO_OWNER_BOOTSTRAP_TOKEN + FIELD_ENCRYPTION_KEY
make soak              # postgres/redis → migrate → services → scripts/soak.sh
```

Ports: `8080` core-api, `8081` ingest, `8082` camara-bridge, `8090` simulator, `5432` postgres, `6379` redis.
Nginx/TLS is available via `make dev` (`--profile tls`). `location = /admin` and `location = /app` redirect with `$is_args$args`, so `/admin?x=1` becomes `/admin/?x=1`. `Host` and `X-Forwarded-Host` use `$host`, plus `:$server_port` only when the listen port is not 80 or 443. Set `GEO_RP_ID` to the hostname (for example `host.tailnet.ts.net`) and `GEO_RP_ORIGINS` to each browser origin, including the port when it is not 443.

`make soak` runs `scripts/soak.sh`, which checks health, readiness, and metrics, then uses `scripts/soakattest` for a WebAuthn bootstrap (or a later login from `.soak/state.json`). The passkey is written to `.soak/state.json` before consent or enrollment, so a later failure can still log in. Soak then requires a live ingest ack (`ok: true`, `mode: volatile`) before it reads `device_id`, and a Redis TTL greater than 0 and at most `SOAK_LIVE_TTL_SECONDS` (default 15, shared with `docker-compose.soak.yml`) and at most 90 seconds. That 15s default is the soak cap, not a replacement for `ClampLiveTTL`: ingest still refuses to store a live coordinate for longer than 90 seconds. The script also creates or reads a geofence and checks `GET /admin/status` for `evidenceLabel` `simulated`. The soak admin token is `GEO_ADMIN_TOKEN`, or `soak-admin-token` when that variable is unset. `.soak/` holds the passkey state and is gitignored.

### Restart policy

Compose sets `restart: unless-stopped`. `docker kill` (and `docker stop`) is an explicit stop: the daemon records the container as stopped and does not start it again. An in-container crash, including `SIGKILL` of pid 1 from the host namespace, is not an explicit stop, so the policy starts a new process. Expect that new process to become healthy on the next healthcheck interval.

### Bridge firewall on nested hosts

Some VMs already have an `iptables-legacy` `FORWARD` policy of `DROP` that only accepts `docker0`. Docker 29's default nftables backend programs a different table, so containers can ping the bridge gateway and still time out talking to each other (`connection refused` is not the symptom; the dial times out). Postgres can look healthy because its healthcheck runs inside the container.

If compose bridge traffic drops, point dockerd at the legacy backend and restart it:

```bash
sudo update-alternatives --set iptables /usr/sbin/iptables-legacy
sudo update-alternatives --set ip6tables /usr/sbin/ip6tables-legacy
sudo dockerd --iptables=true --ip6tables=false --firewall-backend=iptables
```

Confirm with a user-defined network: two containers on that network should complete a TCP connect. Switching the alternatives back to nftables without also moving the `FORWARD` policy drops the bridge again.
