---
schema: dyad/decision@1
id: 01a265a0-3418-706a-b090-408b8d6d7f3e
title: "GUI shares the root module and an internal/app backend"
status: "accepted"
context: "The MyGo scaffold in gui/ declares its own module (module gui), which cannot import github.com/albetnov/dyad/internal/...; the goal is a distinct dyad-gui binary that shares the Dyad core with the CLI/TUI instead of a second source of truth."
options_considered:
  - "Fold gui/ into the root module; extract internal/app backend; tui aliases"
  - "Extract shared core into a public (non-internal) package for a standalone gui module"
  - "Keep gui/ standalone against fakes/stubs and wire the core later"
decision: "Fold gui/ into the root Go module (remove gui/go.mod/go.sum; MyGo becomes a root-module tool dependency) and keep gui/ + mygo.json (name dyad-gui, identifier com.albetnov.dyad.gui) as the MyGo app directory. Extract the interactive backend currently in internal/cli/tui.go into a new internal/app package that both internal/cli (for the TUI) and gui/ compose; Data/Action/Task move to internal/app and internal/tui re-exports them as aliases. Extracting shared services into a public non-internal package was rejected as disproportionate."
consequences: "The root go.mod gains MyGo (beta) plus its dependencies, raising the Go floor to the scaffold's 1.27.4; every root build sees the GUI dependency graph even though only gui/ imports it. The TUI keeps its public surface (tui.Data, tui.Action, tui.Backend) unchanged via aliases, so TUI tests and behavior are unaffected. Future front-ends (GUI or otherwise) compose internal/app instead of copying backend logic."
decided_at: "2026-12-11T15:02:07Z"
superseded_at: null
superseded_by_id: null
supersedes_id: null
path_scopes:
  - "gui"
  - "internal/app"
created_at: "2026-12-11T15:02:07Z"
updated_at: "2026-12-11T15:02:07Z"
---

# GUI shares the root module and an internal/app backend

The GUI is a companion front-end over the same Phase 1-3 services as the CLI, TUI, and MCP (docs/new-dyad.md §13). .dyad/ Markdown remains authoritative; the GUI must not become an independent source of truth, and guarded writes keep flowing through the coordination service with live lease/digest checks.
