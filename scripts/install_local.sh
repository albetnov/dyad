#!/usr/bin/env bash
set -euo pipefail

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
