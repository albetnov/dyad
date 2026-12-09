#!/usr/bin/env bash
# Tag and push a release with a committed Dyad release plan.
#
# CI runs the full verification suite for the pushed tag before GoReleaser
# publishes the GitHub release. Update the release document after publication.
set -euo pipefail

usage() {
	printf 'usage: %s vX.Y.Z\n' "$(basename -- "$0")" >&2
	exit 2
}

[[ $# -eq 1 ]] || usage
tag="$1"

if [[ ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z][0-9A-Za-z.-]*)?$ ]]; then
	printf 'error: tag must look like v1.2.3 or v1.2.3-rc1\n' >&2
	exit 1
fi

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(dirname -- "$script_dir")"
cd "$repo_root"

if [[ -n "$(git status --porcelain)" ]]; then
	printf 'error: working tree is not clean\n' >&2
	exit 1
fi

if git rev-parse -q --verify "refs/tags/$tag" >/dev/null; then
	printf 'error: tag %s already exists\n' "$tag" >&2
	exit 1
fi

git fetch --no-tags origin main
if ! git merge-base --is-ancestor HEAD origin/main; then
	printf 'error: HEAD is not on origin/main; release only from main\n' >&2
	exit 1
fi

if [[ -n "$(gofmt -l .)" ]]; then
	printf 'error: gofmt needed for:\n%s\n' "$(gofmt -l .)" >&2
	exit 1
fi

go vet ./...
go test ./...

commit="$(git rev-parse HEAD)"
name="${tag#v}"
release_path="$(go run ./scripts/releasecheck "$tag")"
if ! git ls-files --error-unmatch -- ":(literal)$release_path" >/dev/null 2>&1; then
	printf 'error: release document %s must be committed before tagging\n' "$release_path" >&2
	exit 1
fi

if [[ "$(git rev-parse HEAD)" != "$commit" || -n "$(git status --porcelain)" ]]; then
	printf 'error: HEAD or working tree changed during release checks\n' >&2
	exit 1
fi
git tag -a "$tag" "$commit" -m "dyad $name"
git push origin "$tag"

printf 'release plan: %s\n' "$release_path"
printf 'pushed %s; the release workflow builds it from %s\n' "$tag" "$commit"
printf 'after publication succeeds, update %s to status cut with cut_at and the tag commit, then validate and commit the change.\n' "$release_path"
