#!/usr/bin/env bash
# generate_dev_certs.sh — self-signed TLS for local nginx (never use in prod).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TLS_DIR="$ROOT/infrastructure/nginx/tls"
mkdir -p "$TLS_DIR"

if [[ -f "$TLS_DIR/fullchain.pem" && -f "$TLS_DIR/privkey.pem" ]]; then
  echo "Dev certs already present in $TLS_DIR"
  exit 0
fi

openssl req -x509 -nodes -newkey rsa:2048 -days 825 \
  -keyout "$TLS_DIR/privkey.pem" \
  -out "$TLS_DIR/fullchain.pem" \
  -subj "/CN=localhost" \
  -addext "subjectAltName=DNS:localhost,IP:127.0.0.1"

chmod 600 "$TLS_DIR/privkey.pem"
echo "Wrote $TLS_DIR/fullchain.pem and privkey.pem"
