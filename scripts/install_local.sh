#!/usr/bin/env bash
set -euo pipefail

usage() {
	printf 'usage: %s [--no-web]\n' "${0##*/}" >&2
}

if [[ $# -gt 1 || ( $# -eq 1 && "$1" != "--no-web" ) ]]; then
	usage
	exit 2
fi
with_web=1
if [[ ${1:-} == "--no-web" ]]; then
	with_web=0
fi

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$script_dir"
while [[ ! -f "$repo_root/go.mod" && "$repo_root" != "/" ]]; do
	repo_root="$(dirname -- "$repo_root")"
done
if [[ ! -f "$repo_root/go.mod" ]]; then
	printf 'error: no go.mod found above %s\n' "$script_dir" >&2
	exit 1
fi
bin_dir="${HOME}/.local/bin"
target="${bin_dir}/dyad"

version="$(git -C "$repo_root" describe --tags --always --dirty 2>/dev/null || true)"
version="${version#v}"
version="${version:-dev}"
commit="$(git -C "$repo_root" rev-parse --short HEAD 2>/dev/null || true)"
built_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
ldflags="-s -w -X github.com/albetnov/dyad/internal/version.Version=${version} -X github.com/albetnov/dyad/internal/version.Date=${built_at}"
if [[ -n "$commit" ]]; then
	ldflags+=" -X github.com/albetnov/dyad/internal/version.Commit=${commit}"
fi

mkdir -p "$bin_dir"
staging="$(mktemp "${bin_dir}/.dyad.XXXXXX")"
trap 'rm -f "$staging"' EXIT

(
	cd "$repo_root"
	go_build_args=(-trimpath -ldflags="$ldflags" -o "$staging")
	if ((with_web)); then
		if ! command -v bun >/dev/null 2>&1; then
			printf 'error: bun is required to build the web client (use --no-web to skip it)\n' >&2
			exit 1
		fi
		(
			cd internal/web/ui
			bun install --frozen-lockfile
			bun run build
		)
		go_build_args=(-tags dyad_web "${go_build_args[@]}")
	fi
	CGO_ENABLED=0 go build "${go_build_args[@]}" ./cmd/dyad
)

chmod 0755 "$staging"
mv -f "$staging" "$target"
trap - EXIT

printf 'installed %s (dyad %s)\n' "$target" "$version"
