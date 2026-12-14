---
schema: dyad/task@1
id: 01a27551-f0c8-74e8-948a-110c39639e78
title: "TUI Docket: Ready filter by default with a-to-toggle All"
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - "internal/tui/**"
acceptance_criteria:
  - text: "Docket defaults to the Ready filter: visible rows are ready tasks plus their ancestor chain (tree structure and folding intact), card titled TASKS · READY, and entering the Docket selects the first ready task when one exists."
    satisfied: true
  - text: "Pressing a on the Docket toggles to TASKS · ALL (every task, existing tree behavior) and back, with deterministic selection reset and a footer hint naming the toggle; a does not conflict with pageTask actions or other pages."
    satisfied: true
  - text: "When no tasks are ready the default Docket shows an in-place empty state naming the a toggle instead of silently showing all tasks."
    satisfied: true
  - text: "Glance ready queue/detail navigation, claim and action keys, and find/search behavior are unchanged; existing TUI tests pass with goldens regenerated only where the default view legitimately changes."
    satisfied: true
  - text: "Rendered Docket verified at 80x24 and 60x12 (ready default, all toggle, empty state) with no clipping of the filter hint or titles; gofmt, go vet ./..., go test ./... pass and dyad validate passes."
    satisfied: true
created_at: "2026-12-14T16:10:34Z"
updated_at: "2026-12-14T16:15:59.997350571Z"
---

# TUI Docket: Ready filter by default, `a` toggles All

Scope: project-local Docket page (`pageDocket`, `internal/tui`) only.
Glance already leads with a READY TASKS hero; the Docket tree currently
shows every task. Mirror the Questions page grammar (open-only default,
`a` toggles ALL, titled card, hint in the footer):

- Default filter is Ready: visible rows are ready tasks plus their
  ancestor chain (tree/folding stays intact; non-ready sibling subtrees
  hidden). Confirmed by maintainer 2026-12-14 over a flat ready-only list.
- `a` on the Docket toggles Ready <-> All (card titled `TASKS · READY`
  by default, `TASKS · ALL` when toggled), mirroring Questions'
  `QUESTIONS · ALL`. Selection resets deterministically on toggle;
  entering the Docket selects the first ready task when present.
- Empty ready state renders in place ("No tasks ready to claim" plus an
  `a` hint) instead of falling back to All. Confirmed by maintainer.
- Glance ready queue, task detail page, claim/actions keys, and search
  are unchanged. Ready means the existing `Task.Ready` readiness from
  coordination (unassigned, dependencies satisfied, unclaimed), never a
  second definition.

Out of scope: multi-state cycles (Open), persisted filter preference
across sessions, filtering Decisions/Releases/Questions pages.

## Evidence (2026-12-14)

Implemented in `internal/tui`: `visibleTasks()` (ready + ancestors over
the collapse-visible tree), default-ready Docket with `TASKS · READY` /
`TASKS · ALL` titles, `a` toggle on the Docket only, in-place empty
state, footer/help hints. New test
`TestDocketReadyFilterDefaultToggleAndEmpty` covers ancestry, toggle
both ways, and the empty state (including no hidden-task resolution).
Goldens regenerated for `docket_80x24`, `docket_60x12`, and
`docket_status_stamps_80x24` (the latter two tests explicitly select
the All view). Impeccable finish review: first pass verdict `fix`
(empty-ready stale selection leak, duplicated `a` help meaning, footer
overflow at 80 cols) — all fixed; verdict pass scored all three
resolved, overall **ship**. `go vet ./...`, `go test ./...`, and
`dyad validate` pass.
