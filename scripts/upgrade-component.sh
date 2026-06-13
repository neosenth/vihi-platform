#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -lt 2 ]; then
  echo "Usage: $0 <env> <component>"
  echo "Example: $0 prod valkey"
  exit 1
fi

ENV_NAME="$1"
COMPONENT="$2"

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ENV_DIR="$ROOT_DIR/environments/$ENV_NAME"
VERSIONS_FILE="$ENV_DIR/chart-versions.env"

"$ROOT_DIR/scripts/require-context.sh" "$ENV_NAME"

if [ ! -f "$VERSIONS_FILE" ]; then
  echo "Missing version lock file: $VERSIONS_FILE"
  echo "Run: make lock ENV=$ENV_NAME"
  exit 1
fi

# shellcheck disable=SC1090
source "$VERSIONS_FILE"

if helm plugin list 2>/dev/null | awk '{print $1}' | grep -qx "diff"; then
  HELM_DIFF_AVAILABLE="true"
else
  HELM_DIFF_AVAILABLE="false"
fi

if [ "$ENV_NAME" = "prod" ] && [ "$HELM_DIFF_AVAILABLE" != "true" ]; then
  echo "helm-diff plugin is required for production changes."
  echo "Install it before running prod upgrades."
  exit 1
fi

install_component() {
  local release="$1"
  local chart="$2"
  local version="$3"
  local namespace="$4"
  local values_file="$5"

  local values_path="$ENV_DIR/$values_file"
  if [ ! -f "$values_path" ]; then
    echo "Values file missing: $values_path"
    exit 1
  fi

  if [ -z "$version" ] || [ "$version" = "CHANGE_ME" ]; then
    echo "Version for $release is not pinned. Run: make lock ENV=$ENV_NAME"
    exit 1
  fi

  echo "-----"
  echo "Component: $release"
  echo "Namespace: $namespace"
  echo "Chart: $chart"
  echo "Version: $version"
  echo "Values: $values_path"
  if [ "$HELM_DIFF_AVAILABLE" = "true" ]; then
    echo "Running helm diff..."
    helm diff upgrade "$release" "$chart" -n "$namespace" \
      --version "$version" -f "$values_path" || true
  else
    echo "helm-diff plugin not installed; skipping diff step."
  fi

  echo "Applying helm upgrade --install..."
  helm upgrade --install "$release" "$chart" -n "$namespace" \
    --create-namespace --version "$version" -f "$values_path"
}

