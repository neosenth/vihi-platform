#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "Usage: $0 <env>"
  echo "Example: $0 dev"
  exit 1
fi

ENV_NAME="$1"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MANIFEST_DIR="$ROOT_DIR/environments/$ENV_NAME/cnpg"

"$ROOT_DIR/scripts/require-context.sh" "$ENV_NAME"

if [ ! -d "$MANIFEST_DIR" ]; then
  echo "CNPG manifest directory not found: $MANIFEST_DIR"
  exit 1
fi

echo "Applying CNPG manifests from: $MANIFEST_DIR"
kubectl apply -f "$MANIFEST_DIR"
