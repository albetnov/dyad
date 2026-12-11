---
schema: dyad/task@1
id: 01a265a0-187a-7d63-9c93-889b9ed42d68
title: "Dyad GUI companion app (MyGo)"
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - "gui"
  - "internal/app"
  - "internal/tui"
  - "internal/cli"
acceptance_criteria:
  - text: "gui/ folds into the root Go module: no gui/go.mod, mygo tooling runs from the root module, and gui imports internal/... core packages directly"
    satisfied: true
  - text: "The GUI builds as a distinct dyad-gui binary (mygo.json name dyad-gui, identifier com.albetnov.dyad.gui), separate from the dyad CLI/TUI binary"
    satisfied: true
  - text: "internal/app owns the shared interactive backend (Load/Search/Act/InitWorkspace/coordinator bootstrap+recover) used by both the TUI (internal/cli) and the GUI; internal/tui keeps Data/Action/Task/Action* names working via aliases, with no TUI behavior change"
    satisfied: true
  - text: "GUI reaches TUI-v1 parity: glance summary, task docket with tree order + detail, decisions, questions, releases (read-only), diagnostics, workspace search, guarded task actions with confirmation, workspace init, coordinator bootstrap/recover, reload"
    satisfied: true
  - text: "All I/O runs off the MyGo main thread (ui.Async or Context.Post goroutines); signals are only written on the main thread/handlers"
    satisfied: true
  - text: "gofmt, go vet ./..., go test ./..., go tool mygo vet gui, and CGO_ENABLED=0 go test for gui/ pass; docs updated (new-dyad.md, architecture-new-dyad.md)"
    satisfied: true
created_at: "2026-12-11T15:02:00Z"
updated_at: "2026-12-11T15:37:54.930735907Z"
---

## Goal

Bring the MyGo native GUI in gui/ to life as a companion to the TUI: a separate dyad-gui binary sharing the same domain core (workspace, document, index, coordination) over .dyad/ Markdown, which stays the only source of truth.

## Plan

1. Fold gui/ into the root module (drop gui/go.mod/go.sum, add MyGo to root go.mod as a tool dependency), rebrand mygo.json to dyad-gui.
2. Extract the interactive backend from internal/cli/tui.go into internal/app: Data/Action/Task types move there, internal/tui re-exports them as aliases, and internal/cli keeps thin wrappers over app composition helpers (index service, coordination handle, git root, session IDs, exec-git adapter).
3. Build the GUI in gui/ (package main) against internal/app: signals + ui.Async loads, sidebar sections mirroring TUI pages (Glance, Docket, Decisions, Questions, Releases, Diagnostics, Search), markdown detail views via ui/markdown, guarded actions with confirmation dialogs, init/bootstrap/recover affordances.
4. Verify: unit tests with ui.NewTester and a fake backend, mygo vet, full root test suite; update product/architecture docs.

## Non-goals

- No writes to .dyad/ beyond what the existing services already perform for the TUI (guarded lifecycle transitions, init, coordinator bootstrap/recover).
- No release cutting, artifact promotion/opening, or rich attachment management (same exclusions as the TUI).
- No cross-project Glance (multi-workspace aggregation) in this task.

## Outcome

Delivered as shaped (triage-inbox structure, code-led): `internal/app` owns the shared backend; the TUI consumes it via aliases/delegation with unchanged tests; `dyad-gui` presents the ranked inbox (STALE/HELD/QUESTION/REVIEW/READY/ACTIVE stamps with evidence why-lines and honest next actions incl. Read/Unblock…), filtered views for ready/in-flight/blocked/all tasks, decisions, questions, releases, diagnostics, search, record detail with Markdown and guarded actions (confirm banner for terminals/recoveries), workspace init, coordinator bootstrap/recover, and reload — all I/O in goroutines via Context.Post.

Evidence: `go test ./...`, `go vet ./...`, `go test -race` (cli/tui/gui), `go tool mygo vet ./gui`, and live MyGo-automation captures (dark + light, inbox/detail/search/error/all-clear/loading) in `.impeccable/review/`; independent finish review disposition: ship (round 3, all findings resolved). Docs updated: `docs/new-dyad.md`, `docs/architecture-new-dyad.md`, `AGENTS.md`, `PRODUCT.md`. Decision: `.dyad/decisions/gui-shares-the-root-module-and-an-internal-app-backend.md`.
