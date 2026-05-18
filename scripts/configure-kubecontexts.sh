#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WORKSPACE_DIR="$(cd "$ROOT_DIR/.." && pwd)"

# shellcheck source=scripts/context-settings.sh
source "$ROOT_DIR/scripts/context-settings.sh"

DEV_KUBECONFIG="${DEV_KUBECONFIG:-$WORKSPACE_DIR/A-vihi-infra/infra/terraform/envs/dev/kubeconfig.yaml}"
PROD_KUBECONFIG="${PROD_KUBECONFIG:-$WORKSPACE_DIR/A-vihi-infra/infra/terraform/envs/prod/kubeconfig.yaml}"
TARGET_KUBECONFIG="${KUBECONFIG:-$HOME/.kube/config}"

merge_context() {
  local env_name="$1"
  local source_kubeconfig="$2"
  local target_context="$3"

  if [ ! -f "$source_kubeconfig" ]; then
    echo "Missing $env_name kubeconfig: $source_kubeconfig"
    return 1
  fi

  local source_context
  source_context="$(KUBECONFIG="$source_kubeconfig" kubectl config current-context)"

  local tmp
  tmp="$(mktemp)"
  KUBECONFIG="$TARGET_KUBECONFIG:$source_kubeconfig" kubectl config view --flatten > "$tmp"
  mkdir -p "$(dirname "$TARGET_KUBECONFIG")"
  cp "$tmp" "$TARGET_KUBECONFIG"
  rm -f "$tmp"

  if [ "$source_context" != "$target_context" ]; then
    if KUBECONFIG="$TARGET_KUBECONFIG" kubectl config get-contexts "$source_context" >/dev/null 2>&1; then
      KUBECONFIG="$TARGET_KUBECONFIG" kubectl config rename-context "$source_context" "$target_context" >/dev/null
    fi
  fi

  if KUBECONFIG="$TARGET_KUBECONFIG" kubectl config get-contexts "$target_context" >/dev/null 2>&1; then
    echo "Configured $env_name context: $target_context"
  else
    echo "Failed to configure $env_name context: $target_context"
    return 1
  fi
}

merge_context dev "$DEV_KUBECONFIG" "$DEV_CONTEXT_NAME"
merge_context prod "$PROD_KUBECONFIG" "$PROD_CONTEXT_NAME"

echo "Kubeconfig updated: $TARGET_KUBECONFIG"
echo "Switch with:"
echo "  make context-dev"
echo "  make context-prod"
