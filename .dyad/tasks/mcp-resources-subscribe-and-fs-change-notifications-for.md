---
schema: dyad/task@1
id: 01a2acf6-5306-7b62-a4da-9d8edea4656f
title: "MCP: resources, subscribe, and fs-change notifications for .dyad sync (audit 2.3.1)"
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - "internal/mcp/**"
  - "internal/index/**"
  - "internal/workspace/**"
acceptance_criteria:
  - text: "Live tools/resources probe: resources/list returns dyad://workspace, dyad://tasks/{id} (template), dyad://questions/open, and dyad://ready; resources/read returns current bounded content with a digest; server capabilities advertise resources"
    satisfied: true
  - text: "resources/subscribe and resources/unsubscribe succeed for known URIs and error cleanly for unknown URIs (no longer -32601 for valid subscriptions); capabilities advertise resources.subscribe"
    satisfied: true
  - text: "A watcher (fsnotify-class or digest polling over .dyad/**) emits debounced notifications/resources/updated carrying the new digest when a subscribed document changes, verified by a test using real temporary files that edits a task and observes the notification without a follow-up tool call"
    satisfied: true
  - text: "Watcher dependency choice is recorded in the task/decision per repo rule (no new dependency without concrete reason and change note); go test -race ./internal/mcp/... and dyad validate pass; existing typed tools and CLI behaviour unchanged (audit 2.4: CLI keeps determinism/scripting parity)"
    satisfied: true
created_at: "2026-12-25T11:29:13Z"
updated_at: "2026-12-25T11:37:47.626237722Z"
---

# Objective

Fix audit suggestion ISSUES.md §2.3.1 (biggest leverage): MCP currently has
no resources, no subscriptions, and no filesystem-change notifications, so
fs->MCP sync does not exist.

## Confirmed evidence (live probe of `dyad mcp`, protocol 2025-06-18)

- Capabilities: `{logging, tools:{listChanged:true}}` only.
- `resources/list`, `resources/templates/list`, `prompts/list` all return [].
- `resources/subscribe` returns -32601 "method not found".
- Index is refreshed on demand by search/status; nothing pushed.
- SDK is `github.com/modelcontextprotocol/go-sdk v1.8.0`, which already
  provides `AddResource`/`AddResourceTemplate` (`mcp/server.go:619,638`),
  `AddPrompt` (`:278`), and `SubscribeHandler`/`UnsubscribeHandler` (`:109`)
  — no SDK upgrade required. No fsnotify dependency exists in go.mod today.

## Scope

- Resources: `dyad://workspace`, `dyad://tasks/{id}` (template),
  `dyad://questions/open`, `dyad://ready`; reads return current content and
  digest, bounded like resolve_context.
- `resources/subscribe`/`unsubscribe` for known URIs (unknown URIs error);
  capabilities advertise resources.
- Filesystem watcher (or digest polling) over `.dyad/**` emitting debounced
  `notifications/resources/updated` carrying the new digest, so a subscribed
  client learns of edits/completions by other agents without re-calling.
- Watcher approach must respect the repo rule: no new dependency without a
  concrete reason and change note (fsnotify vs polling is an explicit,
  recorded choice in this task).

Server composition stays in `internal/mcp/`; business logic stays in domain
packages (workspace/coordination/index services), per AGENTS.md.

## Progress / evidence (2026-12-25)

- Resources in internal/mcp/resources.go: dyad://workspace (validate report + index state), dyad://ready, dyad://questions/open, dyad://tasks/{id} template; reads are bounded CLI/JSON or exact file bytes; invalid task IDs return ResourceNotFoundError.
- SubscribeHandler/UnsubscribeHandler wired at NewServer construction (SDK advertises resources.subscribe only then); unknown URIs error cleanly.
- Watcher: digest polling over subscribed URIs every 250ms, debounced by digest comparison, emitting notifications/resources/updated via Server.ResourceUpdated. Choice recorded here: NO new fsnotify dependency (repo rule: no dependency without concrete reason + change note); polling reuses existing CLI composition and matches the on-demand index model. Revisit if latency/CPU matters.
- Verified: TestResourcesAndSubscribe (legacy protocol 2025-06-18) edits a real temp task file and observes the notification with no follow-up tool call; live probe: capabilities {resources:{subscribe:true}}, resources/list + templates correct, subscribe returns {}.
