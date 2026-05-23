# Component Matrix

Helm-only component mapping used by `scripts/upgrade-component.sh`.

- cert-manager
  - chart: `jetstack/cert-manager`
  - namespace: `cert-manager`
- external-dns
  - chart: `bitnami/external-dns`
  - namespace: `networking`
- envoy-gateway
  - chart: `oci://docker.io/envoyproxy/gateway-helm`
  - namespace: `gateway-system`
- netbird
  - manifests: `environments/<env>/netbird`
  - namespace: `netbird-system`
- postgres
  - chart: `cnpg/cloudnative-pg` (operator)
  - plugin: `barman-cloud.cloudnative-pg.io`
  - namespace: `cnpg-system` (operator), `data` (cluster)
- valkey
  - chart: `bitnami/valkey`
  - namespace: `cache`
- nats
  - chart: `nats/nats`
  - namespace: `messaging`
- victoria-metrics
  - chart: `vm/victoria-metrics-k8s-stack`
  - namespace: `observability`
- loki
  - chart: `grafana/loki`
  - namespace: `observability`
- alloy
  - chart: `grafana/alloy`
  - namespace: `observability`
- flux
  - chart: `fluxcd-community/flux2`
  - namespace: `flux-system`
