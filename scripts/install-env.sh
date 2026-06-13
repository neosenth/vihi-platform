#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "Usage: $0 <env>"
  echo "Example: $0 prod"
  exit 1
fi

ENV_NAME="$1"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

"$ROOT_DIR/scripts/require-context.sh" "$ENV_NAME"
"$ROOT_DIR/scripts/helm-repos.sh"
"$ROOT_DIR/scripts/apply-secrets.sh" "$ENV_NAME"

if [ "$ENV_NAME" = "prod" ]; then
  "$ROOT_DIR/scripts/parity-preflight.sh"
fi

for component in cert-manager external-dns envoy-gateway netbird postgres valkey nats victoria-metrics loki alloy flux ops-tools; do
  "$ROOT_DIR/scripts/upgrade-component.sh" "$ENV_NAME" "$component"
done

echo "Completed install sequence for environment: $ENV_NAME"
