# ADR-001 — WebAuthn / FIDO2 as sole owner authentication

## Status

Accepted

## Context

GEO Sentinel is a single-owner private platform. Account takeover would expose live and recorded location data. Password-based auth increases phishing and reuse risk. The owner also needs a strong step-up path for administrative operations.

## Decision

- Use **WebAuthn / FIDO2 passkeys** as the primary (and only passwordless) authentication mechanism for the owner.
- Complete one-time bootstrap at `/setup` with `GEO_OWNER_BOOTSTRAP_TOKEN`, then disable registration.
- Store credential public keys in `webauthn_credentials`; never server-hold private keys.
- Provide **hashed, single-use recovery codes** for authenticator loss, followed by mandatory passkey re-bind.
- Require a **fresh hardware-backed assertion** for `/admin` and sensitive admin APIs (step-up), bound to the existing session with a short TTL.

## Consequences

- Browsers/devices without platform authenticators need clear guidance; conditional UI mediation where available.
- RP ID and origin configuration (`GEO_RP_ID`, `GEO_RP_ORIGINS`) become critical deployment parameters.
- Recovery codes must be rate-limited and never logged.
- UX depends on WebAuthn error surfacing (five-state + a11y live regions).

## Alternatives considered

| Alternative | Why rejected |
|---|---|
| Password + TOTP | Weaker phishing resistance; password storage burden |
| Magic links email | Email becomes location-adjacent identity; weaker for admin |
| OIDC social login | Unnecessary third party; multi-account complexity |

## References

- [SPEC.md](../SPEC.md) decisions D2, D3, D18
- [SECURITY.md](../SECURITY.md)
- OpenAPI `/api/v1/auth/*`
