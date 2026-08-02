#!/usr/bin/env python3
"""Update services.lock.json from the service repos' published releases.

The ancestor of this script bumped Kustomize image tags in the gitops repo.
Same job, new target: the lockfile that says which per-service image tags the
packed Cloud Run image is assembled from.

The one real difference is worth knowing. The old script trusted a git tag. A
git tag only means someone *started* a release -- the build can still have
failed, in which case pinning that tag produces a packed build that dies on a
`FROM ghcr.io/...` that does not exist. So by default this verifies the image is
actually published before writing it. `--no-verify` skips that if you are
offline or in a hurry.

Usage:
    ./lockfile_update.py                      # show what would change
    ./lockfile_update.py --write              # apply
    ./lockfile_update.py --service user-service --tag v0.0.107 --write
    ./lockfile_update.py --write --no-verify  # skip the ghcr existence check

Needs `git` and, for verification, `gh` (authenticated). Stdlib only.
"""

from __future__ import annotations

import argparse
import json
import re
import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
LOCKFILE = HERE.parent / "cloudrun" / "vihi-app" / "services.lock.json"
ORG = "neosenth"

SEMVER = re.compile(r"^v(\d+)\.(\d+)\.(\d+)$")


def repo_for(service: str) -> str:
    """Lockfile key -> GitHub repo / GHCR package name.

    They differ only by the `vihi-` prefix, which the packed Dockerfile's ARG
    names also drop. Verified exact for all 19 services.
    """
    return f"vihi-{service}"


def run(cmd: list[str]) -> str:
    return subprocess.run(cmd, capture_output=True, text=True, check=False).stdout


def latest_tag(repo: str) -> str | None:
    """Newest v*.*.* tag on the remote, by version order rather than string order."""
    out = run(["git", "ls-remote", "--tags", f"git@github.com:{ORG}/{repo}.git"])
    versions = []
    for line in out.splitlines():
        # refs/tags/v1.2.3 and the ^{} peeled variant
        name = line.rsplit("/", 1)[-1].removesuffix("^{}")
        m = SEMVER.match(name)
        if m:
            versions.append((tuple(int(g) for g in m.groups()), name))
    if not versions:
        return None
    return max(versions)[1]


def image_published(repo: str, tag: str) -> bool:
    """Is that tag actually a published package version on ghcr.io?

    A tag whose build failed is the failure this guards against: the packed
    build would fail late, on a FROM that cannot be pulled.
    """
    out = run(
        [
            "gh", "api", "--paginate",
            f"orgs/{ORG}/packages/container/{repo}/versions",
            "--jq", ".[].metadata.container.tags[]",
        ]
    )
    return tag in out.split()


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--write", action="store_true", help="apply changes (default: dry run)")
    ap.add_argument("--service", help="only this service (lockfile key, e.g. user-service)")
    ap.add_argument("--tag", help="pin this exact tag instead of discovering the latest")
    ap.add_argument("--no-verify", action="store_true", help="skip the ghcr.io existence check")
    args = ap.parse_args()

    lock = json.loads(LOCKFILE.read_text())
    services: dict[str, str] = lock["services"]

    if args.service and args.service not in services:
        print(f"error: '{args.service}' is not in {LOCKFILE.name}.", file=sys.stderr)
        print("Add it there AND add a matching ARG/FROM/COPY to Dockerfile.assembly.", file=sys.stderr)
        return 2
    if args.tag and not args.service:
        print("error: --tag requires --service", file=sys.stderr)
        return 2

    targets = [args.service] if args.service else sorted(services)
    changes: list[tuple[str, str, str]] = []
    problems: list[str] = []

    for svc in targets:
        current = services[svc]
        repo = repo_for(svc)
        newest = args.tag or latest_tag(repo)

        if newest is None:
            problems.append(f"{svc}: no v*.*.* tags on {repo}")
            continue
        if newest == current:
            continue
        if not args.no_verify and not image_published(repo, newest):
            problems.append(
                f"{svc}: {repo} is tagged {newest} but no such image on ghcr.io "
                f"(build failed or still running) — not pinning"
            )
            continue
        changes.append((svc, current, newest))

    width = max((len(s) for s, _, _ in changes), default=0)
    for svc, old, new in changes:
        print(f"  {svc:<{width}}  {old} -> {new}")
    for p in problems:
        print(f"  ! {p}")

    if not changes:
        print("lockfile is up to date." if not problems else "no changes applied.")
        return 1 if problems else 0

    if not args.write:
        print(f"\n{len(changes)} change(s). Re-run with --write to apply.")
        return 0

    for svc, _, new in changes:
        services[svc] = new
    LOCKFILE.write_text(json.dumps(lock, indent=2) + "\n")
    print(f"\nwrote {LOCKFILE}")
    print("next: commit it, then")
    print("  gh workflow run deploy-vihi-app --field tag=pack-$(date +%Y%m%d-%H%M)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
