# ADR-004 — pnpm + Go monorepo layout

## Status

Accepted

## Context

GEO Sentinel spans React apps, shared UI/maps packages, three Go services, shared internal libraries, contracts, infra, and tests. Multi-repo would slow agents and drift contracts. A single module boundary must still preserve clear ownership.

## Decision

- Use a **single repository** with:
  - **pnpm workspaces** for `apps/*`, `packages/*`, `tests/*`
  - **One Go module** (`github.com/abdullahbabuofficial/GEO`) for `services/*`, `internal/*`, `scripts/`, simulators as needed
- Keep **contracts** (`contracts/openapi`, `asyncapi`, `schemas`) as the source of truth; generate `packages/api-client`.
- Enforce **directory ownership** in `AGENTS.md` (Lead owns contracts/docs/lockfiles).
- Root `Makefile` orchestrates bootstrap, migrate, dev, test, verify.

## Consequences

- Agents must respect ownership to avoid merge thrash.
- CI can run targeted filters (`pnpm --filter`) and `go test ./...`.
- Lockfiles (`pnpm-lock.yaml`, `go.sum`) are Lead-controlled integration artifacts.
- Large clones; mitigate with clear package boundaries.

## Alternatives considered

| Alternative | Why rejected |
|---|---|
| Polyrepo per service | Contract drift; harder agent coordination |
| npm/yarn workspaces | pnpm chosen for disk efficiency and strictness |
| Separate Go modules per service | Harder shared `internal/` packages |

## References

- `AGENTS.md` directory ownership
- `package.json`, `pnpm-workspace.yaml`, `go.mod`
