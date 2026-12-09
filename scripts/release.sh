#!/usr/bin/env bash
# Tag a release, record it in the Dyad ledger, and push the tag.
#
# CI runs the full verification suite for the pushed tag before GoReleaser
# publishes the GitHub release. Cut the recorded milestone once the workflow
# succeeds, using the printed command.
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
remote="$(git remote get-url origin)"
name="${tag#v}"

classic_dyad="${DYAD_CLASSIC_BIN:-}"
if [[ -z "$classic_dyad" && -x "${HOME}/.local/bin/dyad.classic-backup" ]]; then
	classic_dyad="${HOME}/.local/bin/dyad.classic-backup"
fi
if [[ -z "$classic_dyad" ]]; then
	classic_dyad="$(command -v dyad || true)"
fi
if [[ -z "$classic_dyad" || ! -x "$classic_dyad" ]] || ! "$classic_dyad" release --help >/dev/null 2>&1; then
	printf 'error: Classic Dyad is required to record the release; set DYAD_CLASSIC_BIN to its executable\n' >&2
	exit 1
fi

release_id="$(
	"$classic_dyad" release declare \
		--name "dyad $name" \
		--version "$tag" \
		--git-commit "$commit" \
		--git-tag "$tag" \
		--git-remote "$remote" \
		--json |
		python3 -c 'import json, sys; print(json.load(sys.stdin)["id"])'
)"

git tag -a "$tag" -m "dyad $name"
git push origin "$tag"

printf 'declared %s for %s\n' "$release_id" "$tag"
printf 'pushed %s; the release workflow builds it from %s\n' "$tag" "$commit"
printf 'after the workflow succeeds, cut the milestone:\n'
printf '  dyad release cut %s\n' "$release_id"
