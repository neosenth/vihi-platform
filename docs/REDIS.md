# Valkey Runbook

## Deployment mode

- Use replicated mode (primary + 1 replica) with persistence enabled.

## Persistence

- Enable AOF or RDB as per workload profile.
- Confirm PVC class and IOPS behavior.

## Upgrade policy

- Run `helm diff` before every change.
- Validate eviction policy and memory limits after upgrade.

## Health checks

- memory utilization
- replication status
- keyspace hit/miss ratio
