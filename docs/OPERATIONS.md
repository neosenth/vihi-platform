# Operations Guide

## Prerequisites

- `kubectl`
- `helm`
- `helm-diff` plugin (required for prod change windows)
- access to target cluster kubeconfig

## Standard workflow (helm-only)

1. Select environment:
   - `dev` or `prod`
2. Validate context:
   - `kubectl config current-context`
3. Refresh repositories:
   - `make repos`
4. Pin chart versions:
   - `make lock ENV=<env>`
5. Review values:
   - `environments/<env>/*.yaml`
6. Apply encrypted secrets:
   - `make secrets ENV=<env>`
7. Apply in controlled order:
   - `make install ENV=<env>`
8. Verify:
   - `make verify ENV=<env>`

## Change windows

- For production, perform one stateful service change per window.
- Do not co-deploy Postgres and Valkey major upgrades.
- Run `make upgrade ENV=prod COMPONENT=<component>` for targeted rollouts.
- CNPG plugin install for Postgres is handled automatically by scripts.

## Rollback

- `helm rollback <release> <revision> -n <namespace>`
- verify service health and data integrity before closing the incident.

## Install order

1. `cert-manager`
2. `external-dns`
3. `envoy-gateway`
4. `postgres`
5. `valkey`
6. `nats`
7. `victoria-metrics`
8. `loki`
9. `alloy`
10. `flux`
