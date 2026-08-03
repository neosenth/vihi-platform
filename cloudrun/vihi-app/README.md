# `vihi-app` — the process-packed Cloud Run image

One container image that runs the whole ViHi backend as a set of localhost
processes behind a Caddy host router, so the platform can sit on Cloud Run at
`min-instances=0` / `max-instances=1` and idle at ≈ $0.

This directory implements **Phase 1** of `SERVERLESS_MIGRATION_PLAN.md`.

```
Cloud Run "vihi-app"  (asia-southeast1, min=0 max=1, cpu=2, mem=2Gi, port 8080)
└── supervisor (PID 1, Go, stdlib only)
    ├── infra   nats-server :4222 (JetStream on tmpfs) · valkey-server :6379
    │           └── /app/nats/bootstrap.sh   (streams + durables)
    ├── app     13 Go services · 2 Python services (+1 worker) · 2 Node services
    └── edge    caddy :$PORT   host router + /healthz + /internal/tick
```

Backends bind localhost only. Cloud Run exposes just `$PORT`, so the trusted
header model (the gateway strips/sets `X-User-ID`) stays sound with **zero auth
rework** — the gateway is still the only door.

---

## Build

The build context is the **workspace root** (the directory containing
`vihi-gateway/`, `vihi-user-service/`, … and `vihi-platform/`), because
each service is compiled straight from its sibling repo.

```bash
cd vihi-platform/cloudrun/vihi-app
make netrc          # writes .netrc.build from `gh auth token` or $GH_REPO_PAT
make build          # linux/amd64 (Cloud Run); PLATFORM= for a native build
```

which expands to:

```bash
cd <workspace-root>
DOCKER_BUILDKIT=1 docker build \
  -f vihi-platform/cloudrun/vihi-app/Dockerfile \
  --secret id=netrc,src=vihi-platform/cloudrun/vihi-app/.netrc.build \
  --platform linux/amd64 \
  -t vihi-app:dev .
```

**The `netrc` secret is mandatory.** Every Go module depends on the private
module path `github.com/neosenth/vihi-gen-go`, and both Python services depend
on the private `vihi-gen-python`. The token needs `repo` scope (CI already has
this as the `GH_REPO_PAT` org secret). It is passed as a BuildKit secret
(`--secret id=netrc`), mounted per-`RUN`, and **never** baked into a layer —
do not turn it into an `ARG`/`ENV`/`COPY`.

**Repo names vs. module names.** Repo names and module paths now match
one-for-one: the Go SDK module `github.com/neosenth/vihi-gen-go` lives in
`neosenth/vihi-gen-go`, and both `poetry.lock` files point at
`https://github.com/neosenth/vihi-gen-python.git@v0.0.214`. No URL rewriting is
needed anywhere — only the `netrc` secret, because the repos are private.

Build-cache notes:

* One stage per Go service, each copying `go.mod`/`go.sum` before its source, so
  touching one service rebuilds only that stage.
* Go stages run on `$BUILDPLATFORM` and cross-compile via `GOARCH=$TARGETARCH`
  — building the amd64 image on an arm64 laptop does **not** emulate Go.
  Python/Node stages do run under the target platform (QEMU on arm64 hosts);
  that is the slow part of a cold `--platform linux/amd64` build.
* `--mount=type=cache` on `/go/pkg/mod` and `/root/.cache/go-build` is shared
  across all Go stages.
* `Dockerfile.dockerignore` trims the workspace-root context (drops
  `vihi-flutter-app/`, `C-vihi-gitops/`, `.git`, `node_modules`, `.venv`, stray
  committed binaries, and — importantly — any `.netrc` / `.env` in a repo tree).
* `--target go-binaries` builds only the Go binaries (fast compile check):
  `docker build --target go-binaries -o type=local,dest=/tmp/vihi-bins .`
* A **cold** build compiles 13 Go services concurrently and is genuinely heavy.
  Measured here: an 8 GB / 10-core Docker VM thrashed and the BuildKit worker
  was eventually OOM-killed (`error reading from server: EOF`) after ~45 min.
  Give the VM **≥ 12–16 GB**, or serialize the stages:

  ```bash
  for t in build-gateway build-user build-video …; do
    docker build -f …/Dockerfile --target "$t" -o type=cacheonly . || break
  done
  ```

  In CI, give BuildKit a persistent cache (`--cache-from type=gha
  --cache-to type=gha,mode=max`); warm rebuilds only touch changed stages.

