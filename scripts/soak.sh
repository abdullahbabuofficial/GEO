#!/usr/bin/env bash
# soak.sh — minimal local compose soak for GEO Sentinel.
# Assumes `make soak` already started deps + services (or equivalent stack is up).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

CORE_URL="${CORE_URL:-http://127.0.0.1:8080}"
INGEST_URL="${INGEST_URL:-http://127.0.0.1:8081}"
BRIDGE_URL="${BRIDGE_URL:-http://127.0.0.1:8082}"
SIM_URL="${SIM_URL:-http://127.0.0.1:8090}"
COOKIE_JAR="$(mktemp)"
DOCKER_BIN="${DOCKER:-}"
if [[ -z "$DOCKER_BIN" ]]; then
  if docker info >/dev/null 2>&1; then
    DOCKER_BIN=docker
  else
    DOCKER_BIN="sudo docker"
  fi
fi
# shellcheck disable=SC2206
COMPOSE=($DOCKER_BIN compose --env-file .env
  -f infrastructure/docker/docker-compose.yml
  -f infrastructure/docker/docker-compose.soak.yml)
trap 'rm -f "$COOKIE_JAR"' EXIT

if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

BOOTSTRAP_TOKEN="${GEO_OWNER_BOOTSTRAP_TOKEN:-}"
if [[ -z "$BOOTSTRAP_TOKEN" && -f .secrets/bootstrap.token ]]; then
  BOOTSTRAP_TOKEN="$(tr -d '[:space:]' < .secrets/bootstrap.token)"
fi
if [[ -z "$BOOTSTRAP_TOKEN" ]]; then
  echo "GEO_OWNER_BOOTSTRAP_TOKEN missing (set in .env or .secrets/bootstrap.token)" >&2
  exit 1
fi

redis_cli() {
  if command -v redis-cli >/dev/null 2>&1; then
    redis-cli -h 127.0.0.1 -p 6379 "$@"
  else
    "${COMPOSE[@]}" exec -T redis redis-cli "$@"
  fi
}

wait_http() {
  local url="$1" attempts="${2:-60}"
  local i code
  for ((i = 1; i <= attempts; i++)); do
    code="$(curl -fsS -o /tmp/geo-soak-health.json -w '%{http_code}' "$url" 2>/dev/null || true)"
    if [[ "$code" == "200" ]]; then
      return 0
    fi
    sleep 1
  done
  echo "timeout waiting for $url (last HTTP ${code:-none})" >&2
  cat /tmp/geo-soak-health.json 2>/dev/null || true
  return 1
}

echo "==> healthz"
for url in \
  "$CORE_URL/healthz" \
  "$INGEST_URL/healthz" \
  "$BRIDGE_URL/healthz" \
  "$SIM_URL/healthz"
do
  wait_http "$url" 90
  echo "OK   $url"
done

echo "==> bootstrap owner (if needed)"
me="$(curl -fsS "$CORE_URL/api/v1/auth/me")"
setup_required="$(python3 -c 'import json,sys; print(str(json.load(sys.stdin).get("setup_required", True)).lower())' <<<"$me")"
if [[ "$setup_required" == "true" ]]; then
  # Origin must be on GEO_RP_ORIGINS. Prefer the soak host, then the first allow-list entry.
  SOAK_ORIGIN="${SOAK_WEBAUTHN_ORIGIN:-http://127.0.0.1:8080}"
  if [[ -n "${GEO_RP_ORIGINS:-}" && ",${GEO_RP_ORIGINS}," != *",${SOAK_ORIGIN},"* ]]; then
    SOAK_ORIGIN="${GEO_RP_ORIGINS%%,*}"
  fi
  GO_BIN="${GO:-go}"
  "$GO_BIN" run ./scripts/soakattest \
    -base "$CORE_URL" \
    -token "$BOOTSTRAP_TOKEN" \
    -origin "$SOAK_ORIGIN" \
    -rpid "${GEO_RP_ID:-localhost}" \
    -cookie-jar "$COOKIE_JAR"
else
  echo "setup already completed — skipping bootstrap (enroll needs a fresh session cookie)"
fi

DEVICE_ID="soak-device"
echo "==> enroll device"
if grep -q 'geo_session' "$COOKIE_JAR" 2>/dev/null; then
  enroll="$(curl -fsS -c "$COOKIE_JAR" -b "$COOKIE_JAR" \
    -H "Content-Type: application/json" \
    -d '{"label":"Soak Phone","platform":"android"}' \
    "$CORE_URL/api/v1/devices/enroll/start")"
  DEVICE_ID="$(python3 -c 'import json,sys; print(json.load(sys.stdin)["device_id"])' <<<"$enroll")"
  TOKEN="$(python3 -c 'import json,sys; print(json.load(sys.stdin)["enrollment_token"])' <<<"$enroll")"
  curl -fsS -H "Content-Type: application/json" \
    -d "{\"enrollment_token\":\"$TOKEN\",\"device_public_key\":\"c29hay1wdWIta2V5\"}" \
    "$CORE_URL/api/v1/devices/enroll/confirm" >/tmp/geo-soak-enroll.json
  echo "enrolled device_id=$DEVICE_ID"
else
  echo "WARN: no session cookie; using DEVICE_ID=$DEVICE_ID for Redis check only"
fi

echo "==> simulate CAMARA device location"
curl -fsS -H "Content-Type: application/json" \
  -d '{"phoneNumber":"+15555550100","latitude":37.7749,"longitude":-122.4194}' \
  "$SIM_URL/simulate/device-location" >/tmp/geo-soak-sim.json
echo "simulator path OK"

echo "==> Redis live key TTL expiry"
TTL_SEC="${SOAK_REDIS_TTL_SECONDS:-3}"
KEY="live:device:${DEVICE_ID}"
redis_cli SET "$KEY" "{\"device_id\":\"$DEVICE_ID\",\"lat\":37.77,\"lon\":-122.42,\"updated_at\":\"soak\"}" EX "$TTL_SEC" >/dev/null
EXISTS_BEFORE="$(redis_cli EXISTS "$KEY" | tr -d '[:space:]')"
TTL_BEFORE="$(redis_cli TTL "$KEY" | tr -d '[:space:]')"
echo "redis $KEY exists=$EXISTS_BEFORE ttl=$TTL_BEFORE"
if [[ "$EXISTS_BEFORE" != "1" ]]; then
  echo "FAIL: expected redis key after SET" >&2
  exit 1
fi
sleep $((TTL_SEC + 2))
EXISTS_AFTER="$(redis_cli EXISTS "$KEY" | tr -d '[:space:]')"
echo "redis $KEY exists_after=$EXISTS_AFTER"
if [[ "$EXISTS_AFTER" != "0" ]]; then
  echo "FAIL: expected redis key to expire" >&2
  exit 1
fi

echo "==> soak OK"
