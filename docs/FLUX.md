# Flux Runbook

## Scope

`vihi-platform-ops` owns Flux bootstrap for each cluster. `vihi-gitops` owns the app and app-adjacent Kubernetes resources that Flux reconciles after bootstrap.

## Bootstrap ownership

- Install or upgrade Flux with `make upgrade ENV=<dev|prod> COMPONENT=flux`.
- The Flux Helm release installs the controllers.
- `scripts/apply-flux-bootstrap.sh` then applies the SSH deploy-key secret, SOPS age secret, `GitRepository/flux-system`, and the environment root Kustomization.
- Environment bootstrap manifests live in `environments/<env>/flux-bootstrap/`.
- Encrypted bootstrap secrets live in `environments/<env>/secrets/flux-bootstrap.enc.yaml`.

## Re-apply bootstrap only

- `make flux-bootstrap ENV=dev`
- `make flux-bootstrap ENV=prod`

This is safe to re-run and keeps dev/prod aligned with the platform-ops source of truth.

## Health checks

- `kubectl get pods -n flux-system`
- `kubectl get crds | grep toolkit.fluxcd.io`
- `flux check`