## Run locally

```bash
cp env/runtime.env.tmpl env/runtime.env    # fill in DB_HOST + secrets
make up                                    # docker compose, single container
```

Only one container is started; nats, valkey and caddy are inside the image, as
on Cloud Run. Postgres is **not** started locally — point `DB_HOST` at a Neon
branch (plan Phase 1.8).

Smoke:

```bash
curl -i localhost:8080/livez                               # caddy is up
curl -i localhost:8080/healthz                             # gateway /ready
curl -i -H 'Host: vihi.now'       localhost:8080/
curl -i -H 'Host: admin.vihi.now' localhost:8080/healthz
curl -sS -H 'Host: api.vihi.now' -H 'Content-Type: application/json' \
     -d '{}' localhost:8080/user.v1.UserService/GetAppConfig
```

Use Connect/JSON curl, **not** reflection — gateway reflection is known stale.

## Migrations

```bash
make migrate           # docker run -e MODE=migrate
```

`MODE=migrate` replaces the three k8s initContainers (`db-init` → `migrate` →
`grant-permissions`) with one sequential pass:

| old initContainer | now |
|---|---|
| `db-init` role creation | Neon provisions the single owner role out of band |
| `db-init` `createdb` | opt-in: `MIGRATE_CREATE_DATABASES=true` (Neon usually pre-creates) |
| `db-init` `CREATE EXTENSION` | run with the app credentials — Neon allows the owner role to create extensions |
| `migrate.sh` | `migrate -path … up`, with the same dirty-state force-and-retry repair |
| `grant-permissions.sh` | no-op — one owner role owns every object |

Knobs: `MIGRATE_ONLY=user-service,booking-service`, `MIGRATE_FAIL_FAST=false`,
`MIGRATE_CREATE_DATABASES=true`, `MIGRATE_BOOTSTRAP_DB=postgres`.

`timescaledb` is gone everywhere (plan Phase 1.7): only interaction-service ever
used `create_hypertable`, and that is patched out of its migrations. No other
repo references Timescale.

## Processes and ports

All ports are localhost-only except caddy's `$PORT`.

| process | port | image path | notes |
|---|---|---|---|
| `caddy` | **$PORT (8080)** | `/etc/caddy/Caddyfile` | only externally reachable listener |
| `gateway` | 8000 | `/app/gateway/server` | h2c; `SERVICE_URL_*` all point at 127.0.0.1 |
| `user-service` | 8001 | `/app/user-service/server` | |
| `video-service` | 8002 | `/app/video-service/server` | |
| `interaction-service` | 8003 | `/app/interaction-service/server` | |
| `chat-service` | 8004 | `/app/chat-service/server` | |
| `search-service` | 8005 | `/app/search-service/server` | stateless, no DB |
| `feed-service` | 8007 | `/app/feed-service/server` | talks to feed-ml on 50051 |
| `notification-service` | 8008 | `/app/notification-service/server` | FCM key file mount |
| `link-service` | 8010 | `/app/link-service/server` | CWD-sensitive `public/` assets |
| `booking-service` | 8011 | `/app/booking-service/server` | |
| `ai-service` | 8013 | `/opt/venv/ai/bin/python -m app.main` | Hypercorn/Connect |
| `content-service` | 8016 | `/app/content-service/server` | |
| `admin-service` | 8019 | `/app/admin-service/server` | serves `/admin.v1.*`, `/cdn/`, `/catalog-media/` |
| `localization-service` | 8021 | `/app/localization-service/localization-server` | |
| `verification-service` | 8022 | `/app/verification-service/server` | |
| `feed-ml` | 50051 (+9090 admin) | `/opt/venv/feed-ml/bin/python -m app.main serve` | Connect over uvicorn, not gRPC |
| `vihi-web` | **8090** | `node server.js` (`/opt/vihi-web`) | moved off 8080 (caddy owns it) |
| `ai-worker` | – | `/opt/venv/ai/bin/python -m app.worker` | NATS consumer |
| `localization-worker` | – | `/app/localization-service/localization-worker` | NATS consumer |
| `comms-service` | – | `node dist/index.js` (`/opt/comms-service`) | email/SMS NATS consumer |
| `nats` | 4222 (+8222) | `/usr/local/bin/nats-server` | JetStream on `/tmp/nats` (tmpfs) |
| `valkey` | 6379 | `/usr/local/bin/valkey-server` | no persistence, 192 MB LRU |
| supervisor internal | 8099 | in-process | `/internal/tick`, `/internal/status` |

