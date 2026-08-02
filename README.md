# vihi-platform

How ~20 ViHi services become one deployable thing, and how it ships.

This repo was `vihi-platform-ops` and drove a Kubernetes cluster — Helm values,
Flux, CNPG, kubecontexts. That is all gone. What lives here now is the **runtime
composition of the application itself** plus the pipeline that delivers it.

```
cloudrun/vihi-app/
  supervisor/            Go process manager: starts ~20 services, prefixes their
                         logs, any child exit kills the container. MODE=migrate
                         runs every service's migrations; MODE=list dumps the
                         process table. Also serves /internal/tick.
  Caddyfile              host routing: api.vihi.now → gateway, vihi.now → web +
                         share links, admin.vihi.now → console SPA
  Dockerfile.assembly    THE build. Copies prebuilt artefacts out of the
                         per-service ghcr.io images. Nothing is compiled here
                         except the supervisor.
  Dockerfile             the same image built from source. Fallback only.
  services.lock.json     one pinned tag per service — the version contract
  cloudbuild*.yaml       assemble → migrate → deploy → smoke, in Cloud Build
  nats/                  stream + consumer bootstrap, generated from
                         nats/definitions/ (vendored from the retired gitops repo)
  env/runtime.env.tmpl   the container env contract
scripts/
  lockfile_update.py     bump the lockfile to the newest PUBLISHED images
  ci/checkout-all.sh     assemble the multi-repo build context in CI
.github/workflows/
  docker-build-push.yml  reusable per-service build → ghcr.io (called by every service repo)
  deploy-vihi-app.yml    thin async submitter (fallback; `make deploy` is the primary path)
```

## Shipping

```bash
# 1. release a service (in its own repo)
git tag -a v0.0.107 -m "…" && git push origin v0.0.107     # its CI publishes to ghcr.io

# 2. pin it
./scripts/lockfile_update.py --write                        # refuses unpublished tags
git commit -am "chore(lock): user-service -> v0.0.107" && git push

# 3. ship
make deploy
```

Cloud Build runs the whole pipeline (~3–4 min). **Deploys are manual on
purpose**: one image contains every service, so auto-deploying on any service
push would mean any commit anywhere redeploys the platform.

`make status` shows the last build and the live revision. Rollback is instant
and needs no rebuild — `gcloud run services update-traffic vihi-app --region
asia-southeast1 --to-revisions <rev>=100` — but it does **not** undo migrations.

## Two registries, deliberately

**ghcr.io** holds the per-service images. They are the portable,
source-of-truth artefacts: independently deployable, and what you would use if
this ever moves off Cloud Run.

**Artifact Registry** holds only the assembled image, because Cloud Run requires
it. That one is derived and disposable — rebuildable from `services.lock.json`
alone.

## The rule that will bite you

**Every service image must stay Debian bookworm/glibc, Python 3.12, Node 22.**

Assembly copies compiled artefacts between images, so a base-image change breaks
things at **runtime, not build time**:

- Go is safe anywhere — `CGO_ENABLED=0` binaries are static (an Alpine-built one
  runs unmodified on glibc; verified).
- Node services were moved *off* Alpine because `sharp` ships prebuilt binaries
  keyed to both the libc family and the Node ABI major.
- `valkey` must come from a bookworm image: it is C and dynamically linked, so
  an Alpine build dies with *"Dynamic loader not found:
  /lib/ld-musl-x86_64.so.1"*. `caddy` and `nats-server` are static Go, so their
  Alpine builds are fine.
- Python venvs here are built with `venv --without-pip` plus copied
  site-packages, which yields an interpreter but **no console scripts** —
  invoke `python -m alembic`, never `bin/alembic`.

Binary names are also not uniform across service images (most are
`/app/vihi-<service>`, four are a bare `/app/server`, localization ships two),
so the mapping in `Dockerfile.assembly` is explicit rather than derived.

## Failures do not show up on GitHub

The pipeline runs in Cloud Build, so a failed deploy is **not** a red X on the
Actions tab. It emails instead (a log-based Cloud Monitoring alert). Check with
`make status` or `gcloud builds list`.

Where it fails tells you the blast radius: a failed **migrate** ships nothing
and leaves the previous revision serving; a failed **smoke** means the new
revision is already live and needs a rollback.

## Local

```bash
make -C cloudrun/vihi-app build-native   # host arch — never build amd64 locally, it emulates
make -C cloudrun/vihi-app up             # the whole pack in one container
make check                               # NATS bootstrap is not stale
```

See `DEVELOPMENT.md` in the workspace root for the full dev loop, and
`SERVERLESS_MIGRATION_PLAN.md` for why prod is shaped this way.
