.PHONY: tree check repos lock secrets install verify upgrade

ENV ?= dev
COMPONENT ?=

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
	@test -f scripts/helm-repos.sh
	@test -f scripts/ensure-namespaces.sh
	@test -f scripts/apply-gateway-manifests.sh
	@test -f scripts/apply-observability-manifests.sh
	@test -f scripts/install-env.sh
	@test -f environments/$(ENV)/chart-versions.env
	@echo "OK"

repos:
	@./scripts/helm-repos.sh

lock:
	@./scripts/lock-chart-versions.sh "$(ENV)"

install:
	@./scripts/install-env.sh "$(ENV)"

secrets:
	@./scripts/apply-secrets.sh "$(ENV)"

verify:
	@./scripts/verify-env.sh "$(ENV)"

upgrade:
	@test -n "$(COMPONENT)" || (echo "Set COMPONENT=<name>"; exit 1)
	@./scripts/upgrade-component.sh "$(ENV)" "$(COMPONENT)"
