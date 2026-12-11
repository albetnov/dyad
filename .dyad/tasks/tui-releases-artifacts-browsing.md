---
schema: dyad/task@1
id: 01a26554-eb4e-708f-b9d9-ca2c32f88f4b
title: Add read-only release browsing and task artifact refs to the TUI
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
  - text: Pressing 3 opens a read-only Releases register from any deck page (origin remembered, Esc returns list-to-origin and detail-to-list, j/k and Enter navigate, search release hits open the detail); planned releases sort before cut ones newest-first, a blocked planned release is stamped BLOCKED in words, and the detail shows register facts, the work set with live task statuses, blockers, and open linked questions with no write or cut action.
    satisfied: true
  - text: The task case file lists artifact_refs with path, visibility word (DURABLE/LOCAL), and caption/media type when present; the task tile folio counts refs; a task without refs shows no artifacts section and malformed refs are tolerated.
    satisfied: true
  - text: Empty register renders a teaching empty state; 60x12 and 80x24 goldens cover the register; gofmt, go vet ./..., and go test ./... pass; docs/new-dyad.md describes the behavior and the internal-tui surface brief records the direction contract.
    satisfied: true
created_at: "2026-12-11T13:39:53Z"
updated_at: "2026-12-11T13:40:33.571021508Z"
---

# Add read-only release browsing and task artifact refs to the TUI

## Context

New Dyad's protocol defines release documents (`dyad/release@1`) and
`artifact_refs` on tasks, and Classic migration preserves imported
release records, but the TUI could not browse either: no Releases page
existed, and `artifact_refs` were never rendered anywhere. The Phase 0
preview boundary promises browsing imported release documents with no
cut UI required, and ordinary linked artifacts readable from the task.

## Scope and boundaries

- Read-only by construction: no release cutting, no artifact
  promotion or opening, no Glance queue. Those arrive only with their
  CLI services; the register Enter key never acts.
- The Releases page mirrors the Questions page grammar inside the
  established Docket Desk world: split list/detail at 80+ columns,
  single list card below, Enter to detail, Esc to the remembered
  origin page, instant swaps.
- BLOCKED is derived, not stored: a planned release whose work set
  has a non-terminal task or whose linked questions include an open
  critical one. Cut releases never list blockers.
- Artifact rows word their visibility first so `LOCAL` quarantine
  never reads as durable tracked content, including under truncation
  in the narrow docket inspector.

## Completion evidence (2026-12-11)

Implemented, uncommitted in the working tree alongside the in-flight
Questions-page changes (preserved untouched):

- `internal/tui`: `pageReleases`/`pageRelease` with `3` entry and
  origin-memory Esc (mirroring Questions), planned-before-cut
  newest-first ordering, `PLANNED`/`BLOCKED`/`CUT` worded stamps,
  case-file detail (VERSION/CREATED/CUT/COMMIT/TAG/REMOTE facts,
  TASKS with live statuses, BLOCKERS only when blocked,
  OPEN QUESTIONS, BODY), list-row name+version leading so both
  survive narrow columns, search `release` hits open the detail,
  conditional `3 releases` Glance hint, and a help entry.
- Task case file `ARTIFACTS` section (visibility word first, then
  path, caption, media type), `N ARTIFACTS` folio token, and a
  tolerant `artifact_refs` parser (missing/malformed entries skipped,
  missing visibility defaults to durable).
- Tests `TestReleasesRegisterBrowsesPlannedBeforeCut` and
  `TestTaskDetailShowsArtifactRefs` plus `releases_80x24` /
  `releases_60x12` goldens (inspected after generation). `gofmt`,
  `go vet ./...`, and `go test ./...` pass.
- `docs/new-dyad.md` Phase 4 describes the behavior; the
  `.impeccable/surfaces/internal-tui.md` brief records the
  `Releases Register + Task Artifacts` direction contract.
  Pre-existing drift noted, not repaired: `DESIGN.md` still describes
  the Classic register with a guarded cut.
