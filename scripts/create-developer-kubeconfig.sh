#!/usr/bin/env bash
set -euo pipefail

# Creates developer-kubeconfig.yaml from current kubectl context + developer SA token.
# Run from a context with cluster admin access.
# Usage: create-developer-kubeconfig.sh [output_file] [duration]
#   output_file: default developer-kubeconfig.yaml
#   duration: default 8h (e.g. 24h, 8760h)

OUTPUT="${1:-developer-kubeconfig.yaml}"
DURATION="${2:-8h}"

# Ensure we have a valid context
CURRENT_CTX=$(kubectl config current-context 2>/dev/null) || {
  echo "Error: No kubectl context set. Run 'kubectl config use-context <context>' first."
  exit 1
}

# Extract cluster config from current context (--raw required to get actual cert data, not redacted)
CONFIG_JSON=$(kubectl config view --minify --raw -o json)
CLUSTER_NAME=$(echo "$CONFIG_JSON" | jq -r '.contexts[0].context.cluster')
SERVER=$(echo "$CONFIG_JSON" | jq -r '.clusters[0].cluster.server')
CA_DATA=$(echo "$CONFIG_JSON" | jq -r '.clusters[0].cluster["certificate-authority-data"] // empty')
CA_FILE=$(echo "$CONFIG_JSON" | jq -r '.clusters[0].cluster["certificate-authority"] // empty')

if [ -z "$SERVER" ] || [ "$SERVER" = "null" ]; then
  echo "Error: Could not extract cluster server from current context."
  exit 1
fi

# Get CA cert (either from data or file)
if [ -n "$CA_DATA" ] && [ "$CA_DATA" != "null" ]; then
  CERT_AUTH_DATA=$(echo "$CA_DATA" | tr -d '\n\r\t ')
elif [ -n "$CA_FILE" ] && [ "$CA_FILE" != "null" ]; then
  CA_FILE_EXPANDED="${CA_FILE/#\~/$HOME}"
  if [ -f "$CA_FILE_EXPANDED" ]; then
    CERT_AUTH_DATA=$(base64 < "$CA_FILE_EXPANDED" | tr -d '\n')
  else
    echo "Warning: CA file not found ($CA_FILE_EXPANDED). Using insecure-skip-tls-verify."
    CERT_AUTH_DATA=""
  fi
else
  echo "Warning: No cluster CA found. Using insecure-skip-tls-verify."
  CERT_AUTH_DATA=""
fi

# Create token
TOKEN=$(kubectl create token developer -n ambassador --duration="$DURATION" 2>/dev/null) || {
  echo "Error: Failed to create token. Ensure developer RBAC is applied (make developer-rbac ENV=dev)."
  exit 1
}

# Build kubeconfig
if [ -n "$CERT_AUTH_DATA" ]; then
  cat > "$OUTPUT" << EOF
apiVersion: v1
kind: Config
clusters:
  - name: ${CLUSTER_NAME}
    cluster:
      server: ${SERVER}
      certificate-authority-data: ${CERT_AUTH_DATA}
contexts:
  - name: developer
    context:
      cluster: ${CLUSTER_NAME}
      user: developer
users:
  - name: developer
    user:
      token: ${TOKEN}
current-context: developer
EOF
else
  cat > "$OUTPUT" << EOF
apiVersion: v1
kind: Config
clusters:
  - name: ${CLUSTER_NAME}
    cluster:
      server: ${SERVER}
      insecure-skip-tls-verify: true
contexts:
  - name: developer
    context:
      cluster: ${CLUSTER_NAME}
      user: developer
users:
  - name: developer
    user:
      token: ${TOKEN}
current-context: developer
EOF
fi

echo "Created $OUTPUT (token valid $DURATION)"
echo "Usage: export KUBECONFIG=\$(pwd)/$OUTPUT"
