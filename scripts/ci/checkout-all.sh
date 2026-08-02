#!/usr/bin/env bash
# Assemble the workspace the packed vihi-app image builds from.
#
# The Docker build context is the workspace ROOT, because the Dockerfile builds
# every service straight out of its sibling repo. GitHub Actions checks out one
# repo, so CI has to clone the rest. Locally this is just the developer's
# existing working tree and the script is unnecessary.
#
# Canonical repos are `pivot-vihi-*`. The un-prefixed `neosenth/vihi-*` repos on
# GitHub are STALE duplicates — cloning those silently builds old code (and, for
# the gen-SDKs, pins a version that no longer resolves).
#
# Usage:
#   GH_TOKEN=<pat> ./checkout-all.sh <workspace-dir> [ref]
#
# The list below is derived from the Dockerfile's COPY lines. If a service is
# added to the image, add it here too — CI fails at COPY time otherwise.

set -euo pipefail

WORKSPACE="${1:?usage: checkout-all.sh <workspace-dir> [ref]}"
REF="${2:-main}"
ORG="${ORG:-neosenth}"
PREFIX="${REPO_PREFIX:-pivot-}"
: "${GH_TOKEN:?GH_TOKEN must be set (needs read access to the private repos)}"

REPOS=(
  vihi-admin-service
  vihi-admin-web
  vihi-ai-service
  vihi-booking-service
  vihi-chat-service
  vihi-comms-service
  vihi-content-service
  vihi-feed-ml
  vihi-feed-service
  vihi-gateway
  vihi-interaction-service
  vihi-link-service
  vihi-localization-service
  vihi-notification-service
  vihi-search-service
  vihi-user-service
  vihi-verification-service
  vihi-video-service
  vihi-web
)

mkdir -p "$WORKSPACE"

# --depth 1: the image only needs a working tree, never history.
for repo in "${REPOS[@]}"; do
  target="$WORKSPACE/$repo"
  if [ -d "$target/.git" ]; then
    echo "skip $repo (already present)"
    continue
  fi
  echo "clone $repo"
  git clone --depth 1 --branch "$REF" \
    "https://x-access-token:${GH_TOKEN}@github.com/${ORG}/${PREFIX}${repo}.git" \
    "$target" 2>&1 | sed "s/${GH_TOKEN}/***/g"
done

echo "workspace assembled at $WORKSPACE:"
ls -1 "$WORKSPACE"
