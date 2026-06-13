#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "Usage: $0 <env>"
  echo "Example: $0 prod"
  exit 1
fi

ENV_NAME="$1"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OPS_TOOLS_DIR="$ROOT_DIR/environments/$ENV_NAME/ops-tools"

"$ROOT_DIR/scripts/require-context.sh" "$ENV_NAME"

if [ ! -d "$OPS_TOOLS_DIR" ]; then
  echo "ops-tools manifest directory not found: $OPS_TOOLS_DIR"
  exit 1
fi

kubectl apply -f "$OPS_TOOLS_DIR"
kubectl rollout status deployment/pgadmin -n data --timeout=180s
kubectl rollout status deployment/redis-commander -n cache --timeout=120s
kubectl rollout status deployment/nui -n messaging --timeout=120s

echo "ops-tools manifests applied for environment: $ENV_NAME"
