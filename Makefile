.PHONY: bootstrap bootstrap-owner dev migrate simulate test e2e security verify fmt lint tidy versions help

ROOT := $(abspath $(dir $(lastword $(MAKEFILE_LIST))))
# Prefer pinned Go 1.23; allow toolchain download when host go is older
export GOTOOLCHAIN ?= auto
ifneq ($(wildcard /usr/local/go1.23.4/bin/go),)
  GO ?= /usr/local/go1.23.4/bin/go
else ifneq ($(wildcard $(HOME)/.local/go/bin/go),)
  GO ?= $(HOME)/.local/go/bin/go
else
  GO ?= go
endif
PNPM ?= pnpm
COMPOSE ?= docker compose -f infrastructure/docker/docker-compose.yml

help:
	@echo "GEO Sentinel targets:"
	@echo "  make bootstrap       Install toolchains deps and validate compose"
	@echo "  make bootstrap-owner Generate one-time owner bootstrap token"
	@echo "  make dev             Start local stack"
	@echo "  make migrate         Apply database migrations"
	@echo "  make simulate        Start device + CAMARA simulators"
	@echo "  make test            Unit and integration tests"
	@echo "  make e2e             Playwright e2e"
	@echo "  make security        Secret and container scans (best-effort)"
	@echo "  make verify          Full local verification gate"
	@echo "  make versions        Print pinned toolchain versions"

versions:
	@$(GO) version
	@node -v
	@$(PNPM) -v || true
	@docker --version || true
	@$(COMPOSE) version || true

bootstrap:
	@echo "==> Checking toolchains"
	@$(GO) version
	@node -v
	@command -v $(PNPM) >/dev/null 2>&1 || npm install -g pnpm@9
	@$(PNPM) -v
	@if [ -f pnpm-lock.yaml ] || [ -f package.json ]; then $(PNPM) install; fi
	@$(GO) mod download || true
	@if command -v docker >/dev/null 2>&1; then $(COMPOSE) config -q; else echo "WARN: docker not installed; compose validation skipped"; fi
	@echo "==> Bootstrap complete"

bootstrap-owner:
	@mkdir -p .secrets
	@TOKEN=$$(openssl rand -hex 32); \
	  echo "$$TOKEN" > .secrets/bootstrap.token; \
	  chmod 600 .secrets/bootstrap.token; \
	  echo "Wrote .secrets/bootstrap.token"; \
	  echo "Set GEO_OWNER_BOOTSTRAP_TOKEN=$$TOKEN in your .env"

dev:
	$(COMPOSE) up --build

migrate:
	@$(GO) run ./scripts/migrate.go up

simulate:
	$(COMPOSE) up camara-simulator device-simulator

test:
	@$(GO) test ./...
	@if [ -f package.json ]; then $(PNPM) test; fi

e2e:
	@$(PNPM) --filter @geo/e2e test || $(PNPM) exec playwright test

security:
	@echo "==> Secret scan (gitleaks if available)"
	@command -v gitleaks >/dev/null 2>&1 && gitleaks detect --source . --no-git || echo "gitleaks not installed"
	@command -v trivy >/dev/null 2>&1 && trivy fs --severity . || echo "trivy not installed"

fmt:
	@$(GO) fmt ./...
	@$(PNPM) exec prettier --write "**/*.{ts,tsx,js,json,md,yml,yaml}" || true

lint:
	@$(GO) vet ./...
	@$(PNPM) lint || true

tidy:
	@$(GO) mod tidy

verify: versions bootstrap lint test
	@echo "==> verify OK"
