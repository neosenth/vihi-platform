#!/usr/bin/env bash
set -euo pipefail

helm repo add bitnami https://charts.bitnami.com/bitnami --force-update
helm repo add nats https://nats-io.github.io/k8s/helm/charts/ --force-update
helm repo add vm https://victoriametrics.github.io/helm-charts/ --force-update
helm repo add grafana https://grafana.github.io/helm-charts --force-update
helm repo add jetstack https://charts.jetstack.io --force-update
helm repo add cnpg https://cloudnative-pg.github.io/charts --force-update
helm repo add fluxcd-community https://fluxcd-community.github.io/helm-charts --force-update

helm repo update

echo "Helm repositories refreshed."
