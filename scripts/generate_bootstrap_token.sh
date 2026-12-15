#!/usr/bin/env bash
# generate_bootstrap_token.sh — one-time owner bootstrap token (local only).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SECRETS_DIR="$ROOT/.secrets"
OUT="$SECRETS_DIR/bootstrap.token"

mkdir -p "$SECRETS_DIR"
chmod 700 "$SECRETS_DIR"

if [[ -f "$OUT" ]]; then
  echo "Token already exists at $OUT"
  echo "Remove it deliberately if you need to regenerate (registration is single-owner)."
  exit 0
fi

TOKEN="$(openssl rand -hex 32)"
umask 077
printf '%s\n' "$TOKEN" > "$OUT"
chmod 600 "$OUT"

echo "Wrote $OUT"
echo "Set GEO_OWNER_BOOTSTRAP_TOKEN=$TOKEN in your .env (do not commit)."
