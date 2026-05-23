# vihi-platform-ops

Helm-only operations repository for ViHi platform dependencies.

This repo intentionally does **not** use Kustomize and is **not** Flux-reconciled for platform/stateful components.

## Managed components

- Data: PostgreSQL HA (primary + 1 replica)
- Cache: Valkey HA (primary + 1 replica)
- Messaging: NATS + JetStream
- GitOps: FluxCD bootstrap tooling (apps can remain in `vihi-gitops`)
- Observability: VictoriaMetrics stack + Alertmanager + Grafana + Alloy + Loki
- Gateway edge: Envoy Gateway + cert-manager + external-dns (Cloudflare)
- Private access: NetBird cluster service routing + DNS bridge

## Repository layout

- `environments/dev` - dev values and pinned chart versions
- `environments/prod` - prod values and pinned chart versions
- `scripts` - deterministic Helm install/upgrade/verify helpers
- `docs` - operation runbooks and prerequisites
  - includes `docs/SECRETS.md` for SOPS-managed secret flow
  - includes `docs/DEVELOPER-ACCESS.md` for developer service account and Telepresence
  - includes `docs/NETBIRD.md` for private cluster service access

## Helm-only workflow

1. Ensure kubectl context is set to the target cluster.
2. Add/update repos:
   - `make repos`
3. Pin chart versions for the target env:
   - `make lock ENV=prod`
4. Review and tune values in `environments/<env>/*.yaml`.
5. Apply encrypted secrets first:
   - `make secrets ENV=prod`
6. Install in safe order:
   - `make install ENV=prod`
7. Upgrade one component at a time:
   - `make upgrade ENV=prod COMPONENT=valkey`
8. Verify and document changes.

## Safety defaults

- Always run `helm diff` before apply in production.
- Keep one stateful change per maintenance window.
- Do not bump major chart versions without backup/restore drills.
- Keep all secrets out of git (use `--set`, external secret manager, or sealed/SOPS-managed inputs).
