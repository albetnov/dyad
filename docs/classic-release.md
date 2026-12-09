# Dyad Classic final release

Dyad Classic entered feature freeze on 2026-12-09. The final release is
prepared from the preserved `classic` branch. New Dyad development continues
separately.

## Freeze scope

Do not add features or expand product scope. Before the final release, accept
only release-blocking bug fixes, security fixes, release documentation, and
release engineering. Keep the existing Classic tags intact.

## Current release baseline

- Source branch: `classic`
- Latest existing version tag: `v0.5.0`
- Latest preserved baseline commit: `94a99f5` (`dyad-classic-pre-rewrite-2026-12-06`)
- Proposed final version: `v0.6.0`
- Release date: pending confirmation

The proposed minor bump reflects the post-`v0.5.0` additions, including the
optional web interface, MCP repository portability, task reopening, and task
and record search improvements. Confirm the release notes before declaring
`v0.6.0`.

## Release path

The final tag must point to the Classic source commit. GitHub Actions uses the
tagged commit's workflow, and GoReleaser reads that commit's configuration, so
the Classic release uses the Classic workflow and Classic build config. The
current `main` workflow and GoReleaser config publish new Dyad and must not be
used to build the Classic release. The Classic release workflow validates the
tag against `classic`.

`scripts/release.sh vX.Y.Z` on the Classic branch checks the working tree,
runs formatting, vet, and tests, declares a release milestone, creates an
annotated tag, and pushes it. Use it only after the final version and release
notes are approved and all release checks pass.

This plan records release preparation only. It does not authorize creating or
pushing a tag, publishing a GitHub release, or performing any other remote
operation.
