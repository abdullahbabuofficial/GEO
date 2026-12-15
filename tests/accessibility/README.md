# Accessibility tests

Ownership: **Agent A6 (Infra/QA)**

GEO Sentinel PWAs (public / user / admin) must meet WCAG 2.2 AA for owner-facing flows.

## Scope

- Keyboard-only navigation for setup, login, device enrollment, geofence CRUD, alerts.
- Visible focus, sufficient contrast (see `docs/DESIGN_SYSTEM.md` when published).
- Live region announcements for alert toasts without exposing coordinates in accessible names.
- Map controls must expose names; location values must not leak into aria labels in logs/tests.

## Approach

1. Component-level checks via axe (or `@axe-core/playwright`) once apps exist.
2. Playwright e2e projects already cover viewports `320, 375, 768, 1280, 1920` under `tests/e2e`.
3. Manual pass for passkey / WebAuthn dialogs (OS-owned UI).

## Running (when wired)

```bash
pnpm --filter @geo/e2e test -- --grep @a11y
```

Add `@a11y` tagged specs beside the smoke scaffold as screens land.
