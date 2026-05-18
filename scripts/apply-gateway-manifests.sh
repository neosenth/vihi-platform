#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "Usage: $0 <env>"
  echo "Example: $0 dev"
  exit 1
fi

ENV_NAME="$1"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MANIFEST_DIR="$ROOT_DIR/environments/$ENV_NAME/gateway"

"$ROOT_DIR/scripts/require-context.sh" "$ENV_NAME"

if [ ! -d "$MANIFEST_DIR" ]; then
  echo "Gateway manifest directory not found: $MANIFEST_DIR"
  exit 1
fi

kubectl create namespace networking --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl apply -f "$MANIFEST_DIR"

echo "Applied gateway manifests from: $MANIFEST_DIR"
