# vihi-app packed image — build / run helpers.
#
# The docker build context is the WORKSPACE ROOT (three levels up), because the
# Dockerfile builds every service straight from its sibling repo.

SHELL       := /bin/bash
HERE        := $(patsubst %/,%,$(dir $(abspath $(lastword $(MAKEFILE_LIST)))))
ROOT        := $(abspath $(HERE)/../../..)
REL         := B-vihi-platform-ops/cloudrun/vihi-app

IMAGE       ?= vihi-app
TAG         ?= dev
# Cloud Run is x86-64 only. Override with PLATFORM= (empty) to build natively
# for a quick local smoke test on an arm64 laptop.
PLATFORM    ?= linux/amd64
REGISTRY    ?= asia-southeast1-docker.pkg.dev/vihi-prod/vihi
NETRC       ?= $(HERE)/.netrc.build
ENV_FILE    ?= $(HERE)/env/runtime.env

PLATFORM_FLAG := $(if $(PLATFORM),--platform $(PLATFORM),)
comma := ,

.PHONY: help
help:
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
	  awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

# --- private module auth ----------------------------------------------------
# Every Go module needs github.com/neosenth/vihi-gen-go and both Python services
# need vihi-gen-python. Both are PRIVATE, so they need the token below, which is
# passed as a BuildKit secret (--secret id=netrc) and never enters a layer.
$(NETRC):
	@set -euo pipefail; \
	tok="$${GH_REPO_PAT:-}"; \
	if [ -z "$$tok" ] && command -v gh >/dev/null 2>&1; then tok="$$(gh auth token)"; fi; \
	if [ -z "$$tok" ]; then \
	  echo "ERROR: set GH_REPO_PAT or run 'gh auth login' (need repo scope)" >&2; exit 1; \
	fi; \
	umask 077; printf 'machine github.com login x-access-token password %s\n' "$$tok" > $(NETRC); \
	echo "wrote $(NETRC)"

.PHONY: netrc
netrc: $(NETRC) ## Generate the BuildKit netrc secret from gh/GH_REPO_PAT

.PHONY: clean-netrc
clean-netrc: ## Remove the generated netrc secret
	@rm -f $(NETRC)

# --- supervisor -------------------------------------------------------------
.PHONY: supervisor
supervisor: ## Build + vet the supervisor locally
	cd $(HERE)/supervisor && gofmt -l . && go vet ./... && go build -o /tmp/vihi-supervisor .

.PHONY: processes
processes: supervisor ## Print the resolved process table
	MODE=list /tmp/vihi-supervisor

# --- image ------------------------------------------------------------------
.PHONY: build
build: $(NETRC) ## Build the packed image (context = workspace root)
	cd $(ROOT) && DOCKER_BUILDKIT=1 docker build \
	  -f $(REL)/Dockerfile \
	  $(PLATFORM_FLAG) \
	  --secret id=netrc,src=$(NETRC) \
	  --progress=plain \
	  -t $(IMAGE):$(TAG) .

.PHONY: build-native
build-native: ## Build for the host architecture (fast local smoke test)
	$(MAKE) build PLATFORM=

# FALLBACK ONLY (see README "Known gaps" #0 — the missing-tag blocker is
# RESOLVED). Serves Go modules from the host module cache instead of
# github.com; only works if this
# host already downloaded github.com/neosenth/vihi-gen-go@<pinned version>, so it
# is useless in CI/clean rooms. Prefer plain `make build`.
GOMODPROXY ?= $(shell go env GOMODCACHE)/cache/download

.PHONY: build-offline
build-offline: $(NETRC) ## FALLBACK: build using the host Go module cache as a proxy
	cd $(ROOT) && DOCKER_BUILDKIT=1 docker build \
	  -f $(REL)/Dockerfile \
	  $(PLATFORM_FLAG) \
	  --secret id=netrc,src=$(NETRC) \
	  --build-context gomodproxy=$(GOMODPROXY) \
	  --build-arg GOPROXY_LIST=file:///gomodproxy,https://proxy.golang.org,direct \
	  --build-arg GONOPROXY_ARG=none \
	  --progress=plain \
	  -t $(IMAGE):$(TAG) .

