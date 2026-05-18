#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEV_DIR="$ROOT_DIR/environments/dev"
PROD_DIR="$ROOT_DIR/environments/prod"

fail() {
  echo "ERROR: $*" >&2
  exit 1
}

warn() {
  echo "WARN: $*" >&2
}

require_file() {
  [ -f "$1" ] || fail "Missing required file: $1"
}

require_dir() {
  [ -d "$1" ] || fail "Missing required directory: $1"
}

echo "Checking environment directories..."
require_dir "$DEV_DIR"
require_dir "$PROD_DIR"

echo "Checking chart version parity..."
require_file "$DEV_DIR/chart-versions.env"
require_file "$PROD_DIR/chart-versions.env"
if ! diff -u "$DEV_DIR/chart-versions.env" "$PROD_DIR/chart-versions.env"; then
  fail "dev/prod chart-versions.env differ"
fi

echo "Checking dev/prod component file parity, ignoring dev-only gitea and encrypted secret contents..."
DEV_FILES="$(mktemp)"
PROD_FILES="$(mktemp)"
trap 'rm -f "$DEV_FILES" "$PROD_FILES"' EXIT

(
  cd "$DEV_DIR"
  find . -type f \
    ! -path './gitea/*' \
    ! -path './secrets/*' \
    | sort
) > "$DEV_FILES"
(
  cd "$PROD_DIR"
  find . -type f \
    ! -path './secrets/*' \
    | sort
) > "$PROD_FILES"

if ! diff -u "$DEV_FILES" "$PROD_FILES"; then
  fail "dev/prod file sets differ beyond allowed gitea/secrets exception"
fi

echo "Checking prod Grafana host consistency..."
PROD_GRAFANA_HOSTS="$(
  grep -Rho 'grafana[-.a-z0-9]*\.vihi\.neosenth\.com' \
    "$PROD_DIR/gateway" "$PROD_DIR/observability" "$PROD_DIR/external-dns-values.yaml" \
    | sort -u
)"
if [ "$PROD_GRAFANA_HOSTS" != "grafana.vihi.neosenth.com" ]; then
  echo "$PROD_GRAFANA_HOSTS" >&2
  fail "prod Grafana hostnames must resolve to exactly grafana.vihi.neosenth.com"
fi

echo "Checking prod external-dns ownership..."
grep -q '^txtOwnerId: vihi-prod$' "$PROD_DIR/external-dns-values.yaml" \
  || fail "prod external-dns txtOwnerId must be vihi-prod"
grep -q '^[[:space:]]*- vihi.neosenth.com$' "$PROD_DIR/external-dns-values.yaml" \
  || fail "prod external-dns domainFilters must include vihi.neosenth.com"

echo "Checking prod HA posture hints..."
grep -q '^[[:space:]]*instances: 2$' "$PROD_DIR/cnpg/cluster.yaml" \
  || warn "prod CNPG instances is not 2"
grep -q '^[[:space:]]*replicas: 3$' "$PROD_DIR/nats-values.yaml" \
  || warn "prod NATS cluster replicas is not 3; JetStream quorum HA is limited"
grep -q '^[[:space:]]*replicaCount: 1$' "$PROD_DIR/valkey-values.yaml" \
  || warn "prod Valkey replica count is not 1"

echo "Parity preflight passed."
