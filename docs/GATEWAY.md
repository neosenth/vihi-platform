# Gateway and Edge Runbook

## Components

- Envoy Gateway
- cert-manager
- external-dns (Cloudflare)

## Prechecks

- Cloudflare API token secret exists in `networking` namespace:
  - `cloudflare-api-token`
- ClusterIssuer or Issuer manifests are available for TLS issuance.
- DNS zone filters match target environment.

## Health checks

- `kubectl get gatewayclass`
- `kubectl get gateway -A`
- `kubectl get httproute -A`
- `kubectl get certificate -A`
- `kubectl get challenge -A`
- `kubectl get pods -n gateway-system`
- `kubectl get pods -n cert-manager`
- `kubectl get pods -n networking`
