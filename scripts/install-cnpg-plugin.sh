#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 1 ]; then
  echo "Usage: $0 <plugin-version>"
  echo "Example: $0 v0.11.0"
  exit 1
fi

PLUGIN_VERSION="$1"
MANIFEST_URL="https://github.com/cloudnative-pg/plugin-barman-cloud/releases/download/${PLUGIN_VERSION}/manifest.yaml"

echo "Installing/updating CNPG Barman Cloud plugin from ${MANIFEST_URL}"
kubectl apply -f "${MANIFEST_URL}"
