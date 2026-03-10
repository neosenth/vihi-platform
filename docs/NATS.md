# NATS Runbook

## Deployment mode

- Use clustered NATS with JetStream and persistent file store.
- Baseline topology in values: 2 nodes (1 replica). For stronger quorum safety, increase to 3.

## Operational checks

- stream and consumer lag
- storage pressure
- cluster peer health

## Upgrade policy

- one cluster upgrade at a time
- validate stream availability before and after rollout

## Recovery

- keep stream definitions exported
- maintain documented restore sequence
