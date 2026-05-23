#!/usr/bin/env bash
set -euo pipefail

# Core namespaces required by platform secrets and CNPG resources.
NAMESPACES=(
  data
  cache
  messaging
  networking
  cnpg-system
  observability
  cert-manager
  gateway-system
  flux-system
  netbird-system
)

for ns in "${NAMESPACES[@]}"; do
  kubectl create namespace "$ns" --dry-run=client -o yaml | kubectl apply -f - >/dev/null
done

echo "Ensured namespaces: ${NAMESPACES[*]}"
