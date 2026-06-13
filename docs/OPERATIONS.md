# Operations Guide

## Prerequisites

- `kubectl`
- `helm`
- `helm-diff` plugin (required for prod change windows)
- access to target cluster kubeconfig
- `gcloud` + `gke-gcloud-auth-plugin` for GKE prod access

## Standard workflow (helm-only)

1. Select environment:
   - `dev` or `prod`
2. Validate context:
   - `make configure-contexts`
   - `make context-dev` or `make context-prod`
   - `make current-context`
3. Run parity/preflight checks:
   - `make parity-preflight`
   - `make prod-preflight` before production changes
4. Refresh repositories:
   - `make repos`
5. Pin chart versions:
   - `make lock ENV=<env>`
6. Review values:
   - `environments/<env>/*.yaml`
7. Apply encrypted secrets:
   - `make secrets ENV=<env>`
8. Apply in controlled order:
   - `make install ENV=<env>`
9. Verify:
   - `make verify ENV=<env>`

## Kubecontext safety

Platform scripts refuse to mutate a cluster unless the current kubecontext matches
the target environment:

- dev: `vihi-dev-k3s`
- prod: `vihi-prod-gke`

Configure both contexts from Terraform-generated kubeconfigs:

```bash
make configure-contexts
```

For prod GKE auth, refresh credentials before preflight/deploy:

```bash
gcloud auth login
gcloud container clusters get-credentials vihi-k8s-prod --region asia-south1 --project vihi-prod
make configure-contexts
make context-prod
make prod-preflight
```

## Change windows

- For production, perform one stateful service change per window.
- Do not co-deploy Postgres and Valkey major upgrades.
- Run `make upgrade ENV=prod COMPONENT=<component>` for targeted rollouts.
- CNPG plugin install for Postgres is handled automatically by scripts.
- Production upgrades require `helm-diff`.
- Production `external-dns` validates the Cloudflare token before Helm apply.
- If Cloudflare token validation fails, rotate/update `cloudflare-api-token`
  before retrying; dev has previously failed with `Invalid access token (9109)`.

## Rollback

- `helm rollback <release> <revision> -n <namespace>`
- verify service health and data integrity before closing the incident.

## Install order

1. `cert-manager`
2. `external-dns`
3. `envoy-gateway`
4. `netbird`
5. `postgres`
6. `valkey`
7. `nats`
8. `victoria-metrics`
9. `loki`
10. `alloy`
11. `flux`
12. `ops-tools`
