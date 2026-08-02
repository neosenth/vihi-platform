# NATS stream / consumer definitions

Vendored from the retired gitops repo (`vihi-gitops`, archived 2026-08-03).

These were originally NACK `Stream`/`Consumer` custom resources reconciled into
the cluster by Flux. There is no cluster any more: the packed Cloud Run image
runs its own `nats-server`, and `../generate_bootstrap.py` turns these files
into `../bootstrap.sh`, which the supervisor runs at boot before any service
starts.

They are kept in the original layout (`apps/nats/`, `catalog/services/`) so the
generator's loader is unchanged and a diff against the gitops history still
lines up.

**These are the source of truth for the event topology.** Adding a stream or a
durable consumer means editing `apps/nats/*.yaml` here and re-running:

    python3 ../generate_bootstrap.py

`--check` mode fails if `bootstrap.sh` is stale, which CI can enforce.

The `catalog/services/*.yaml` files are cross-checked against the streams and
consumers to catch drift between what a service claims to publish/consume and
what actually exists.
