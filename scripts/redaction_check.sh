#!/usr/bin/env bash
# redaction_check.sh — fail if sample logs contain lat/lon or coordinate patterns.
# Usage:
#   scripts/redaction_check.sh [logfile ...]
#   cat app.log | scripts/redaction_check.sh -
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# Patterns that must never appear in logs/traces for GEO Sentinel.
# Covers lat/lon JSON keys, decimal degree pairs, and geo query params.
PATTERNS=(
  '"(lat|latitude|lon|lng|longitude)"[[:space:]]*:[[:space:]]*-?[0-9]+(\.[0-9]+)?'
  'lat=[-0-9.]+'
  'lon=[-0-9.]+'
  'lng=[-0-9.]+'
  'latitude=[-0-9.]+'
  'longitude=[-0-9.]+'
  '\[[[:space:]]*-?[0-9]{1,3}\.[0-9]+[[:space:]]*,[[:space:]]*-?[0-9]{1,3}\.[0-9]+[[:space:]]*\]'
)

inputs=("$@")
if [[ ${#inputs[@]} -eq 0 ]]; then
  # Default sample: bundled fixture that must stay clean + any *.log under logs/
  sample="$ROOT/tests/fixtures/sample_redacted.jsonl"
  if [[ -f "$sample" ]]; then
    inputs+=("$sample")
  fi
  if [[ -d "$ROOT/logs" ]]; then
    while IFS= read -r -d '' f; do
      inputs+=("$f")
    done < <(find "$ROOT/logs" -type f -name '*.log' -print0 2>/dev/null || true)
  fi
fi

if [[ ${#inputs[@]} -eq 0 ]]; then
  echo "redaction_check: no inputs; writing and checking sample fixture"
  mkdir -p "$ROOT/tests/fixtures"
  cat > "$ROOT/tests/fixtures/sample_redacted.jsonl" <<'EOF'
{"level":"info","msg":"live location updated","device_id":"dev-1","ttl_seconds":90}
{"level":"info","msg":"geofence evaluated","geofence_id":"gf-1","result":"inside"}
{"level":"warn","msg":"ingest rejected","reason":"invalid signature"}
EOF
  inputs+=("$ROOT/tests/fixtures/sample_redacted.jsonl")
fi

violations=0
for src in "${inputs[@]}"; do
  if [[ "$src" == "-" ]]; then
    content="$(cat)"
    label="stdin"
  else
    content="$(cat "$src")"
    label="$src"
  fi
  for pat in "${PATTERNS[@]}"; do
    if echo "$content" | grep -Eiq "$pat"; then
      echo "FAIL: $label matches lat/lon pattern: /$pat/"
      echo "$content" | grep -Ei "$pat" | head -n 5
      violations=$((violations + 1))
    fi
  done
done

if [[ $violations -gt 0 ]]; then
  echo "redaction_check: FAILED ($violations pattern hits)"
  exit 1
fi
echo "redaction_check: PASSED (${#inputs[@]} file(s))"
