# Retired — prod no longer runs on Kubernetes

**As of 2026-08-02 this repository no longer describes anything that is running.**

Production moved to a single scale-to-zero Cloud Run service. See
`SERVERLESS_MIGRATION_PLAN.md` in the workspace root for the full migration, and
`B-vihi-platform-ops/cloudrun/vihi-app/` for what replaced this.

Kept, not deleted, because it is the most accurate record of the 22-deployment
topology: which services existed, their env contracts, the NATS stream and
consumer definitions (the packed image's `nats/generate_bootstrap.py` still
reads `apps/nats/*.yaml` from here), and the service catalog.

What replaced what:

| Here | Now |
|---|---|
| 22 Deployments + HPAs | one packed container, `min=0 max=1` |
| Flux reconciliation | `gcloud run deploy` from GitHub Actions |
| NACK Stream/Consumer CRs | `cloudrun/vihi-app/nats/bootstrap.sh` (generated from `apps/nats/`) |
| sops-encrypted Secrets | GCP Secret Manager |
| Envoy Gateway + cert-manager | Cloud Run domain mappings, Google-managed certs |
| CNPG Postgres | Neon |
| Valkey + NATS StatefulSets | both in-container (coherent because max=1) |

Do not apply anything here. The cluster it targeted is gone.
