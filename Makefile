.PHONY: tree check repos lock secrets flux-bootstrap install verify upgrade developer-rbac developer-token developer-kubeconfig configure-contexts context-dev context-prod current-context parity-preflight prod-preflight

ENV ?= dev
COMPONENT ?=
DURATION ?= 24h
KUBECONFIG_OUTPUT ?= developer-kubeconfig.yaml
KUBECONFIG_DURATION ?= 8h

tree:
	@echo "vihi-platform-ops (helm-only)"
	@echo "  docs/"
	@echo "  environments/dev"
	@echo "  environments/prod"
	@echo "  scripts/"

check:
	@echo "Validating required files..."
	@test -f README.md
	@test -f docs/OPERATIONS.md
	@test -f scripts/configure-kubecontexts.sh
	@test -f scripts/context-settings.sh
	@test -f scripts/parity-preflight.sh
	@test -f scripts/require-context.sh
	@test -f scripts/use-context.sh
	@test -f scripts/helm-repos.sh
	@test -f scripts/ensure-namespaces.sh
	@test -f scripts/apply-gateway-manifests.sh
	@test -f scripts/apply-observability-manifests.sh
	@test -f scripts/apply-flux-bootstrap.sh
	@test -f scripts/apply-netbird-manifests.sh
	@test -f scripts/apply-ops-tools-manifests.sh
	@test -f scripts/apply-developer-rbac.sh
	@test -f scripts/install-env.sh
	@test -f environments/$(ENV)/chart-versions.env
	@test -f environments/$(ENV)/flux-bootstrap/gitops-sync.yaml
	@test -f environments/$(ENV)/secrets/flux-bootstrap.enc.yaml
	@echo "OK"

repos:
	@./scripts/helm-repos.sh

configure-contexts:
	@./scripts/configure-kubecontexts.sh

context-dev:
	@./scripts/use-context.sh dev

context-prod:
	@./scripts/use-context.sh prod

current-context:
	@kubectl config current-context

parity-preflight:
	@./scripts/parity-preflight.sh

prod-preflight:
	@./scripts/require-context.sh prod
	@./scripts/parity-preflight.sh
	@sops -d environments/prod/secrets/platform-secrets.enc.yaml >/dev/null
	@if [ "$${VALIDATE_CLOUDFLARE_TOKEN:-false}" = "true" ]; then ./scripts/validate-cloudflare-token.sh prod; else echo "Skipping Cloudflare token validation. Set VALIDATE_CLOUDFLARE_TOKEN=true to enable."; fi
	@echo "prod preflight passed"

lock:
	@./scripts/lock-chart-versions.sh "$(ENV)"

install:
	@./scripts/install-env.sh "$(ENV)"

secrets:
	@./scripts/apply-secrets.sh "$(ENV)"

flux-bootstrap:
	@./scripts/apply-flux-bootstrap.sh "$(ENV)"

verify:
	@./scripts/verify-env.sh "$(ENV)"

upgrade:
	@test -n "$(COMPONENT)" || (echo "Set COMPONENT=<name>"; exit 1)
	@./scripts/upgrade-component.sh "$(ENV)" "$(COMPONENT)"

developer-rbac:
	@./scripts/apply-developer-rbac.sh "$(ENV)"

developer-token:
	@kubectl create token developer -n ambassador --duration="$(DURATION)"

developer-kubeconfig:
	@./scripts/create-developer-kubeconfig.sh "$(KUBECONFIG_OUTPUT)" "$(KUBECONFIG_DURATION)"
