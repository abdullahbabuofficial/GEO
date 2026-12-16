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
TMP_DIR="$(mktemp -d)"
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
trap 'rm -rf "$TMP_DIR"' EXIT

if [[ -f .env ]]; then
  set -a
  # shellcheck disable=SC1091
  source .env
  set +a
fi

REDIS_PASS="${REDIS_PASSWORD:-geo_dev_redis_change_me}"

redis_cli() {
  if command -v redis-cli >/dev/null 2>&1; then
    REDISCLI_AUTH="$REDIS_PASS" redis-cli --no-auth-warning -h 127.0.0.1 -p 6379 "$@"
  else
    "${COMPOSE[@]}" exec -T -e REDISCLI_AUTH="$REDIS_PASS" redis redis-cli --no-auth-warning "$@"
  fi
}

wait_http() {
  local url="$1" attempts="${2:-60}"
  local i code
  for ((i = 1; i <= attempts; i++)); do
    code="$(curl -fsS -o "$TMP_DIR/health.out" -w '%{http_code}' "$url" 2>/dev/null || true)"
    if [[ "$code" == "200" ]]; then
      return 0
    fi
    sleep 1
  done
  echo "timeout waiting for $url (last HTTP ${code:-none})" >&2
  cat "$TMP_DIR/health.out" 2>/dev/null || true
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

echo "==> readyz"
for url in \
  "$CORE_URL/readyz" \
  "$INGEST_URL/readyz" \
  "$BRIDGE_URL/readyz"
do
  wait_http "$url" 60
  echo "OK   $url"
done

echo "==> metrics"
for url in \
  "$CORE_URL/metrics" \
  "$INGEST_URL/metrics" \
  "$BRIDGE_URL/metrics"
do
  code="$(curl -sS -o "$TMP_DIR/metrics.out" -w '%{http_code}' "$url")"
  if [[ "$code" != "200" ]]; then
    echo "FAIL: expected 200 for $url, got HTTP $code" >&2
    head -n 20 "$TMP_DIR/metrics.out" 2>/dev/null || true
    exit 1
  fi
  echo "OK   $url"
done

echo "==> auth/me"
me_code="$(curl -sS -o "$TMP_DIR/auth-me.json" -w '%{http_code}' "$CORE_URL/api/v1/auth/me")"
if [[ "$me_code" != "200" ]]; then
  echo "FAIL: expected 200 for $CORE_URL/api/v1/auth/me, got HTTP $me_code" >&2
  cat "$TMP_DIR/auth-me.json" 2>/dev/null || true
  exit 1
fi
python3 - "$TMP_DIR/auth-me.json" <<'PY'
import json, sys
with open(sys.argv[1], "r", encoding="utf-8") as fh:
    data = json.load(fh)
if not isinstance(data, dict) or "setup_required" not in data:
    raise SystemExit("unexpected /api/v1/auth/me payload: missing setup_required")
print(f"OK   /api/v1/auth/me setup_required={data.get('setup_required')} authenticated={data.get('authenticated')}")
PY

DEVICE_ID="${SOAK_DEVICE_ID:-soak-device}"

echo "==> unauthenticated recording control rejected (401)"
rec_code="$(curl -sS -o "$TMP_DIR/recording.json" -w '%{http_code}' -X POST \
  -H "Content-Type: application/json" \
  -d '{}' \
  "$INGEST_URL/v1/devices/${DEVICE_ID}/recording/start")"
if [[ "$rec_code" != "401" ]]; then
  echo "FAIL: expected 401 for unauthenticated POST /v1/devices/${DEVICE_ID}/recording/start, got HTTP $rec_code" >&2
  cat "$TMP_DIR/recording.json" 2>/dev/null || true
  exit 1
fi
echo "OK   POST $INGEST_URL/v1/devices/${DEVICE_ID}/recording/start -> 401"

echo "==> simulate CAMARA device location"
curl -fsS -H "Content-Type: application/json" \
  -d '{"phoneNumber":"+15555550100","latitude":37.7749,"longitude":-122.4194}' \
  "$SIM_URL/simulate/device-location" >"$TMP_DIR/sim.json"
echo "OK   simulator path"

echo "==> WebAuthn bootstrap or login, consent, enroll"
SOAK_STATE_FILE="${SOAK_STATE_FILE:-$ROOT/.soak/state.json}"
export SOAK_STATE_FILE
ATTEST="$TMP_DIR/soakattest"
go build -o "$ATTEST" ./scripts/soakattest
"$ATTEST" session
"$ATTEST" geofence

echo "==> ingest live point"
ACK="$("$ATTEST" ingest)"
echo "$ACK"
python3 -c '
import json, sys
ack = json.loads(sys.argv[1])
if ack.get("ok") is not True or ack.get("mode") != "volatile":
    raise SystemExit("FAIL: expected ingest ack ok=true mode=volatile, got %s" % ack)
print("OK   ingest ack ok=true mode=volatile")
' "$ACK"

if [[ "$(redis_cli PING | tr -d '[:space:]')" != "PONG" ]]; then
  echo "FAIL: authenticated Redis PING failed" >&2
  exit 1
fi
DEVICE_ID="$(python3 -c 'import json,os; print(json.load(open(os.environ["SOAK_STATE_FILE"]))["device_id"])')"
KEY="live:device:${DEVICE_ID}"
TTL_NOW="$(redis_cli TTL "$KEY" | tr -d '[:space:]')"
MAX_TTL="${LIVE_LOCATION_TTL_SECONDS:-90}"
echo "redis $KEY ttl=$TTL_NOW cap=$MAX_TTL"
python3 -c '
import os, sys
ttl = int(sys.argv[1])
cap = int(sys.argv[2])
if ttl <= 0:
    raise SystemExit("FAIL: live key missing or expired (ttl=%s)" % ttl)
if ttl > cap or ttl > 90:
    raise SystemExit("FAIL: live TTL %s exceeds cap %s or 90s" % (ttl, cap))
print("OK   live TTL %s is > 0 and <= %s and <= 90" % (ttl, cap))
' "$TTL_NOW" "$MAX_TTL"

echo "==> camara-bridge simulated evidence label"
ADMIN_TOKEN="${GEO_ADMIN_TOKEN:-soak-admin-token}"
if [[ -z "$ADMIN_TOKEN" ]]; then
  echo "FAIL: GEO_ADMIN_TOKEN is empty" >&2
  exit 1
fi
admin_code="$(curl -sS -o "$TMP_DIR/admin-status.json" -w '%{http_code}' \
  -H "X-Geo-Admin-Token: $ADMIN_TOKEN" \
  "$BRIDGE_URL/admin/status")"
if [[ "$admin_code" != "200" ]]; then
  echo "FAIL: expected 200 from $BRIDGE_URL/admin/status, got HTTP $admin_code" >&2
  cat "$TMP_DIR/admin-status.json" >&2 || true
  exit 1
fi
python3 - "$TMP_DIR/admin-status.json" <<'PY'
import json, sys
with open(sys.argv[1], encoding="utf-8") as fh:
    data = json.load(fh)
label = data.get("evidenceLabel")
if label != "simulated":
    raise SystemExit(f"FAIL: evidenceLabel={label!r}, expected 'simulated'")
print("OK   evidenceLabel=simulated")
PY

echo "==> soak OK"
