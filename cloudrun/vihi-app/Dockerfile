# syntax=docker/dockerfile:1.7
#
# vihi-app — the process-packed Cloud Run image (SERVERLESS_MIGRATION_PLAN Phase 1.3).
#
# BUILD CONTEXT IS THE WORKSPACE ROOT (the directory that contains vihi-gateway/,
# vihi-user-service/, … and B-vihi-platform-ops/). Invoke it as:
#
#   cd <workspace-root>
#   gh auth token > /tmp/gh_token           # or use the CI GH_REPO_PAT
#   printf 'machine github.com login x-access-token password %s\n' "$(cat /tmp/gh_token)" > /tmp/netrc
#   DOCKER_BUILDKIT=1 docker build \
#       -f B-vihi-platform-ops/cloudrun/vihi-app/Dockerfile \
#       --secret id=netrc,src=/tmp/netrc \
#       --platform linux/amd64 \
#       -t vihi-app:dev .
#
# (`make build` in B-vihi-platform-ops/cloudrun/vihi-app does all of the above.)
#
# The netrc secret is required: every Go module depends on the PRIVATE
# github.com/neosenth/vihi-gen-go, and both Python services depend on the
# private github.com/neosenth/vihi-gen-python.
#
# REPO NAMES: the canonical GitHub repos are neosenth/pivot-vihi-*; the
# un-prefixed neosenth/vihi-* repos are STALE duplicates (they stop at
# v0.0.189). The gen-go MODULE PATH deliberately stays
# github.com/neosenth/vihi-gen-go — the pivot repo declares that path — so the
# Go stages rewrite the fetch URL with `git config insteadOf` (see `gobase`).
# Python needs no rewrite: the poetry.lock git URL already names the pivot repo.
# In both cases auth comes from the netrc BuildKit secret, which is mounted
# per-RUN and never lands in a layer. NEVER bake a token into an ARG/ENV/COPY.

ARG GO_IMAGE=golang:1.25.6-alpine3.23
# Escape hatch for the "missing gen SDK tag" problem (see README): point Go at a
# seeded local module cache. Default = the public proxy, i.e. normal behaviour.
ARG GOPROXY_LIST=https://proxy.golang.org,direct
# GOPRIVATE implies GONOPROXY, which makes the private modules bypass *every*
# proxy — including a seeded file:// one. Set GONOPROXY_ARG=none to disable that.
ARG GONOPROXY_ARG=
ARG PY_IMAGE=python:3.12-slim-bookworm
ARG NODE_IMAGE=node:22-bookworm-slim

# =============================================================================
# Go builders — one stage per service so a single-service change only rebuilds
# that stage. Go cross-compiles, so these run on the BUILD platform and emit
# TARGETARCH binaries (no QEMU).
# =============================================================================
# Overridden by `--build-context gomodproxy=<host GOMODCACHE>/cache/download`;
# empty by default so nothing changes.
FROM scratch AS gomodproxy

