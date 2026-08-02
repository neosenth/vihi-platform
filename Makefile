# vihi-platform — how the ViHi platform is composed and shipped.
#
# This repo used to drive a Kubernetes cluster (Helm values, Flux bootstrap,
# CNPG, kubecontexts). That is all gone: prod is one scale-to-zero Cloud Run
# service. What lives here now is the packed application itself
# (cloudrun/vihi-app: supervisor, Caddy routing, NATS definitions, the image
# definition) plus the CI that ships it.
#
# The interesting targets are in cloudrun/vihi-app/Makefile:
#   make -C cloudrun/vihi-app deploy         build + migrate + deploy + smoke
#   make -C cloudrun/vihi-app deploy-status  last build + live revision
#   make -C cloudrun/vihi-app up             run the whole pack locally

.PHONY: help
help: ## Show available targets
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
	  awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

.PHONY: deploy
deploy: ## Ship the current lockfile (delegates to cloudrun/vihi-app)
	@$(MAKE) -C cloudrun/vihi-app deploy

.PHONY: status
status: ## Last Cloud Build + the live Cloud Run revision
	@$(MAKE) -C cloudrun/vihi-app deploy-status

.PHONY: lock
lock: ## Show which service tags would be picked up (dry run)
	@./scripts/lockfile_update.py

.PHONY: lock-write
lock-write: ## Bump services.lock.json to the newest published images
	@./scripts/lockfile_update.py --write

.PHONY: nats
nats: ## Regenerate the NATS bootstrap from the vendored definitions
	@cd cloudrun/vihi-app/nats && python3 generate_bootstrap.py

.PHONY: check
check: ## Verify the NATS bootstrap is not stale
	@cd cloudrun/vihi-app/nats && python3 generate_bootstrap.py --check
