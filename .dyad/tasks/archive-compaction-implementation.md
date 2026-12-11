---
schema: dyad/task@1
id: 01a2641c-e6b9-7d6f-b6da-2bf683a8803e
title: Implement protocol v2 archive compaction (DEC-132)
status: done
parent_id: null
depends_on: []
decision_refs:
  - 01a2640c-1069-724a-9882-a362d33da293
release_id: null
path_scopes:
  - docs/protocol/v2.md
  - internal/workspace/archive.go
  - internal/workspace/archive_service.go
  - internal/workspace/archive_config.go
  - internal/cli/archive.go
  - internal/cli/doctor.go
acceptance_criteria:
  - text: Terminal tasks seal into per-release packs with manifest digests; hot files are removed only after digest revalidation
    satisfied: true
  - text: Sealing and unarchiving are preview-by-default and always require confirmation; no automatic compaction exists
    satisfied: true
  - text: Sealed records validate fully (relations, digests, duplicates), resolve references, and are excluded from search by default
    satisfied: true
  - text: dyad doctor suggests compaction above a configurable threshold and honors workspace, user, and env suppression
    satisfied: true
  - text: Unarchiving restores byte-identical hot files; packs never use Git LFS
    satisfied: true
  - text: gofmt, go vet ./..., and go test ./... pass
    satisfied: true
created_at: "2026-12-11T07:59:05Z"
updated_at: "2026-12-11T07:59:05Z"
---

## Objective

Implement accepted protocol v2 (DEC-132): the two-tier task store with
manual, confirmed sealing of terminal tasks into plain-text archive packs.

## Implementation Notes

- Workspace domain: pack codec, manifest (`dyad/archive-manifest@1`),
  scanner expansion with sealed diagnostics, `PlanSeal`/`ApplySeal`,
  `PlanUnarchive`/`ApplyUnarchive`, `[archive]` config parsing.
- CLI: `dyad task archive`, `dyad task unarchive`, new `dyad doctor`,
  `dyad search --include-archived`.
- Index marks sealed records and excludes them from search by default;
  coordination rejects claims on sealed tasks with an unarchive hint;
  context resolution reports sealed provenance; TUI Glance shows a
  SEALED count when present.

## Result

Implemented and verified end to end: seal/validate/search-exclusion/
context/unarchive round-trip in a scratch repository, plus workspace and
CLI test suites covering stale plans, tampered packs, sentinel-unsafe
records, doctor threshold/suppression/env overrides.
