#!/usr/bin/env bash
# bootstrap_check.sh — validate toolchain and compose for GEO Sentinel.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

fail=0
warn() { echo "WARN: $*"; }
die()  { echo "FAIL: $*"; fail=1; }
ok()   { echo "OK:   $*"; }

echo "==> GEO Sentinel bootstrap check"

if command -v go >/dev/null 2>&1; then
  ok "go $(go version | awk '{print $3}')"
else
  die "go not found"
fi

if command -v node >/dev/null 2>&1; then
  ok "node $(node -v)"
else
  die "node not found"
fi

if command -v pnpm >/dev/null 2>&1; then
  ok "pnpm $(pnpm -v)"
else
  warn "pnpm not found (install with: npm i -g pnpm@9)"
fi

if [[ -f go.mod ]]; then
  ok "go.mod present"
else
  die "go.mod missing"
fi

if [[ -d database/migrations ]]; then
  count="$(find database/migrations -name '*.sql' | wc -l | tr -d ' ')"
  ok "migrations: $count sql files"
else
  die "database/migrations missing"
fi

if command -v docker >/dev/null 2>&1; then
  if docker compose -f infrastructure/docker/docker-compose.yml config -q; then
    ok "docker compose config valid"
  else
    die "docker compose config invalid"
  fi
else
  warn "docker not installed; compose validation skipped"
fi

if [[ ! -f infrastructure/nginx/tls/fullchain.pem ]]; then
  warn "TLS certs missing — run scripts/generate_dev_certs.sh for local HTTPS"
fi

if [[ ! -f .env ]]; then
  warn ".env missing — copy .env.example before make dev"
fi

if [[ $fail -ne 0 ]]; then
  echo "==> bootstrap check FAILED"
  exit 1
fi
echo "==> bootstrap check PASSED"
