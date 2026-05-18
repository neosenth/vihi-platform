#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "Usage: $0 <env>"
  echo "Example: $0 prod"
  exit 1
fi

ENV_NAME="$1"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SECRETS_DIR="$ROOT_DIR/environments/$ENV_NAME/secrets"

"$ROOT_DIR/scripts/require-context.sh" "$ENV_NAME"

if ! command -v sops >/dev/null 2>&1; then
  echo "sops not found in PATH."
  exit 1
fi

if [ ! -d "$SECRETS_DIR" ]; then
  echo "Secrets directory not found: $SECRETS_DIR"
  exit 1
fi

"$ROOT_DIR/scripts/ensure-namespaces.sh"

shopt -s nullglob
FILES=("$SECRETS_DIR"/*.enc.yaml)
shopt -u nullglob

if [ "${#FILES[@]}" -eq 0 ]; then
  echo "No encrypted secret files found in: $SECRETS_DIR"
  exit 1
fi

for secret_file in "${FILES[@]}"; do
  echo "Applying secrets from: $secret_file"
  sops -d "$secret_file" | kubectl apply -f -
done

echo "Secrets applied successfully."
