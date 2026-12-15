.PHONY: bootstrap bootstrap-owner dev migrate simulate soak test e2e security verify fmt lint tidy versions help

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
# Prefer rootless `docker` when the daemon is reachable; fall back to sudo.
DOCKER ?= $(shell if docker info >/dev/null 2>&1; then echo docker; else echo "sudo docker"; fi)
ENV_FILE ?= $(ROOT)/.env
COMPOSE_FILE := infrastructure/docker/docker-compose.yml
COMPOSE_SOAK_FILE := infrastructure/docker/docker-compose.soak.yml
COMPOSE ?= $(DOCKER) compose --env-file $(ENV_FILE) -f $(COMPOSE_FILE)
COMPOSE_SOAK ?= $(COMPOSE) -f $(COMPOSE_SOAK_FILE)
export DOCKER

help:
	@echo "GEO Sentinel targets:"
	@echo "  make bootstrap       Install toolchains deps and validate compose"
	@echo "  make bootstrap-owner Generate one-time owner bootstrap token"
	@echo "  make dev             Start local stack (add --profile tls for nginx)"
	@echo "  make migrate         Apply database migrations"
	@echo "  make soak            Start deps+services (no TLS), migrate, curl healthz, run soak script"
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
	@$(DOCKER) --version || true
	@$(COMPOSE) version || true

bootstrap:
	@echo "==> Checking toolchains"
	@$(GO) version
	@node -v
	@command -v $(PNPM) >/dev/null 2>&1 || npm install -g pnpm@9
	@$(PNPM) -v
	@if [ -f pnpm-lock.yaml ] || [ -f package.json ]; then $(PNPM) install; fi
	@$(GO) mod download || true
	@if command -v docker >/dev/null 2>&1; then $(COMPOSE) -f $(COMPOSE_SOAK_FILE) config -q; else echo "WARN: docker not installed; compose validation skipped"; fi
	@echo "==> Bootstrap complete"

bootstrap-owner:
	@mkdir -p .secrets
	@TOKEN=$$(openssl rand -hex 32); \
	  echo "$$TOKEN" > .secrets/bootstrap.token; \
	  chmod 600 .secrets/bootstrap.token; \
	  echo "Wrote .secrets/bootstrap.token"; \
	  echo "Set GEO_OWNER_BOOTSTRAP_TOKEN=$$TOKEN in your .env"

dev:
	$(COMPOSE) --profile tls up --build

migrate:
	@test -f $(ENV_FILE) || (echo "missing .env — copy .env.example and set secrets" >&2; exit 1)
	@set -a; . $(ENV_FILE); set +a; \
	  $(GO) run ./scripts up

simulate:
	$(COMPOSE_SOAK) up --build camara-simulator device-simulator

# Local HTTP soak without nginx/TLS. Publishes 8080/8081/8082/8090/5432/6379.
soak:
	@test -f $(ENV_FILE) || (echo "missing .env — copy .env.example and set secrets" >&2; exit 1)
	@echo "==> starting postgres + redis"
	@$(COMPOSE_SOAK) up -d postgres redis
	@echo "==> waiting for postgres/redis healthy"
	@set -a; . $(ENV_FILE); set +a; \
	for i in $$(seq 1 60); do \
	  $(COMPOSE_SOAK) exec -T postgres pg_isready -U "$${POSTGRES_USER:-geo}" -d "$${POSTGRES_DB:-geo_sentinel}" >/dev/null 2>&1 \
	    && $(COMPOSE_SOAK) exec -T redis redis-cli ping 2>/dev/null | grep -q PONG \
	    && break; \
	  sleep 1; \
	  if [ $$i -eq 60 ]; then echo "deps not healthy" >&2; exit 1; fi; \
	done
	@echo "==> waiting until geo_sentinel answers a query (PostGIS restarts once during init)"
	@set -a; . $(ENV_FILE); set +a; \
	ok=0; \
	for i in $$(seq 1 90); do \
	  if $(COMPOSE_SOAK) exec -T postgres psql -U "$${POSTGRES_USER:-geo}" -d "$${POSTGRES_DB:-geo_sentinel}" -v ON_ERROR_STOP=1 -c 'SELECT 1' >/dev/null 2>&1; then \
	    ok=$$((ok + 1)); \
	    if [ $$ok -ge 3 ]; then break; fi; \
	  else \
	    ok=0; \
	  fi; \
	  sleep 1; \
	  if [ $$i -eq 90 ]; then echo "postgres not accepting queries" >&2; exit 1; fi; \
	done
	@echo "==> migrate"
	@ok=0; \
	for i in 1 2 3 4 5; do \
	  if $(MAKE) migrate; then ok=1; break; fi; \
	  echo "migrate attempt $$i failed; retrying" >&2; \
	  sleep 2; \
	done; \
	test "$$ok" = 1
	@echo "==> seed dev fixtures"
	@set -a; . $(ENV_FILE); set +a; \
	$(COMPOSE_SOAK) exec -T postgres \
	  psql -U "$${POSTGRES_USER:-geo}" -d "$${POSTGRES_DB:-geo_sentinel}" -v ON_ERROR_STOP=1 \
	  < database/fixtures/seed_dev.sql
	@echo "==> build/start core services + camara simulator"
	@$(COMPOSE_SOAK) up -d --build core-api ingest-gateway camara-bridge camara-simulator
	@echo "==> healthz + API soak"
	@chmod +x scripts/soak.sh
	@GO="$(GO)" ./scripts/soak.sh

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
