#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "Usage: $0 <env>"
  echo "Example: $0 prod"
  exit 1
fi

ENV_NAME="$1"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
NETBIRD_DIR="$ROOT_DIR/environments/$ENV_NAME/netbird"

"$ROOT_DIR/scripts/require-context.sh" "$ENV_NAME"

if [ ! -d "$NETBIRD_DIR" ]; then
  echo "NetBird manifest directory not found: $NETBIRD_DIR"
  exit 1
fi

kubectl apply -f "$NETBIRD_DIR"
kubectl rollout status deployment/netbird-dns -n netbird-system --timeout=120s
kubectl rollout status deployment/netbird-router -n netbird-system --timeout=180s

echo "NetBird manifests applied for environment: $ENV_NAME"
