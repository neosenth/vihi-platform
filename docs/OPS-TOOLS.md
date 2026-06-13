# Ops Tools Runbook

Internal admin UIs for the platform data services. All three are ClusterIP-only —
no Ingress/HTTPRoute, never exposed to the internet. Single replica, ephemeral
state, intentionally tiny resource requests (~100m CPU / ~450Mi total) so prod
stays at its 3-node idle footprint.

| Tool | Namespace | Service | Administers |
|---|---|---|---|
| pgAdmin | `data` | `pgadmin:80` | CNPG PostgreSQL (`vihi-postgres-rw.data:5432`) |
| Redis Commander | `cache` | `redis-commander:80` | Valkey (dev: direct; prod: Sentinel `myprimary`) |
| NUI (NATS UI) | `messaging` | `nui:80` | NATS (`nats.messaging:4222`) |

## Deploy / upgrade

```bash
make context-<env>
make secrets ENV=<env>                      # applies ops-tools-auth + nui-cli-contexts
make upgrade ENV=<env> COMPONENT=ops-tools  # kubectl apply + rollout status
```

Manifests live in `environments/<env>/ops-tools/`. Image tags are pinned in the
deployment manifests; bump them there (keep dev and prod in sync).

## Access

Port-forward:

```bash
kubectl port-forward -n data svc/pgadmin 8080:80
kubectl port-forward -n cache svc/redis-commander 8081:80
kubectl port-forward -n messaging svc/nui 8082:80
```

Or via NetBird DNS bridge: `pgadmin.data.svc.<env>.k8s`,
`redis-commander.cache.svc.<env>.k8s`, `nui.messaging.svc.<env>.k8s`.

## Credentials

- pgAdmin login and Redis Commander HTTP basic auth live in
  `environments/<env>/secrets/ops-tools-secrets.enc.yaml`
  (`sops -d` to view). Database credentials are NOT stored in pgAdmin —
  the `vihi-postgres` server is pre-registered (username `postgres`) and the
  password (`cnpg-superuser` secret) is entered at connect time.
- Redis Commander reads the Valkey password from the existing `valkey-auth` secret.
- NUI has no built-in auth (same trust model as Grafana — private network only).
  Its NATS connection is pre-loaded from the `nui-cli-contexts` secret, so it
  survives pod restarts despite the ephemeral `/db` volume.

## Notes

- pgAdmin state (saved queries, extra servers) is ephemeral by design (`emptyDir`);
  add a PVC only if persistent state becomes worth the zonal pinning.
- Prod Redis Commander connects through Sentinel
  (`SENTINEL_HOST=valkey.cache.svc.cluster.local:26379`, set `myprimary`);
  dev connects directly to `valkey-primary.cache.svc.cluster.local:6379`.
