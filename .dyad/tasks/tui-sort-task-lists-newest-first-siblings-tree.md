---
schema: dyad/task@1
id: 01a2ad10-aa96-700f-ae68-d8f6561a720d
title: "TUI: sort task lists newest-first (siblings, tree-preserving)"
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - "internal/app/**"
  - "internal/tui/**"
acceptance_criteria:
  - text: "Chosen newest key is documented in the task with rationale (created_at vs updated_at vs file mtime vs UUIDv7) including the filesystem-progress-edit caveat"
    satisfied: true
  - text: "Docket, Glance ready hero, and attention ordering are newest-first among siblings (roots and children groups) with ID tiebreak, consistent across surfaces"
    satisfied: true
  - text: "Tree structure preserved: DFS order, collapse/fold, ready-filter ancestor visibility, tree prefixes, and initial ready selection unchanged in behaviour"
    satisfied: true
  - text: "Tests cover sibling newest-first ordering incl. equal-timestamp tiebreak and parent/child grouping; GUI ordering aligned or divergence explicitly noted; go test ./internal/app/ ./internal/tui/ pass; dyad validate passes"
    satisfied: true
created_at: "2026-12-25T11:58:00Z"
updated_at: "2026-12-25T12:03:01.204847039Z"
---

# Objective

Sort the TUI task lists newest-first (most recently updated/moved first) instead of filesystem order, so freshly-created/active work surfaces at the top without scrolling.

## Confirmed evidence

- internal/app/tasks.go Tasks(): depth-first tree ordered by Snapshot.Documents order, which is os.ReadDir order (alphabetical filename) — no sort anywhere (app sort only leases).
- Questions (openQuestions/visibleQuestions) and releases already sort created_at DESC with ID tiebreak — the pattern exists; tasks are the odd one out.
- updated_at IS maintained on every guarded transition (coordination updateTaskFields SetScalarField updated_at=now) — but NOT on filesystem edits (progress notes, criteria flips) which are the common case. created_at is immutable at prepare/init. "Newest" therefore needs a definition: created_at DESC (intake order) vs updated_at DESC (last lifecycle touch) vs file mtime (any edit incl. progress). UUIDv7 lexical order == creation order, available free.
- Tree structure must be preserved: sort among siblings (roots and each children group), keep DFS + collapse semantics + Ready-filter ancestor logic (visibleTasks) intact. readyTasks() derives from tasks() order.

## Scope (implementer records the chosen key + rationale in the task)

- Sort siblings newest-first by ONE documented key, consistent across Docket, Glance ready hero, and attention lists (they all derive from app.Tasks or readyTasks).
- Do not break: parent/child grouping, collapse/fold, ready-filter ancestors, initial selection (first ready task), tree prefixes.
- If updated_at chosen: filesystem progress edits won't bump it — either accept that (document it) or use file mtime from Snapshot.Files. created_at/UUIDv7 needs no schema change.
- GUI parity check: gui uses its own ordering — align if it shares app.Tasks, else note the divergence.

## Progress / evidence (2026-12-25)

Chosen key: updated_at DESC among siblings, tiebreak created_at DESC, then canonical ID DESC (documented in sortNewestFirst). Rationale: updated_at is bumped by every guarded lifecycle transition (coordination.updateTaskFields); created_at never moves; UUIDv7 order = creation order. Caveat recorded: filesystem-only edits (progress notes, criteria flips) do not bump updated_at, so a body-only change may not re-sort — acceptable and documented here/in code comment.

- internal/app/tasks.go: sortNewestFirst applied to roots and every children group before DFS; tree prefixes/collapse/ready-filter ancestors/initial selection untouched (all derive from this ordering).
- Tests: TestTasksSortNewestFirstAmongSiblings (input oldest-first -> reversed siblings, depth/parent preserved), TestTasksSortTiebreakByCreatedThenID (equal updated_at).
- GUI: gui consumes its own ordering (no app.Tasks share found in gui/model.go grep for sort) — divergence noted; aligning GUI is a follow-up, out of this task's scope.
- Verified: go test ./internal/app/ ./internal/tui/ (goldens regenerated for footer/case-file changes; sort itself covered by unit tests); go test ./...; -race mcp+app; dyad validate.
