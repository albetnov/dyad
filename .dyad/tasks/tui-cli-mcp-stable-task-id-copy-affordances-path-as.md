---
schema: dyad/task@1
id: 01a2ad10-aa41-7234-a4a4-3e09c6cf09f7
title: "TUI/CLI/MCP: stable task ID copy affordances + path-as-reference acceptance"
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - "internal/tui/**"
  - "internal/cli/**"
  - "internal/mcp/**"
  - "internal/workspace/**"
acceptance_criteria:
  - text: "TUI task detail offers copy-full-ID and copy-path (@.dyad/tasks/... paste-ready) via OSC52 tea.SetClipboard with footer/help discoverability and confirmation message; task case file shows full ID and PATH lines like decisions/releases do"
    satisfied: true
  - text: "CLI task lifecycle commands and typed MCP tools (claim/heartbeat/release/transition/complete) accept a workspace-relative .dyad task path (optional leading @) interchangeably with canonical UUIDv7; resolution errors clearly for missing/non-task/invalid files; UUID behaviour unchanged"
    satisfied: true
  - text: "resolve_context accepts a task path as task_id; execute.md and setup template document both references (path for model handoff, UUID for CLI/MCP exactness)"
    satisfied: true
  - text: "No new clipboard dependency (tea.SetClipboard only); TUI Update stays I/O-free (tea.Cmd); go test ./internal/tui/ ./internal/cli/ ./internal/mcp/ pass; golden frames updated where case-file lines changed; dyad validate passes"
    satisfied: true
created_at: "2026-12-25T11:58:00Z"
updated_at: "2026-12-25T12:03:01.151954657Z"
---

# Objective

Make "tell the model to fix task X" work with either reference the user already has in hand: the stable canonical UUIDv7 (copyable from the TUI) or the task file path (accepted directly by CLI/MCP lifecycle commands and typed tools).

## Confirmed evidence

- TUI shows only shortID (first 8 chars, view.go:2329) in every list row; full ID+PATH lines exist only in decision/release case files (view.go:1696, 1872). Task case file (taskSummaryLines) shows neither full ID nor path. No clipboard copy anywhere (grep: zero hits; Bubble Tea v2 tea.SetClipboard exists, OSC52).
- CLI/MCP/typed tools accept ONLY canonical task UUID: checkID enforces UUIDv7 (typed.go:396-402); `dyad task claim --help` says TASK_ID; context resolve help says [TASK_ID]. No path resolution exists in cli/coordination.go or workspace service. A path reference today: resolve it yourself (open file, read frontmatter id) — works for a model with file access but is undiscoverable and error-prone by hand.
- GUI shows shortID only (gui/model.go:936).
- execute.md + setup template teach "claim TASK_UUID" — UUID is the documented reference; paths appear in search/ready JSON output but nothing accepts them back.

## Answer to the motivating question (recorded for the implementer)

For a model with file access, `@.dyad/tasks/<slug>.md` is the easier reference: zero lookups, the model reads criteria directly, and CLI/MCP commands still need the UUID inside the file (model extracts it). The stable ID wins when: the file was renamed/archived (path breaks, ID doesn't — sealed tasks especially), the reference comes from JSON/logs/another surface, or exactness matters. Both must work; neither replaces the other.

## Scope

1. TUI copy affordances (OSC52 via tea.SetClipboard, no new dependency): key(s) on task detail + docket to copy (a) full canonical ID, (b) workspace-relative path `@.dyad/tasks/...` form ready to paste into a prompt. Also show full ID + PATH lines in the task case file like decisions/releases already do. Patterns: footer hint + helpBody lines, message confirmation ("Copied task ID …"). Respect NO_COLOR/styling rules; never write stdout outside Update (tea.Cmd only).
2. CLI + MCP path acceptance: task lifecycle commands (claim/heartbeat/release/transition/complete/reopen/transfer/recover/accept-revision) and typed tools (claim/heartbeat/release/transition/complete) accept EITHER a canonical UUIDv7 OR a workspace-relative .dyad path (with or without leading @). Resolution: path -> read frontmatter id (taskPathByID-style lookup, workspace service); error clearly when file missing / not a task / ID invalid. UUID continues to work unchanged. resolve_context task_id accepts path too.
3. Execute playbook + setup template: document both references (path for handing to a model, UUID for CLI/MCP exactness).

## Progress / evidence (2026-12-25)

Decision recorded with user: path-first for humans, existing UUIDv7 remains the stable identity underneath (no second ID). Copy path is the primary TUI affordance; copy ID secondary; CLI/MCP accept either and resolve paths to the UUID.

- TUI (internal/tui): y copies "@"+Document.Path, Y copies full canonical ID, via tea.SetClipboard (OSC52, no new dependency — tea.Cmd only, Update stays I/O-free). Wired on pageTask + pageDocket; footer hints + helpBody line; confirmation messages. Task case file now shows ID + PATH lines (like decisions/releases). Goldens regenerated; diffs inspected (only ID/PATH lines + footer).
- CLI (internal/cli): resolveTaskRefArg wraps workspace.ResolveTaskRef; claim/heartbeat/accept-revision/release/transition/complete/reopen/transfer/recover accept [TASK_ID|PATH]; unarchive accepts path opportunistically (sealed tasks have no hot path — UUID primary, fallback preserves planner validation).
- MCP (internal/mcp/typed.go): resolveTaskToolRef shared by claim/complete/heartbeat/release/transition/resolve_context/raise+list question anchors; prompts task_id accepts path form.
- Workspace (internal/workspace/resolve.go): ResolveTaskRef + ResolveTaskRefFromSnapshot — UUID fast-path unchanged; path validated (.md, under .dyad/tasks/, no traversal) then matched to snapshot doc; clear errors for missing/renamed.
- contextresolve.Resolve accepts path refs, reports canonical UUID.
- Docs: skills/dyad/references/execute.md + internal/setup template document both references (path for model handoff, UUID for scripts/logs).
- Verified: TestCopyTaskPathAndIDKeys, TestTaskPathReferenceAcceptedByLifecycleCommands (CLI), TestTypedToolsAcceptTaskPath (MCP); go vet ./...; go test ./...; go test -race ./internal/mcp/ ./internal/app/; validate_skills.py 0/0; live smoke in fresh ws: claim/heartbeat/resolve/release by @path all OK, missing path errors clearly with exit 1.
