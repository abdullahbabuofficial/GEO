# ADR-005 — MapLibre GL with PMTiles basemap

## Status

Accepted

## Context

The owner map must render live devices and geofences with acceptable offline/PWA behavior, without shipping a proprietary map API key dependency as a hard requirement. Tile costs and privacy (avoid leaking location queries to third parties) matter for a private deployment.

## Decision

- Use **MapLibre GL** for vector map rendering in `packages/maps`.
- Serve basemap tiles via **PMTiles** (HTTP range requests to a static archive), suitable for self-hosting beside Nginx.
- Keep map chrome and controls in-design-system (tokens, a11y, no promo overlays).
- Live markers and geofence layers consume API/WS data; basemap stays separate from private telemetry.
- Document CSP allowlists for workers/blobs required by MapLibre.

## Consequences

- Need a PMTiles generation/update pipeline (infra task).
- Offline shell can show map chrome; must still not cache live coordinates.
- Styling must meet contrast on dark/light themes for controls.
- Mobile performance testing required at 320/375 widths.

## Alternatives considered

| Alternative | Why rejected |
|---|---|
| Mapbox GL proprietary | Licensing / token dependency |
| Google Maps JS | Privacy and key coupling |
| Raster-only Leaflet XYZ | Weaker vector styling / larger offline footprint for equivalent detail |

## References

- [DESIGN_SYSTEM.md](../DESIGN_SYSTEM.md) map section
- [SPEC.md](../SPEC.md) `/app/map`
