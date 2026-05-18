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
CURRENT_CONTEXT="$(kubectl config current-context 2>/dev/null || true)"

if [ "$CURRENT_CONTEXT" != "$EXPECTED_CONTEXT" ]; then
  echo "Refusing to operate on ENV=$ENV_NAME with current kubecontext: ${CURRENT_CONTEXT:-<none>}"
  echo "Expected kubecontext: $EXPECTED_CONTEXT"
  echo "Run one of:"
  echo "  make configure-contexts"
  echo "  make context-$ENV_NAME"
  exit 1
fi

echo "Kubecontext OK for ENV=$ENV_NAME: $CURRENT_CONTEXT"
