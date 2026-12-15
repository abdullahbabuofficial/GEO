# CAMARA Local Simulator

**This is NOT a real mobile-network / carrier integration.**

It is a local HTTP stub oriented around **CAMARA r4.3** APIs for GEO Sentinel development and demos. Every JSON response includes `"mode": "simulated"` so Simulated evidence is never confused with a live Provider.

Pinned API surfaces (stub fidelity, not a certified implementation):

| API | Version |
|---|---|
| Geofencing Subscriptions | 0.6.0 |
| Location Verification | 3.1.0 |
| SIM Swap | 2.2.0 |
| Meta-release | CAMARA r4.3 |

## Run

```bash
go run ./simulators/camara
# listens on :8090 (override with CAMARA_SIM_ADDR)
```

Optional env:

| Variable | Default | Purpose |
|---|---|---|
| `CAMARA_SIM_ADDR` | `:8090` | Listen address |
| `CAMARA_SIM_CLIENT_ID` | `geo-sim-client` | OAuth client id |
| `CAMARA_SIM_CLIENT_SECRET` | `geo-sim-secret` | OAuth client secret |
| `CAMARA_SIM_WEBHOOK_SECRET` | `dev-webhook-secret` | HMAC key when posting CloudEvents |

## Endpoints

| Method | Path | Notes |
|---|---|---|
| `GET` | `/healthz` | Liveness |
| `POST` | `/oauth2/v1/token` | Client-credentials stub |
| `POST` | `/location-verification/v1/verify` | Location Verification **3.1.0** |
| `POST` | `/geofencing/v0.6/subscriptions` | Create circle subscription **0.6.0** |
| `GET` | `/geofencing/v0.6/subscriptions` | List |
| `GET` | `/geofencing/v0.6/subscriptions/{id}` | Get |
| `DELETE` | `/geofencing/v0.6/subscriptions/{id}` | Delete |
| `POST` | `/sim-swap/v2/check` | SIM Swap **2.2.0** |
| `POST` | `/simulate/device-location` | Set simulated UE position |
| `POST` | `/simulate/geofence-event` | Emit enter/exit CloudEvent to sink |
| `POST` | `/simulate/sim-swap` | Toggle simulated recent-swap flag |

Bearer tokens from `/oauth2/v1/token` are required on CAMARA API routes (not on `/healthz` or `/simulate/*`).
