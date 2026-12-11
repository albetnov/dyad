---
schema: dyad/task@1
id: 01a26559-3ea0-707d-a1c1-d043e5ab5d46
title: Surface blocked releases in Glance ATTENTION
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - internal/tui/**
  - docs/new-dyad.md
  - .impeccable/surfaces/internal-tui.md
acceptance_criteria:
  - text: A blocked planned release appears as a focusable Glance ATTENTION row (BLOCKED stamp, version, name) between blocked tasks and critical questions; Tab focuses it and Enter opens the release case file; clean planned and cut releases never appear on Glance, and no Glance queue was added.
    satisfied: true
  - text: TestGlanceAttentionSurfacesBlockedRelease covers the row, the Enter jump, and the absence of clean/cut rows; gofmt, go vet ./..., and go test ./... pass; docs/new-dyad.md and the internal-tui surface brief record the rule.
    satisfied: true
created_at: "2026-12-11T13:44:37Z"
updated_at: "2026-12-11T13:44:52.578062456Z"
---

# Surface blocked releases in Glance ATTENTION

## Context

Follow-up to the read-only Releases register (task
`01a26554-eb4e-708f-b9d9-ca2c32f88f4b`). The register is reachable
with `3` from anywhere, but Glance had no release signal at all. The
operator chose the minimal Glance integration over Classic-style
Glance queues: Glance stays next-action-first, so only an actionable
release — a planned one that is BLOCKED — earns a row, in the
existing focusable ATTENTION zone. Artifacts remain task-scoped
evidence and gained no Glance presence.

## Evidence (2026-12-11)

- `glanceAttentionItems` appends blocked planned releases between
  blocked tasks and critical questions; `attentionDisplayLines`
  renders stamp + version + name (no ID, so the triad survives the
  narrow rail); `openAttentionItem` routes Enter to `pageRelease`.
- `TestGlanceAttentionSurfacesBlockedRelease` asserts exactly one
  release row (the blocked one), Tab-focus plus Enter opening the
  case file with BLOCKERS, and no clean/cut release on Glance.
  No golden changes: shipped fixtures carry no releases.
- `gofmt`, `go vet ./...`, `go test ./...` pass; `docs/new-dyad.md`
  and the surface brief state the no-queue rule.
