#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "Usage: $0 <env>"
  echo "Example: $0 prod"
  exit 1
fi

ENV_NAME="$1"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

# shellcheck source=scripts/context-settings.sh
source "$ROOT_DIR/scripts/context-settings.sh"

EXPECTED_CONTEXT="$(context_for_env "$ENV_NAME")"

if ! kubectl config get-contexts "$EXPECTED_CONTEXT" >/dev/null 2>&1; then
  echo "Kubecontext not found: $EXPECTED_CONTEXT"
  echo "Run: make configure-contexts"
  exit 1
fi

kubectl config use-context "$EXPECTED_CONTEXT"
kubectl config current-context
