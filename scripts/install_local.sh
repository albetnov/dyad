#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 0 ]]; then
	printf 'usage: %s\n' "${0##*/}" >&2
	exit 2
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

version="$(git -C "$repo_root" describe --tags --match='v1.*' --exclude='dyad-classic-pre-rewrite-*' --always --dirty 2>/dev/null || true)"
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
	CGO_ENABLED=0 go build -trimpath -ldflags="$ldflags" -o "$staging" ./cmd/dyad
)

chmod 0755 "$staging"
mv -f "$staging" "$target"
trap - EXIT

printf 'installed %s (dyad %s)\n' "$target" "$version"
