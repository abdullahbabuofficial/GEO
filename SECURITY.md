# Security Policy

GEO Sentinel is a **private, single-owner** location intelligence platform.

## Reporting

Report security issues privately to the repository owner. Do not open public issues for vulnerabilities that expose location data, credentials, or authentication bypasses.

## Hard requirements

- Owner-only access; registration disabled after bootstrap.
- Passkey-first authentication; hardware-backed step-up for administration.
- Live location is volatile (Redis TTL ≤ 90s) and never durable by default.
- No credentials, coordinates, MSISDN, or location URLs in logs or traces.
- Authenticated CAMARA webhooks with durable event deduplication.
- Dependency, secret, and container scanning in CI.

See `docs/SECURITY.md` and `docs/THREAT_MODEL.md` for the full model.