`admin-web` is **not a process**: it is a static Vite SPA served directly by
caddy from `/srv/admin-web`, with the three nginx `proxy_pass` rules
(`/admin.v1.`, `/cdn/`, `/catalog-media/`) reproduced in the Caddyfile. nginx is
dropped from the pack.

`payment-service` is **excluded** (it was already 0 replicas in prod).
`SERVICE_URL_PAYMENT` is left unset, and the gateway simply skips that route.

## Routing (Caddyfile)

Reproduces the retired Gateway API HTTPRoutes verbatim:

| host / path | target | source |
|---|---|---|
| `api.vihi.now/*` | gateway `h2c://127.0.0.1:8000` | `gateway-httproute.yaml` |
| `vihi.now` `/api/short-links`, `/api/short-links/*`, `/s/*`, `/v/*`, `/u/*`, `/.well-known/*`, `/stores/*`, `/public/*` | link-service 8010 | `share-link-httproute.yaml` |
| `vihi.now` everything else | vihi-web 8090 | `vihi-web-route.yaml` |
| `admin.vihi.now` | admin-web static + admin-service 8019 | new (Cloudflare Access, plan 4.2) |
| any other host (incl. `*.run.app`) | gateway | so the raw Cloud Run URL is smoke-testable |
| `/healthz` | gateway `/ready` | Cloud Run startup probe |
| `/livez` | static `ok` | liveness without touching backends |
| `/internal/tick` | supervisor 8099 | Cloud Scheduler, plan 3.3 |

