# JetStream bootstrap for the packed `vihi-app` container

On GKE the streams and durable consumers were Kubernetes CRs reconciled by the
**NACK** operator (`jetstream.nats.io/v1beta2`), rendered into
`C-vihi-gitops/apps/nats/{streams,consumers}.yaml` by
`C-vihi-gitops/scripts/robustness/generate_from_catalog.py`.

Cloud Run has no operator. `nats-server -js` starts empty on tmpfs on every cold
start, so **something has to create the streams before the services connect**.
That something is `bootstrap.sh`.

| file | what it is |
|---|---|
| `bootstrap.sh` | generated, committed, idempotent. Run by the supervisor after nats-server is listening and **before** the services start. |
| `generate_bootstrap.py` | regenerates `bootstrap.sh` from the gitops manifests + catalog. |

## Image requirement

The packed image **must ship the `nats` CLI** (`github.com/nats-io/natscli`) on
`PATH`. `nats-server` does not include it. `bootstrap.sh` exits `127` with a clear
message if it is missing.

```dockerfile
# e.g. in the packed Dockerfile
COPY --from=natsio/nats-box:latest /usr/local/bin/nats /usr/local/bin/nats
```

## Contract

```sh
NATS_URL=nats://localhost:4222 sh /app/nats/bootstrap.sh
```

| env | default | notes |
|---|---|---|
| `NATS_URL` | `nats://localhost:4222` | |
| `NATS_AUTH_TOKEN` | *(unset)* | optional; folded into the URL when set. Leave it unset against the in-pack, token-less nats-server — services gate messaging on `NATS_SERVERS` alone and apply the token only when non-empty. |
| `NATS_BIN` | `nats` | |
| `NATS_BOOTSTRAP_TIMEOUT_SECONDS` | `60` | how long to wait for JetStream to answer |

Exit `0` = every stream and consumer exists. Non-zero = the supervisor should fail
the container (services would otherwise start into a broken bus).

It is idempotent and safe to re-run at any time, including while services are
attached: streams converge to the declared config, existing consumers are left
untouched (never edited — a bound `nats.go` subscription rejects a config change
under it).

## Regenerating

```sh
python3 generate_bootstrap.py            # rewrite bootstrap.sh
python3 generate_bootstrap.py --check    # CI: fail if bootstrap.sh is stale
```

Sources, all read-only, in `C-vihi-gitops`:

- `apps/nats/streams.yaml` → 10 streams
- `apps/nats/consumers.yaml` → 37 durable consumers (+1 skipped duplicate, below)
- `catalog/services/*.yaml` → cross-checked; the generator **fails** if the NACK
  manifests have drifted from the catalog, so the catalog stays the source of truth.

PyYAML is used when importable (and unlocks the catalog cross-check); otherwise a
small built-in parser handles the two generated manifests. No install needed.

## Why consumers are in here at all — audit result

Verified against `nats.go` v1.49 (`js.go: subscribe()` / `processConsInfo` /
`checkConfig`), `nats-py`, `nats.js`, and empirically against a live server:

- **No service creates a stream.** Publishers just `js.PublishMsg(...)`, which
  fails if the stream is absent. Streams are 100% bootstrap's job.
- **Every service self-creates its own durable consumer** on subscribe.
  `PullSubscribe(subj, durable, nats.BindStream(...))` is *not* `nats.Bind(...)`:
  on `ErrConsumerNotFound` the client upserts the consumer. Same for
  `nats-py`'s `pull_subscribe` (creates on `NotFoundError`, otherwise reuses the
  existing consumer as-is) and `nats.js`'s `js.subscribe` with `consumerOpts()`.
- **But subscribing to a missing stream is a hard error** (`nats: stream not
  found`) — the client never creates one. So bootstrap must run first.

So the consumer half of the script is not strictly required for the services to
come up. It is kept because:

1. The **tombstone / account-deletion fan-out** consumers need `maxDeliver 1000`
   and `deliverPolicy new`, which their clients do *not* request (they pass only
   `ManualAck()`); left to self-creation they would get `maxDeliver -1` /
   `deliverPolicy all`. Pre-creating pins prod's policy. Verified safe: `checkConfig`
   only compares fields the client explicitly set, so those clients bind happily to
   the deviant config, while the strict clients (`AckExplicit` + `AckWait 30s` +
   `MaxDeliver 5`) match the generated config exactly.
2. Parity with what prod actually ran, from one generated artifact.

## Edge cases / known drift (inherited from the catalog, not introduced here)

- **DLQ subjects have no consumers.** `vihi.ai.analysis.dlq.v1` and
  `vihi.notification.{email,sms}.commands.dlq.v1` are stream subjects only; redrive is
  manual (`vihi-comms-service/src/redrive.ts`). Nothing to bootstrap, they just need
  to stay in their stream's subject list.
- **`SHARE_EVENTS` has zero consumers.** Produced by link-service, consumed by no one
  today. The stream still gets created (publishes would fail otherwise).
- **`NOTIFICATION_COMMANDS/comms-service-group` is declared twice** in
  `consumers.yaml` (once per filter subject, email + sms). A durable name is unique
  per stream, so only the first can exist — NACK had the same conflict. The generator
  keeps the first and lists the other as a comment. Harmless: comms-service actually
  creates `comms-service-group-email` / `-sms` at runtime (push consumers with
  `deliverTo`), so the CR-named consumer was inert in prod too.
- **`USER_CHAT_EVENTS/feed-service-group`** is likewise inert: feed-service derives
  `feed-service-group-user` for `vihi.user.events.v1` and creates it itself. Same for
  any other catalog durable whose runtime code appends a subject suffix. These extra
  consumers are idle, not harmful (168h maxAge caps growth).
- **`PAYMENT_EVENTS/vihi-booking-service-payment-events`** has no implementation —
  booking-service only reads `NATS_SUBJECT_PAYMENT_EVENTS` into config and never
  subscribes, and payment-service is excluded from the Cloud Run pack. Stream and
  consumer are created for parity; both stay empty.
- **Account-deletion fan-out is 14 consumers on one subject** (`vihi.user.events.v1`,
  one per service). All are pre-created with `deliverPolicy new`, which matters on a
  tmpfs JetStream: a restarted instance must not replay old deletion events.
- **Ack-wait must stay 30s.** localization-worker passes `NATS_ACK_WAIT` (`30s` in the
  prod env) straight into `AckWait`; if that env is changed without regenerating this
  script, its subscribe will fail `checkConfig` against the pre-created consumer.

## Verification performed

`nats:latest -js` in docker, `bootstrap.sh` run via `natsio/nats-box`:

- fresh server → 47 objects created (10 streams + 37 consumers), exit 0
- re-run twice → 0 created, 47 "ok (existing)", exit 0
- every live stream/consumer config diffed field-by-field against the NACK CRs:
  subjects, storage, replicas, retention, discard, maxAge, maxMsgs, maxBytes,
  maxConsumers, duplicateWindow / filterSubject, ackPolicy, ackWait, maxDeliver,
  deliverPolicy, pull mode — all match
- a real `nats.go` v1.49 client then bound to the pre-created consumers with both the
  strict and the account-deletion option sets, self-created an unknown durable, and
  failed with `stream not found` against a missing stream