FROM --platform=$BUILDPLATFORM ${GO_IMAGE} AS gobase
RUN apk add --no-cache git ca-certificates tzdata
ARG TARGETARCH
ARG GOPROXY_LIST
ARG GONOPROXY_ARG
ENV GOPROXY=${GOPROXY_LIST} \
    GONOPROXY=${GONOPROXY_ARG} \
    CGO_ENABLED=0 \
    GOOS=linux \
    GOARCH=${TARGETARCH} \
    GOFLAGS=-buildvcs=false \
    GOPRIVATE=github.com/neosenth/* \
    GONOSUMDB=github.com/neosenth/* \
    GONOSUMCHECK=1
# Module path github.com/neosenth/vihi-gen-go lives in the neosenth/pivot-vihi-gen-go
# repo. Rewrite it here (token-free, safe to bake) so the build never depends on
# the host's git config; auth still comes from the netrc secret.
RUN git config --global \
      url."https://github.com/neosenth/pivot-vihi-gen-go".insteadOf \
      "https://github.com/neosenth/vihi-gen-go"
WORKDIR /src

# --- golang-migrate CLI (public module, no netrc needed) ---------------------
FROM gobase AS build-migrate-cli
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    GOPRIVATE= go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@v4.19.1 \
 && mkdir -p /out && cp /go/bin/${GOOS}_${GOARCH}/migrate /out/migrate 2>/dev/null || cp /go/bin/migrate /out/migrate

# --- supervisor (this repo, stdlib only) -------------------------------------
FROM gobase AS build-supervisor
COPY B-vihi-platform-ops/cloudrun/vihi-app/supervisor/ ./
RUN --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-w -s" -o /out/supervisor .

# --- one stage per Go service ------------------------------------------------
FROM gobase AS build-gateway
COPY vihi-gateway/go.mod vihi-gateway/go.sum ./
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    --mount=type=bind,from=gomodproxy,target=/gomodproxy \
    --mount=type=cache,target=/go/pkg/mod go mod download
COPY vihi-gateway/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-w -s" -o /out/server ./cmd/server

FROM gobase AS build-user
COPY vihi-user-service/go.mod vihi-user-service/go.sum ./
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    --mount=type=bind,from=gomodproxy,target=/gomodproxy \
    --mount=type=cache,target=/go/pkg/mod go mod download
COPY vihi-user-service/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-w -s" -o /out/server ./cmd/server

FROM gobase AS build-video
COPY vihi-video-service/go.mod vihi-video-service/go.sum ./
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    --mount=type=bind,from=gomodproxy,target=/gomodproxy \
    --mount=type=cache,target=/go/pkg/mod go mod download
COPY vihi-video-service/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-w -s" -o /out/server ./cmd/server

FROM gobase AS build-interaction
COPY vihi-interaction-service/go.mod vihi-interaction-service/go.sum ./
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    --mount=type=bind,from=gomodproxy,target=/gomodproxy \
    --mount=type=cache,target=/go/pkg/mod go mod download
COPY vihi-interaction-service/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-w -s" -o /out/server ./cmd/server

FROM gobase AS build-chat
COPY vihi-chat-service/go.mod vihi-chat-service/go.sum ./
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    --mount=type=bind,from=gomodproxy,target=/gomodproxy \
    --mount=type=cache,target=/go/pkg/mod go mod download
COPY vihi-chat-service/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-w -s" -o /out/server ./cmd/server

FROM gobase AS build-search
COPY vihi-search-service/go.mod vihi-search-service/go.sum ./
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    --mount=type=bind,from=gomodproxy,target=/gomodproxy \
    --mount=type=cache,target=/go/pkg/mod go mod download
COPY vihi-search-service/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-w -s" -o /out/server ./cmd/server

FROM gobase AS build-feed
COPY vihi-feed-service/go.mod vihi-feed-service/go.sum ./
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    --mount=type=bind,from=gomodproxy,target=/gomodproxy \
    --mount=type=cache,target=/go/pkg/mod go mod download
COPY vihi-feed-service/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-w -s" -o /out/server ./cmd/server

FROM gobase AS build-notification
COPY vihi-notification-service/go.mod vihi-notification-service/go.sum ./
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    --mount=type=bind,from=gomodproxy,target=/gomodproxy \
    --mount=type=cache,target=/go/pkg/mod go mod download
COPY vihi-notification-service/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-w -s" -o /out/server ./cmd/server

FROM gobase AS build-link
COPY vihi-link-service/go.mod vihi-link-service/go.sum ./
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    --mount=type=bind,from=gomodproxy,target=/gomodproxy \
    --mount=type=cache,target=/go/pkg/mod go mod download
COPY vihi-link-service/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-w -s" -o /out/server ./cmd/server

FROM gobase AS build-booking
COPY vihi-booking-service/go.mod vihi-booking-service/go.sum ./
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    --mount=type=bind,from=gomodproxy,target=/gomodproxy \
    --mount=type=cache,target=/go/pkg/mod go mod download
COPY vihi-booking-service/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-w -s" -o /out/server ./cmd/server

FROM gobase AS build-content
COPY vihi-content-service/go.mod vihi-content-service/go.sum ./
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    --mount=type=bind,from=gomodproxy,target=/gomodproxy \
    --mount=type=cache,target=/go/pkg/mod go mod download
COPY vihi-content-service/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-w -s" -o /out/server ./cmd/server

FROM gobase AS build-verification
COPY vihi-verification-service/go.mod vihi-verification-service/go.sum ./
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    --mount=type=bind,from=gomodproxy,target=/gomodproxy \
    --mount=type=cache,target=/go/pkg/mod go mod download
COPY vihi-verification-service/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-w -s" -o /out/server ./cmd/server

FROM gobase AS build-admin
COPY vihi-admin-service/go.mod vihi-admin-service/go.sum ./
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    --mount=type=bind,from=gomodproxy,target=/gomodproxy \
    --mount=type=cache,target=/go/pkg/mod go mod download
COPY vihi-admin-service/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-w -s" -o /out/server ./cmd/server

# localization ships TWO binaries (server + worker)
FROM gobase AS build-localization
COPY vihi-localization-service/go.mod vihi-localization-service/go.sum ./
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    --mount=type=bind,from=gomodproxy,target=/gomodproxy \
    --mount=type=cache,target=/go/pkg/mod go mod download
COPY vihi-localization-service/ ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags="-w -s" -o /out/localization-server ./cmd/server && \
    go build -ldflags="-w -s" -o /out/localization-worker ./cmd/worker

# --- validation target: every Go binary, nothing else ------------------------
#     docker build --target go-binaries -o type=local,dest=/tmp/vihi-bins .
FROM scratch AS go-binaries
COPY --from=build-supervisor   /out/supervisor          /supervisor
COPY --from=build-migrate-cli  /out/migrate             /migrate
COPY --from=build-gateway      /out/server              /gateway
COPY --from=build-user         /out/server              /user-service
COPY --from=build-video        /out/server              /video-service
COPY --from=build-interaction  /out/server              /interaction-service
COPY --from=build-chat         /out/server              /chat-service
COPY --from=build-search       /out/server              /search-service
COPY --from=build-feed         /out/server              /feed-service
COPY --from=build-notification /out/server              /notification-service
COPY --from=build-link         /out/server              /link-service
COPY --from=build-booking      /out/server              /booking-service
COPY --from=build-content      /out/server              /content-service
COPY --from=build-verification /out/server              /verification-service
COPY --from=build-admin        /out/server              /admin-service
COPY --from=build-localization /out/localization-server /localization-server
COPY --from=build-localization /out/localization-worker /localization-worker

# =============================================================================
# Python builders — one venv per service so their site-packages never collide.
#
# Both poetry.lock files pin `vihi-api` to the git source
# https://github.com/neosenth/pivot-vihi-gen-python.git@v0.0.214 (the canonical
# pivot repo — no URL rewrite needed here). It is PRIVATE, so `poetry install`
# still needs the netrc BuildKit secret mounted on each RUN below.
# =============================================================================
FROM ${PY_IMAGE} AS pybase
RUN apt-get update && apt-get install -y --no-install-recommends \
        git build-essential ca-certificates \
 && rm -rf /var/lib/apt/lists/*
RUN pip install --no-cache-dir poetry==2.3.1
ENV POETRY_VIRTUALENVS_CREATE=false \
    POETRY_NO_INTERACTION=1 \
    PIP_DISABLE_PIP_VERSION_CHECK=1

FROM pybase AS build-ai
WORKDIR /build
COPY vihi-ai-service/pyproject.toml vihi-ai-service/poetry.lock ./
RUN python -m venv /opt/venv/ai
ENV VIRTUAL_ENV=/opt/venv/ai PATH=/opt/venv/ai/bin:$PATH
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    poetry install --no-root --only main

FROM pybase AS build-feedml
WORKDIR /build
COPY vihi-feed-ml/pyproject.toml vihi-feed-ml/poetry.lock ./
RUN python -m venv /opt/venv/feed-ml
ENV VIRTUAL_ENV=/opt/venv/feed-ml PATH=/opt/venv/feed-ml/bin:$PATH
RUN --mount=type=secret,id=netrc,target=/root/.netrc \
    poetry install --no-root --only main

# =============================================================================
# Node builders
# =============================================================================
FROM ${NODE_IMAGE} AS build-vihi-web
WORKDIR /build
ENV NEXT_TELEMETRY_DISABLED=1
COPY vihi-web/package.json vihi-web/package-lock.json ./
RUN npm ci
COPY vihi-web/ ./
RUN npm run build

FROM ${NODE_IMAGE} AS build-admin-web
WORKDIR /build
COPY vihi-admin-web/package.json vihi-admin-web/package-lock.json ./
RUN npm ci
COPY vihi-admin-web/ ./
RUN npm run build

FROM ${NODE_IMAGE} AS build-comms
WORKDIR /build
COPY vihi-comms-service/package.json vihi-comms-service/package-lock.json ./
RUN npm ci
COPY vihi-comms-service/ ./
RUN npm run build
# production-only dependency tree for the runtime image
RUN rm -rf node_modules && npm ci --omit=dev && npm cache clean --force

# =============================================================================
# Prebuilt third-party binaries (all static Go binaries except valkey, which is
# taken from the DEBIAN valkey image so it matches the final image's glibc).
# =============================================================================
FROM caddy:2-alpine AS caddybin
FROM nats:2.11-alpine AS natsbin
FROM natsio/nats-box:0.18.0 AS natsboxbin
FROM valkey/valkey:8-bookworm AS valkeybin
FROM ${NODE_IMAGE} AS nodebin

# --- GeoIP City Lite (gateway needs it; k8s downloaded it in an initContainer)
FROM ${PY_IMAGE} AS geoip
ARG GEOIP_DOWNLOAD=1
RUN apt-get update && apt-get install -y --no-install-recommends curl ca-certificates && rm -rf /var/lib/apt/lists/*
RUN mkdir -p /out && \
    if [ "$GEOIP_DOWNLOAD" = "1" ]; then \
      for m in $(date -u +%Y-%m) $(date -u -d '1 month ago' +%Y-%m); do \
        if curl -fsSL "https://download.db-ip.com/free/dbip-city-lite-${m}.mmdb.gz" -o /tmp/db.gz; then \
          gunzip -c /tmp/db.gz > /out/dbip-city-lite.mmdb && printf '%s\n' "$m" > /out/dbip-city-lite.version && break; \
        fi; \
      done; \
    fi; \
    ls -l /out || true

# =============================================================================
# Final image
# =============================================================================
FROM ${PY_IMAGE} AS final

# postgresql-client: migrate mode (extensions + vihi-web init.sql)
# lib*: shared objects the Debian valkey-server binary links against
RUN apt-get update && apt-get install -y --no-install-recommends \
        ca-certificates tzdata postgresql-client \
        libssl3 libsystemd0 libcap2 libgcrypt20 liblzma5 libzstd1 liblz4-1 \
 && rm -rf /var/lib/apt/lists/* \
 && groupadd -g 1001 vihi && useradd -u 1001 -g 1001 -m -s /usr/sbin/nologin vihi

# --- third-party binaries ----------------------------------------------------
COPY --from=caddybin  /usr/bin/caddy               /usr/local/bin/caddy
COPY --from=natsbin   /usr/local/bin/nats-server   /usr/local/bin/nats-server
COPY --from=natsboxbin /usr/local/bin/nats         /usr/local/bin/nats
COPY --from=valkeybin /usr/local/bin/valkey-server /usr/local/bin/valkey-server
COPY --from=build-migrate-cli /out/migrate         /usr/local/bin/migrate
COPY --from=nodebin   /usr/local/bin/node          /usr/local/bin/node
COPY --from=build-supervisor  /out/supervisor      /usr/local/bin/supervisor

# --- Go services -------------------------------------------------------------
COPY --from=build-gateway      /out/server /app/gateway/server
COPY --from=build-user         /out/server /app/user-service/server
COPY vihi-user-service/migrations          /app/user-service/migrations
COPY --from=build-video        /out/server /app/video-service/server
COPY vihi-video-service/migrations         /app/video-service/migrations
COPY --from=build-interaction  /out/server /app/interaction-service/server
COPY vihi-interaction-service/migrations   /app/interaction-service/migrations
COPY --from=build-chat         /out/server /app/chat-service/server
COPY vihi-chat-service/migrations          /app/chat-service/migrations
COPY --from=build-search       /out/server /app/search-service/server
COPY --from=build-feed         /out/server /app/feed-service/server
COPY vihi-feed-service/migrations          /app/feed-service/migrations
COPY --from=build-notification /out/server /app/notification-service/server
COPY vihi-notification-service/migrations  /app/notification-service/migrations
COPY --from=build-link         /out/server /app/link-service/server
COPY vihi-link-service/migrations          /app/link-service/migrations
# link-service resolves ./public relative to its CWD (/app/link-service)
COPY vihi-link-service/public              /app/link-service/public
COPY --from=build-booking      /out/server /app/booking-service/server
COPY vihi-booking-service/migrations       /app/booking-service/migrations
COPY --from=build-content      /out/server /app/content-service/server
COPY vihi-content-service/migrations       /app/content-service/migrations
COPY --from=build-verification /out/server /app/verification-service/server
COPY vihi-verification-service/migrations  /app/verification-service/migrations
COPY --from=build-admin        /out/server /app/admin-service/server
COPY vihi-admin-service/migrations         /app/admin-service/migrations
COPY --from=build-localization /out/localization-server /app/localization-service/localization-server
COPY --from=build-localization /out/localization-worker /app/localization-service/localization-worker
COPY vihi-localization-service/migrations  /app/localization-service/migrations

# --- Python services ---------------------------------------------------------
COPY --from=build-ai     /opt/venv/ai      /opt/venv/ai
COPY vihi-ai-service/app         /opt/ai-service/app
COPY vihi-ai-service/scripts     /opt/ai-service/scripts
COPY vihi-ai-service/migrations  /opt/ai-service/migrations
COPY vihi-ai-service/pyproject.toml /opt/ai-service/pyproject.toml

COPY --from=build-feedml /opt/venv/feed-ml /opt/venv/feed-ml
COPY vihi-feed-ml/app            /opt/feed-ml/app
COPY vihi-feed-ml/scripts        /opt/feed-ml/scripts
COPY vihi-feed-ml/migrations     /opt/feed-ml/migrations
COPY vihi-feed-ml/alembic.ini    /opt/feed-ml/alembic.ini
COPY vihi-feed-ml/pyproject.toml /opt/feed-ml/pyproject.toml

# --- Node services -----------------------------------------------------------
COPY --from=build-vihi-web  /build/.next/standalone /opt/vihi-web
COPY --from=build-vihi-web  /build/.next/static     /opt/vihi-web/.next/static
COPY --from=build-vihi-web  /build/public           /opt/vihi-web/public
COPY vihi-web/init.sql                              /opt/vihi-web/init.sql
# src/lib/blog reads process.cwd()/content/blog at request time; Next's file
# tracer does not carry it into .next/standalone.
COPY vihi-web/content                               /opt/vihi-web/content

COPY --from=build-comms /build/dist         /opt/comms-service/dist
COPY --from=build-comms /build/node_modules /opt/comms-service/node_modules
COPY vihi-comms-service/package.json        /opt/comms-service/package.json

# admin-web is a static SPA: caddy serves it directly (nginx dropped, its
# proxy rules moved into the Caddyfile).
COPY --from=build-admin-web /build/dist /srv/admin-web

# --- edge + supervisor assets ------------------------------------------------
COPY B-vihi-platform-ops/cloudrun/vihi-app/Caddyfile /etc/caddy/Caddyfile
COPY B-vihi-platform-ops/cloudrun/vihi-app/docker/nats.conf /etc/nats/nats.conf
COPY B-vihi-platform-ops/cloudrun/vihi-app/nats/     /app/nats/
COPY --from=geoip /out/ /var/lib/geoip/

RUN mkdir -p /tmp/nats /tmp/caddy && chown -R vihi:vihi /tmp/nats /tmp/caddy /app/nats \
 && chmod -R a+rX /app /opt /srv /var/lib/geoip \
 && (chmod +x /app/nats/*.sh 2>/dev/null || true)

ENV MODE=serve \
    PORT=8080 \
    PYTHONUNBUFFERED=1 \
    PATH="/usr/local/bin:${PATH}"

USER vihi
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/supervisor"]