The gateway hop uses `h2c` + `flush_interval -1` so Connect/gRPC streaming
(`NotificationStream`, `MessageStream`, `PresenceStream` — 1 h timeouts in the
old HTTPRoute, capped at Cloud Run's 60 min) and gRPC trailers survive.

## Environment contract

`env/runtime.env.tmpl` is the **container-level** env: shared config plus
`SECRET:<name>` placeholders for Secret Manager wiring. Everything that would
collide in a single env namespace — `DB_NAME`, `SERVICE_PORT`/`SERVER_PORT`/
`PORT`, `SERVICE_NAME`, `REDIS_KEY_PREFIX`, `NATS_DURABLE`, `SERVICE_URL_*`,
per-service tuning — lives in `supervisor/processes.go` and is applied per
process. `${VAR}` / `${VAR:-default}` in that table resolve against the
container env.

Layering per process, lowest first:

1. the container env (minus `PORT`/`HOSTNAME`, which Cloud Run injects and
   several services would misread — caddy is the only process that keeps them)
2. the process's own table entry
3. `<PROCESS>__<KEY>` container overrides, e.g. `FEED_ML__LOG_LEVEL=DEBUG`

Prod-specific values from
`clusters/prod/apps/services-workloads/patch-env-config.yaml` are the defaults
here and are flagged `(prod)` in the template — notably
`S3_MEDIA_BUCKET=vihi-media-prod`, `S3_VIDEO_INPUT_BUCKET=vihi-video-input-prod`,
`S3_VERIFICATION_BUCKET=vihi-verification-artifacts-prod`, the Digio production
endpoints, the `FEED_ML_*` 100 % rollout, and the new-post notification lanes.

Two secrets are **files**, so they need Cloud Run secret *volumes*, not env vars:

```
--set-secrets=/etc/notification-service/fcm-credentials.json=vihi-fcm-credentials:latest
```

`GOOGLE_APPLICATION_CREDENTIALS` is deliberately **not** set: on Cloud Run the
runtime service account provides ADC for the localization worker's Speech/GCS
calls.

## Supervisor behaviour

* Starts `infra` → waits for TCP 4222 + 6379 → runs `/app/nats/bootstrap.sh` →
  starts `app` → starts `edge`.
* Prefixes every child stdout/stderr line with `[process-name]`.
* `SIGTERM` → forwards to every child **process group**, waits up to 9 s, then
  `SIGKILL`; exits 0.
* **Any** child exit → logs it, tears the rest down, exits non-zero so Cloud Run
  recycles the instance. (`Optional: true` processes — `comms-service`,
  `vihi-web` — are skipped at startup if their binary is absent, but still fatal
  if they die after starting.)
* `MODE=list` prints the resolved process table (`make processes`).
* NATS bootstrap failure is a warning unless `NATS_BOOTSTRAP_REQUIRED=true`.
* `nats-server` runs from `docker/nats.conf` (JetStream store dir + memory/file
  caps are config-file-only; the CLI exposes just `-js`/`-sd`). It runs with
  **no authorization block**: the bus is loopback-only inside the pack, and
  every service treats `NATS_AUTH_TOKEN` as optional — the token is applied
  only when non-empty, and messaging is gated on `NATS_SERVERS` alone. Set
  `NATS_AUTH_TOKEN` only when `NATS_URL` points at an external, authenticated
  broker (bootstrap folds it into the URL automatically).

The `/internal/tick` handler lives in the supervisor (the plan's "trivial
sidecar-path in supervisor" option) rather than in the gateway: it holds the
request `TICK_HOLD_SECONDS` (default 20 s) then returns 200, which is exactly
the CPU window the NATS consumers, outbox drain and hold-expiry sweeps need
under request-based billing. No gateway code change was required.

---

## Validation status (2026-08-02, arm64 host build)

Verified:

* All **17 Go binaries** compile from source and are distinct/correct
  (`go version -m` shows the right module path for each): gateway, user, video,
  interaction, chat, search, feed, notification, link, booking, content,
  verification, admin, localization-server, localization-worker, plus the
  supervisor and the golang-migrate CLI.
* `admin-web` (`vite build`), `vihi-web` (`next build` → standalone) and
  `comms-service` (`tsc` + prod `node_modules`) all build.
* The **final image assembles** (1.42 GB with stubbed Python venvs) and every
  shipped binary runs inside it: nats-server 2.11.17, valkey 8.1.3,
  caddy 2.11.4, nats CLI 0.2.3, golang-migrate, psql 15.18, node 22,
  python 3.12.
* **Runtime smoke** (`DISABLED_PROCS` = all app services, infra + caddy only):
  supervisor starts nats + valkey, waits for both ports, runs
  `nats/bootstrap.sh` → 10 JetStream streams + all durable consumers created;
  caddy comes up with `["h1","h2c"]`; `GET /livez` → 200; `GET /healthz` → 502
  (gateway intentionally disabled); `GET /internal/tick` held exactly 20.01 s;
  `Host: admin.vihi.now` serves the SPA `index.html`; `Host: vihi.now` → 502
  (vihi-web disabled). `docker stop` → all children terminated, exit code 0.

Not yet verified:

* The two **Python venvs** — were blocked by gap #0 below and stubbed to prove
  the rest of the assembly. Gap #0 is now resolved, so a real venv build has not
  been re-run yet.
* A **linux/amd64** build (this was a native arm64 build) and any run against a
  real Neon database (`MODE=migrate`, full `MODE=serve`).

## Known gaps / follow-ups

0. **RESOLVED — the "missing SDK tags" blocker was a wrong-repo problem.** The
   tags were never lost. For a while the canonical repos carried a `pivot-`
   prefix while stale un-prefixed duplicates (re-created 2026-07-16) stopped at
   `v0.0.189` — which is what the old `unknown revision v0.0.214` error was
   really reporting. On **2026-08-03** the duplicates were renamed to
   `neosenth/legacy-vihi-*` and the canonical repos took the plain names, so the
   `pivot-` prefix is gone and repo names match module paths and image names.

   ```
   $ gh api repos/neosenth/vihi-gen-go/tags -q '.[].name' | head -1
   v0.0.214
   $ git ls-remote https://github.com/neosenth/vihi-gen-python.git v0.0.214
   99b0a7ae9d4f6828ebcd85918ae3731761382c3a   refs/tags/v0.0.214
   ```

   Because the names now line up, every `git config insteadOf` rewrite that used
   to bridge the mismatch has been deleted — from the `gobase` stage, each
   per-service `Dockerfile` builder stage, and the reusable
   `docker-build-push.yml` pre-build step. The only thing a clean room or CI
   still needs is the `netrc` secret, since the repos are private. Manifests pin
   the plain names: `git+https://github.com/neosenth/vihi-gen-python.git@v0.0.214`
   for Python and `git@github.com:neosenth/vihi-gen-dart.git` for Dart.

   `make build-offline` (host module cache as a file:// proxy) is now only a
   **fallback** for working without network/token access — it cannot help CI and
   has no Python equivalent, since poetry.lock pins a git source.

   `docker build --target go-binaries -o type=local,dest=/tmp/vihi-bins .`
   builds and extracts just the Go binaries — the quickest way to re-verify.

1. **Search-service migrations are not run.** `vihi-search-service/migrations/`
   exists but the service has no `DB_*` config at all and never had a `db-init`
   initContainer in k8s — it is a stateless fan-out over user/video/feed/
   interaction. Left out of the migrate list deliberately; revisit if the
   hybrid-semantic search work lands.
2. **GeoIP.** The gateway wants `/var/lib/geoip/dbip-city-lite.mmdb` and
   defaults to `GEOIP_STRICT_STARTUP=true`. The k8s initContainer that
   downloaded it monthly is gone; the image now downloads DB-IP City Lite at
   **build** time (`--build-arg GEOIP_DOWNLOAD=0` to skip). The env template
   sets `GEOIP_STRICT_STARTUP=false` so a failed monthly release can never wedge
   the container — at the cost of silently losing geo enrichment. Freshness is
   tied to image rebuilds, and the City Lite `.mmdb` is **~130 MB uncompressed**,
   the single largest non-Python layer in the image. Switching the gateway to
   `dbip-country-lite` (~4 MB) would reclaim almost all of it if city-level
   resolution is not actually used.
3. **`vihi-web` `NEXT_PUBLIC_*` are unset.** `NEXT_PUBLIC_SITE_URL`,
   `NEXT_PUBLIC_APP_STORE_URL`, `NEXT_PUBLIC_PLAY_STORE_URL` are baked at build
   time and the upstream Dockerfile declares no `ARG` for them, so they are
   empty in the shipped bundle. Pre-existing, inherited as-is.
4. **`admin-web` API base URL** is likewise build-time (`VITE_ADMIN_API_BASE_URL`)
   and empty, which is correct here: the console is same-origin behind caddy.
5. **Node runtime is single-version.** Everything runs on the node 22 binary;
   upstream `vihi-web` pins node 20 in its own Dockerfile. `sharp` uses N-API so
   the ABI is stable, but this is a deliberate deviation worth remembering.
6. **JetStream is on tmpfs** (`/tmp/nats`, 256 MB file / 64 MB memory limits,
   charged against the 2 GiB instance memory). Events in flight when an instance
   dies are lost — accepted tradeoff #1 in the plan; plan Phase 6.1 removes NATS
   entirely.
7. **`nats/bootstrap.sh` is owned by a separate work stream** (generated from
   the service catalog). The supervisor runs it after nats-server is healthy and
   only warns on failure; flip `NATS_BOOTSTRAP_REQUIRED=true` once it is trusted.
8. **feed-ml's SQLAlchemy URL carries no TLS parameter** (`app/config.py`
   builds a bare `postgresql://…`). asyncpg negotiates TLS by default, which
   should satisfy Neon, but if it does not, set `DB_URL_OVERRIDE` (documented in
   the env template).
9. **Cloud Run is x86-64 only.** `make build` defaults to `--platform
   linux/amd64`; `make build-native` exists purely for fast local iteration and
   produces an image Cloud Run cannot run.
10. **Image size.** feed-ml drags in scipy/scikit-learn/numpy (and a
    `grpcio`/`grpcio-tools` pair that nothing imports, ~55 MB dead weight).
    Trimming those from `vihi-feed-ml/pyproject.toml` is the single biggest
    available size win, but it edits a service repo and is out of scope here.
11. **`docker-compose.local.yaml` starts no Postgres.** Deliberate — the target
    is Neon; add your own if you want a fully offline loop.

## The tick is off

**The Cloud Scheduler tick is OFF (2026-08-03).** It gave CPU-throttled
background workers a window every 10 minutes, but it also kept the container
alive around the clock — so the in-process pollers (outbox drain, feed-ml
embedding jobs, hold-expiry sweeps) kept querying, and **Neon's compute never
suspended**: 0.25 CU × 24h = 180 CU-hr/month against a 100 CU-hr free tier,
exhausted in ~17 days. With the tick off, the container sleeps ~15 min after
the last request and Neon suspends ~5 min later, so idle is genuinely idle on
both sides. The trade is a ~3–5s cold start for the first visitor after a
quiet spell. Background work now runs only when there is traffic — which is
sound, since the events it drains are created by that traffic. The
`/internal/tick` endpoint still exists; curl it to force a drain.

