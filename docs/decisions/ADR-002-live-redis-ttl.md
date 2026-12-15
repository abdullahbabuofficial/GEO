# ADR-002 — Live location in Redis with 90s TTL

## Status

Accepted

## Context

Durable always-on location history conflicts with the product’s privacy stance. The owner still needs near-real-time presence on the map. We need a clear durability boundary that engineers and UX can reason about.

## Decision

- Store **live-only** device presence exclusively in **Redis**.
- Set key TTL to **≤ 90 seconds** (`LIVE_LOCATION_TTL_SECONDS=90`).
- On each accepted telemetry point for a live session: `SET` with TTL refresh.
- On session stop or device revoke: **explicit DELETE** of live keys and publish a clear event.
- Do not rely on Redis AOF/RDB for live key durability in production compose.
- WebSocket **live ack** means volatile accept only.
- **Trip ack** is separate and occurs only after durable Postgres/Timescale commit.
- Never write live coordinates to Postgres, logs, or browser durable storage.

## Consequences

- Devices must refresh more frequently than TTL or appear stale/offline.
- Map UI must implement `stale-location` before full disappearance.
- Ops must not treat Redis snapshots as location archives.
- Horizontal scaling of ingest requires shared Redis and careful fan-out.

## Alternatives considered

| Alternative | Why rejected |
|---|---|
| Postgres upsert of “last point” | Becomes durable history by accident |
| TTL 5–15 minutes | Too long for “live-only” privacy promise |
| Client-only presence | Breaks multi-device admin/map consistency |

## References

- [PRIVACY.md](../PRIVACY.md)
- [ARCHITECTURE.md](../ARCHITECTURE.md) live telemetry sequence
- [DATABASE.md](../DATABASE.md) “never in Postgres”
