#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
bin_dir="${HOME}/.local/bin"
target="${bin_dir}/dyad"

mkdir -p "$bin_dir"
staging="$(mktemp "${bin_dir}/.dyad.XXXXXX")"
trap 'rm -f "$staging"' EXIT

(
	cd "$repo_root"
	CGO_ENABLED=0 go build \
		-trimpath \
		-ldflags="-s -w" \
		-o "$staging" \
		./cmd/dyad
)

chmod 0755 "$staging"
mv -f "$staging" "$target"
trap - EXIT

printf 'installed %s\n' "$target"
