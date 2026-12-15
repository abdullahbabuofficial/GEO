# .github/workflows/

Ownership: **Agent A6 (Infra/QA)**

`ci.yml` runs lint/test Go, optional typecheck, OpenAPI validation (graceful skip), migration against PostGIS, Playwright scaffold check, and best-effort gitleaks/trivy.
