#!/usr/bin/env bash

# Shared kubecontext names used by platform-ops safety guards.

DEV_CONTEXT_NAME="${DEV_CONTEXT_NAME:-vihi-dev-k3s}"
PROD_CONTEXT_NAME="${PROD_CONTEXT_NAME:-vihi-prod-gke}"

context_for_env() {
  case "${1:-}" in
    dev)
      printf '%s\n' "$DEV_CONTEXT_NAME"
      ;;
    prod)
      printf '%s\n' "$PROD_CONTEXT_NAME"
      ;;
    *)
      echo "Unsupported env: ${1:-<empty>}" >&2
      echo "Supported envs: dev, prod" >&2
      return 1
      ;;
  esac
}
