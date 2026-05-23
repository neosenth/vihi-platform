#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "Usage: $0 <env>"
  echo "Example: $0 prod"
  exit 1
fi

ENV_NAME="$1"
"$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/require-context.sh" "$ENV_NAME"

echo "Verifying core platform namespaces for env: $ENV_NAME"

kubectl get ns cert-manager networking gateway-system cnpg-system data cache messaging observability flux-system netbird-system
kubectl get pods -n cert-manager
kubectl get pods -n networking
kubectl get pods -n gateway-system
kubectl get pods -n cnpg-system
kubectl get pods -n data
kubectl get pods -n cache
kubectl get pods -n messaging
kubectl get pods -n observability
kubectl get pods -n flux-system
kubectl get pods -n netbird-system

echo "Checking stateful workloads..."
kubectl get sts -n data
kubectl get clusters.postgresql.cnpg.io -n data || true
kubectl get scheduledbackups.postgresql.cnpg.io -n data || true
kubectl get objectstores.barmancloud.cnpg.io -n data || true
kubectl get sts -n cache
kubectl get sts -n messaging
kubectl get pvc -n data
kubectl get pvc -n cache
kubectl get pvc -n messaging
kubectl get svc -n netbird-system
