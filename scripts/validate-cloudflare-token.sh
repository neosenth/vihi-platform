#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "Usage: $0 <env>"
  echo "Example: $0 prod"
  exit 1
fi

ENV_NAME="$1"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENV_DIR="$ROOT_DIR/environments/$ENV_NAME"
SECRET_FILE="$ENV_DIR/secrets/platform-secrets.enc.yaml"

if ! command -v sops >/dev/null 2>&1; then
  echo "sops not found in PATH."
  exit 1
fi

if ! command -v curl >/dev/null 2>&1; then
  echo "curl not found in PATH."
  exit 1
fi

if [ ! -f "$SECRET_FILE" ]; then
  echo "Secret file not found: $SECRET_FILE"
  exit 1
fi

TOKEN="$(
  sops -d "$SECRET_FILE" 2>/dev/null | awk '
  /^kind: Secret$/ {in_secret=1; name=""; token=""; in_sd=0; found=0; next}
  in_secret && /^[[:space:]]*name:[[:space:]]*/ && name=="" {name=$2}
  in_secret && /^stringData:[[:space:]]*$/ {in_sd=1; next}
  in_secret && in_sd && /^[[:space:]]*cloudflare_api_token:[[:space:]]*/ {
    token=$0
    sub(/^[[:space:]]*cloudflare_api_token:[[:space:]]*/, "", token)
    gsub(/^[\"\047]|[\"\047]$/, "", token)
  }
  /^---$/ {
    if (in_secret && name=="cloudflare-api-token" && token!="") {print token; found=1; exit}
    in_secret=0; name=""; token=""; in_sd=0
  }
  END {
    if (!found && in_secret && name=="cloudflare-api-token" && token!="") print token
  }' | tr -d '\r\n'
)"

if [ -z "$TOKEN" ]; then
  echo "cloudflare_api_token not found in $SECRET_FILE"
  exit 1
fi

STATUS="$(
  curl -sS -o /tmp/vihi-cloudflare-token-verify.json -w '%{http_code}' \
    -H "Authorization: Bearer $TOKEN" \
    -H "Content-Type: application/json" \
    https://api.cloudflare.com/client/v4/user/tokens/verify
)"

if [ "$STATUS" != "200" ]; then
  echo "Cloudflare token verification failed with HTTP $STATUS"
  sed -n '1,20p' /tmp/vihi-cloudflare-token-verify.json
  exit 1
fi

if ! grep -q '"success"[[:space:]]*:[[:space:]]*true' /tmp/vihi-cloudflare-token-verify.json; then
  echo "Cloudflare token verification returned unsuccessful response"
  sed -n '1,20p' /tmp/vihi-cloudflare-token-verify.json
  exit 1
fi

rm -f /tmp/vihi-cloudflare-token-verify.json
echo "Cloudflare token verified for ENV=$ENV_NAME"
