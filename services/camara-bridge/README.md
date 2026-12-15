# CAMARA Bridge

Provider-independent adapter between GEO Sentinel and CAMARA network APIs
(**CAMARA r4.3** orientation).

Pinned surfaces:

- Geofencing Subscriptions **0.6.0**
- Location Verification **3.1.0**
- SIM Swap **2.2.0**

Default mode is `CAMARA_MODE=simulator` (local stub at `CAMARA_SIMULATOR_URL`).
Live `provider` mode is a stub until a carrier integration is approved. All
simulated evidence is labeled `mode=simulated`.

## Run

```bash
export CAMARA_MODE=simulator
export CAMARA_BRIDGE_ADDR=:8082
export CAMARA_WEBHOOK_SECRET=dev-webhook-secret
export CAMARA_SIMULATOR_URL=http://localhost:8090
go run ./services/camara-bridge
```

## Endpoints

| Method | Path | Notes |
|---|---|---|
| `GET` | `/healthz` | Liveness + active mode |
| `POST` | `/webhooks/camara` | CloudEvents sink; HMAC `X-Camara-Signature: sha256=…` |
| `GET` | `/admin/status` | Simulated vs provider + API pins |
| `GET` | `/admin/subscriptions/quota` | Quota scaffold |
| `POST` | `/v1/verify-location` | Proxy Location Verification 3.1.0 |
| `POST` | `/v1/sim-swap/check` | Proxy SIM Swap 2.2.0 |

## Internals

- `Provider` interface with `SimulatorAdapter` and `ProviderStub`
- Durable event dedup: in-memory TTL map + `PostgresEventDeduper` scaffold
- `ConfidenceEvidenceSink` for forwarding network evidence
- Subscription renew / cancel / expire / retry / quota scaffolds
