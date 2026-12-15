# Accessibility tests

Playwright + axe-core smoke lives in `tests/e2e/specs/axe-smoke.spec.ts`.

```bash
cd tests/e2e && pnpm install
GEO_E2E_LIVE=1 GEO_USER_URL=http://127.0.0.1:5174 pnpm exec playwright test specs/axe-smoke.spec.ts
```
