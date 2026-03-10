# PostgreSQL Runbook

## Recommended chart

- `cnpg/cloudnative-pg` operator
- CloudNativePG cluster manifests in `environments/<env>/cnpg`
- Baseline topology: primary + 1 replica (`instances: 2`)

## Backup policy

- Use CNPG Barman Cloud plugin (external plugin, not in-tree backup).
- Enable continuous WAL archiving to R2 via `ObjectStore`.
- Run scheduled plugin backups via `ScheduledBackup`.
- Test restore to a separate namespace/cluster.

## Upgrade policy

- Minor upgrades: planned maintenance window.
- Major upgrades: blue/green or logical replication migration plan.

## Health checks

- replication lag
- disk usage and PVC growth
- backup freshness (RPO conformance)
