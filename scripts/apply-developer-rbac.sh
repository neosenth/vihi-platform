#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "Usage: $0 <env>"
  echo "Example: $0 dev"
  exit 1
fi

ENV_NAME="$1"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
MANIFEST_DIR="$ROOT_DIR/environments/$ENV_NAME/developer-rbac"

"$ROOT_DIR/scripts/require-context.sh" "$ENV_NAME"

if [ ! -d "$MANIFEST_DIR" ]; then
  echo "Developer RBAC manifest directory not found: $MANIFEST_DIR"
  exit 1
fi

# Apply namespace first so ambassador exists before SA, Role, and bindings
kubectl apply -f "$MANIFEST_DIR/namespace.yaml"
# Apply remaining manifests (order matters: SA and Role before bindings)
kubectl apply -f "$MANIFEST_DIR/service-account.yaml"
kubectl apply -f "$MANIFEST_DIR/cluster-role.yaml"
kubectl apply -f "$MANIFEST_DIR/traffic-manager-connect-role.yaml"
kubectl apply -f "$MANIFEST_DIR/bindings.yaml"

echo "Applied developer RBAC manifests from: $MANIFEST_DIR"