.PHONY: go-binaries
go-binaries: $(NETRC) ## Compile every Go service only, into ./out/ (fast check)
	cd $(ROOT) && DOCKER_BUILDKIT=1 docker build \
	  -f $(REL)/Dockerfile \
	  $(PLATFORM_FLAG) \
	  --target go-binaries \
	  --secret id=netrc,src=$(NETRC) \
	  $(if $(OFFLINE),--build-context gomodproxy=$(GOMODPROXY) --build-arg GOPROXY_LIST=file:///gomodproxy$(comma)https://proxy.golang.org$(comma)direct --build-arg GONOPROXY_ARG=none,) \
	  --progress=plain \
	  -o type=local,dest=$(HERE)/out .

.PHONY: caddy-validate
caddy-validate: ## Validate the Caddyfile with the caddy image
	docker run --rm -v $(HERE)/Caddyfile:/etc/caddy/Caddyfile:ro caddy:2-alpine \
	  caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile

# --- run --------------------------------------------------------------------
$(ENV_FILE):
	@echo "ERROR: $(ENV_FILE) missing. cp env/runtime.env.tmpl env/runtime.env and fill it in." >&2; exit 1

.PHONY: up
up: $(ENV_FILE) ## Run the packed container locally via docker compose
	cd $(HERE) && IMAGE=$(IMAGE) TAG=$(TAG) docker compose -f docker-compose.local.yaml up

.PHONY: down
down: ## Stop the local container
	cd $(HERE) && docker compose -f docker-compose.local.yaml down -v

.PHONY: run
run: $(ENV_FILE) ## docker run the packed container (no compose)
	docker run --rm -it -p 8080:8080 --env-file $(ENV_FILE) $(IMAGE):$(TAG)

.PHONY: migrate
migrate: $(ENV_FILE) ## Run MODE=migrate against the configured database
	docker run --rm -it --env-file $(ENV_FILE) -e MODE=migrate $(IMAGE):$(TAG)

.PHONY: shell
shell: ## Open a shell inside the image
	docker run --rm -it --entrypoint /bin/bash $(IMAGE):$(TAG)

# --- registry ---------------------------------------------------------------
.PHONY: push
push: ## Tag + push to Artifact Registry
	docker tag $(IMAGE):$(TAG) $(REGISTRY)/$(IMAGE):$(TAG)
	docker push $(REGISTRY)/$(IMAGE):$(TAG)

# --- deploy -----------------------------------------------------------------
# Cloud Build does the whole pipeline (assemble -> migrate -> deploy -> smoke),
# so this only has to submit and, by default, stream the log back. Nothing sits
# blocking a CI runner just to watch a remote build.
#
#   make deploy              # submit and follow
#   make deploy ASYNC=1      # submit and return immediately
#   make deploy MODE=compile # rebuild from source instead of assembling
#   make deploy SKIP_MIGRATIONS=1
DEPLOY_TAG       ?= pack-$(shell date +%Y%m%d-%H%M)
MODE             ?= assembly
SKIP_MIGRATIONS  ?=
ASYNC            ?=
PROJECT          ?= vihi-prod

CB_CONFIG := $(if $(filter compile,$(MODE)),$(REL)/cloudbuild.yaml,$(REL)/cloudbuild.assembly.yaml)
CB_SUBS   := _TAG=$(DEPLOY_TAG)$(if $(SKIP_MIGRATIONS),$(comma)_SKIP_MIGRATIONS=true)

.PHONY: deploy
deploy: ## Build + migrate + deploy + smoke via Cloud Build (MODE=assembly|compile)
	@echo "mode=$(MODE) tag=$(DEPLOY_TAG)"
	@cd $(ROOT) && id=$$(gcloud builds submit --async \
	  --config $(CB_CONFIG) \
	  --substitutions=$(CB_SUBS) \
	  --project $(PROJECT) \
	  --format='value(id)' \
	  . ) && \
	printf '\n  build   %s\n  console https://console.cloud.google.com/cloud-build/builds/%s?project=$(PROJECT)\n  stream  gcloud builds log --stream %s --project $(PROJECT)\n\n' "$$id" "$$id" "$$id" && \
	if [ -z "$(ASYNC)" ]; then \
	  gcloud builds log --stream "$$id" --project $(PROJECT); \
	else \
	  echo "submitted (ASYNC=1) — not waiting."; \
	fi

.PHONY: deploy-status
deploy-status: ## Show the most recent Cloud Build and the live revision
	@gcloud builds list --project $(PROJECT) --limit 1 \
	  --format="table(id.slice(:8),status,substitutions._TAG)"
	@gcloud run services describe vihi-app --region asia-southeast1 --project $(PROJECT) \
	  --format="value('live: '.concat(status.traffic[0].revisionName))"