case "$COMPONENT" in
  cert-manager)
    install_component cert-manager jetstack/cert-manager "${CERT_MANAGER_VERSION}" cert-manager cert-manager-values.yaml
    ;;
  external-dns)
    if [ "$ENV_NAME" = "prod" ] && [ "${VALIDATE_CLOUDFLARE_TOKEN:-false}" = "true" ]; then
      "$ROOT_DIR/scripts/validate-cloudflare-token.sh" "$ENV_NAME"
    elif [ "$ENV_NAME" = "prod" ]; then
      echo "Skipping Cloudflare token validation. Set VALIDATE_CLOUDFLARE_TOKEN=true to enable."
    fi
    install_component external-dns bitnami/external-dns "${EXTERNAL_DNS_VERSION}" networking external-dns-values.yaml
    ;;
  envoy-gateway)
    install_component envoy-gateway oci://docker.io/envoyproxy/gateway-helm "${ENVOY_GATEWAY_VERSION}" gateway-system envoy-gateway-values.yaml
    "$ROOT_DIR/scripts/apply-gateway-manifests.sh" "$ENV_NAME"
    ;;
  netbird)
    "$ROOT_DIR/scripts/apply-netbird-manifests.sh" "$ENV_NAME"
    ;;
  postgres)
    "$ROOT_DIR/scripts/ensure-namespaces.sh"
    install_component cnpg-operator cnpg/cloudnative-pg "${CNPG_VERSION}" cnpg-system cnpg-operator-values.yaml
    "$ROOT_DIR/scripts/install-cnpg-plugin.sh" "${BARMAN_CLOUD_PLUGIN_VERSION}"
    "$ROOT_DIR/scripts/apply-cnpg-manifests.sh" "$ENV_NAME"
    ;;
  valkey)
    install_component valkey bitnami/valkey "${VALKEY_VERSION}" cache valkey-values.yaml
    if [ -f "$ENV_DIR/valkey-primary-service.yaml" ]; then
      kubectl apply -f "$ENV_DIR/valkey-primary-service.yaml"
    fi
    ;;
  nats)
    install_component nats nats/nats "${NATS_VERSION}" messaging nats-values.yaml
    NATS_TOKEN="$(
      sops -d "$ENV_DIR/secrets/platform-secrets.enc.yaml" 2>/dev/null | awk '
      /^kind: Secret$/ {in_secret=1; name=""; ns=""; token=""; in_sd=0; next}
      in_secret && /^[[:space:]]*name:[[:space:]]*/ && name=="" {name=$2}
      in_secret && /^[[:space:]]*namespace:[[:space:]]*/ && ns=="" {ns=$2}
      in_secret && /^stringData:[[:space:]]*$/ {in_sd=1; next}
      in_secret && in_sd && /^[[:space:]]*token:[[:space:]]*/ {token=$2}
      /^---$/ {
        if (in_secret && name=="nats-auth" && ns=="messaging" && token!="") {print token; exit}
        in_secret=0; name=""; ns=""; token=""; in_sd=0
      }
      END {
        if (in_secret && name=="nats-auth" && ns=="messaging" && token!="") print token
      }' || true
    )"
    if [ -n "$NATS_TOKEN" ]; then
      values_path="$ENV_DIR/nack-values.yaml"
      if [ ! -f "$values_path" ]; then
        echo "Values file missing: $values_path"
        exit 1
      fi
      if [ "$HELM_DIFF_AVAILABLE" = "true" ]; then
        echo "Running helm diff..."
        helm diff upgrade nack nats/nack -n messaging \
          --version "$NACK_VERSION" -f "$values_path" \
          --set-string "jetstream.nats.url=nats://${NATS_TOKEN}@nats.messaging.svc.cluster.local:4222" || true
      else
        echo "helm-diff plugin not installed; skipping diff step."
      fi
      echo "Applying helm upgrade --install..."
      helm upgrade --install nack nats/nack -n messaging --create-namespace \
        --version "$NACK_VERSION" -f "$values_path" \
        --set-string "jetstream.nats.url=nats://${NATS_TOKEN}@nats.messaging.svc.cluster.local:4222"
    else
      install_component nack nats/nack "${NACK_VERSION}" messaging nack-values.yaml
    fi
    ;;
  victoria-metrics)
    install_component victoria-metrics vm/victoria-metrics-k8s-stack "${VICTORIA_METRICS_VERSION}" observability victoria-metrics-values.yaml
    "$ROOT_DIR/scripts/apply-observability-manifests.sh" "$ENV_NAME"
    ;;
  loki)
    install_component loki grafana/loki "${LOKI_VERSION}" observability loki-values.yaml
    ;;
  alloy)
    install_component alloy grafana/alloy "${ALLOY_VERSION}" observability alloy-values.yaml
    ;;
  flux)
    install_component flux2 fluxcd-community/flux2 "${FLUX2_VERSION}" flux-system flux-values.yaml
    "$ROOT_DIR/scripts/apply-flux-bootstrap.sh" "$ENV_NAME"
    ;;
  ops-tools)
    "$ROOT_DIR/scripts/apply-ops-tools-manifests.sh" "$ENV_NAME"
    ;;
  *)
    echo "Unsupported component: $COMPONENT"
    echo "Supported: cert-manager, external-dns, envoy-gateway, netbird, postgres, valkey, nats, victoria-metrics, loki, alloy, flux, ops-tools"
    exit 1
    ;;
esac
