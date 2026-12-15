# GEO Sentinel — Agent Instructions

Read `docs/SPEC.md`, `docs/ARCHITECTURE.md`, `docs/DESIGN_SYSTEM.md`, `docs/TASKS.md`, and `contracts/` before implementing.

## Invariants

1. Read the specifications, contracts, design system and task checklist before implementation.
2. Work exclusively on dedicated feature or fix branches (`cursor/*-930d` in this environment).
3. Preserve the single-owner product model. Registration is disabled after bootstrap.
4. Never invent routes, contracts or design tokens without updating the appropriate specification.
5. Implement every applicable UI state (loading, empty, error, active, partial) and accessibility requirement.
6. Never persist live-only coordinates. Live state is Redis TTL ≤ 90s only.
7. Require explicit authorization for each enrolled tracking device.
8. Never expose credentials, tracking data or sensitive identifiers in logs.
9. Verify every carrier webhook and enforce event idempotency.
10. Keep simulated carrier evidence visibly distinguishable from real provider evidence.
11. Never represent tracking as guaranteed or completely tamper-proof.
12. Execute independent tasks in parallel within approved phase boundaries.
13. Run relevant checks after each implementation milestone.
14. Mark checklist items complete only after verification.
15. Never fabricate test results, deployment status or integration readiness.

## Directory ownership

| Agent | Write ownership |
|---|---|
| Lead | `contracts/`, `docs/`, root lockfiles, `Makefile`, `AGENTS.md`, `CLAUDE.md`, integration merges |
| A1 Design/PWA | `apps/public`, `apps/user`, `apps/admin`, `packages/ui`, `packages/maps`, `packages/config` |
| A2 Core API | `services/core-api`, `internal/auth` |
| A3 Telemetry/Trust | `services/ingest-gateway`, `internal/geospatial`, `internal/confidence`, `internal/privacy` |
| A4 CAMARA | `services/camara-bridge`, `simulators/camara` |
| A5 Native | `apps/mobile/android`, `apps/mobile/ios` |
| A6 Infra/QA | `infrastructure/`, `tests/`, `.github/workflows/`, `scripts/`, `database/` |

Only Lead edits OpenAPI/AsyncAPI, generated SDKs, workspace lockfiles, and `docs/TASKS.md` checkboxes.

## Product non-goals

No public registration, customer management, subscriptions, billing, guest tracking, public location links, or commercial fleet management.
