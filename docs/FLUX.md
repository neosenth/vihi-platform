# Flux Runbook

## Scope

Flux in this repo is optional bootstrap support only. Keep app reconciliation in `vihi-gitops`.

## Recommended bootstrap

- Prefer official `flux bootstrap git ...` flow for your app repo.
- Use Helm deployment of Flux only when you need strict chart-driven lifecycle control.

## Health checks

- `kubectl get pods -n flux-system`
- `kubectl get crds | grep toolkit.fluxcd.io`
- `flux check`
