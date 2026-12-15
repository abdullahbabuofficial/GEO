# GEO Sentinel — Claude / coding-agent rules

Follow `AGENTS.md` invariants exactly. This file is a short operational mirror.

## Before coding

1. Read `docs/SPEC.md`, contracts under `contracts/`, and `docs/TASKS.md`.
2. Confirm your exclusive directory ownership.
3. Do not invent API paths, routes, or design tokens.

## Privacy

- Live coordinates → Redis only, TTL 90 seconds, deleted on stop/revoke.
- Recorded trips → explicit opt-in only; ack after durable commit.
- Logs must never contain coordinates, MSISDN, tokens, or location-bearing URLs.
- Location HTTP responses use `Cache-Control: no-store`.

## Auth

- Owner-only. Bootstrap once, then disable `/setup`.
- Passkeys (WebAuthn/FIDO2) for sign-in; fresh hardware-backed step-up for `/admin`.
- Device enrollment requires confirmation on the device being enrolled.

## Carrier

- CAMARA simulator is default. Label Simulated vs Provider in UI and API.
- Missing carrier coverage must never auto-accuse spoofing.

## Verification

Run `make test` (or scoped package tests) after meaningful changes. Do not mark TASKS complete without evidence.
