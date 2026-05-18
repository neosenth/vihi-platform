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
BOOTSTRAP_DIR="$ENV_DIR/flux-bootstrap"
BOOTSTRAP_SECRETS="$ENV_DIR/secrets/flux-bootstrap.enc.yaml"

"$ROOT_DIR/scripts/require-context.sh" "$ENV_NAME"

if ! command -v sops >/dev/null 2>&1; then
  echo "sops not found in PATH."
  exit 1
fi

if [ ! -f "$BOOTSTRAP_SECRETS" ]; then
  echo "Missing Flux bootstrap secrets: $BOOTSTRAP_SECRETS"
  exit 1
fi

if [ ! -d "$BOOTSTRAP_DIR" ]; then
  echo "Missing Flux bootstrap manifests: $BOOTSTRAP_DIR"
  exit 1
fi

kubectl create namespace flux-system --dry-run=client -o yaml | kubectl apply -f - >/dev/null

echo "Applying Flux bootstrap secrets..."
sops -d "$BOOTSTRAP_SECRETS" | kubectl apply -f -

echo "Applying Flux GitRepository and root Kustomization..."
kubectl apply -f "$BOOTSTRAP_DIR"

echo "Flux bootstrap applied for ENV=$ENV_NAME."
