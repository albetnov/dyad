---
schema: dyad/task@1
id: 01a2acf6-531a-7250-bc5b-6a0436a7c461
title: "MCP: typed lifecycle tools (search/ready/heartbeat/release/transition/index) + validate index generation (audit 2.3.2, 2.3.6)"
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - "internal/mcp/**"
  - "internal/workspace/**"
  - "internal/cli/**"
  - "internal/coordination/**"
acceptance_criteria:
  - text: "tools/list shows typed search_tasks, list_ready_tasks, heartbeat_task, release_task, transition_task, and index_status, each with input and output schemas, canonical-UUIDv7 validation on ID inputs, and lease/accept_revision passthrough matching the existing claim_task/complete_task behaviour"
    satisfied: true
  - text: "update_task is resolved explicitly: either implemented as a typed validation-gated tool, or deferred with rationale recorded as a decision/question document linked from this task - silently omitting it does not satisfy this criterion"
    satisfied: true
  - text: "validate_workspace output exposes the index generation (and freshness where available) so clients detect staleness in one call (audit 2.3.6); workspace.Report change is additive and CLI --json consumers still parse"
    satisfied: true
  - text: "Server instructions and gateway descriptions updated: typed MCP tools preferred when connected, CLI fallback (audit 2.3.5 server half); every new tool has typed tests including invalid-UUID and accept-revision paths; go vet ./... and go test ./internal/mcp/... pass"
    satisfied: true
created_at: "2026-12-25T11:29:14Z"
updated_at: "2026-12-25T11:37:47.58839222Z"
---

# Objective

Fix audit suggestions ISSUES.md §2.3.2 and §2.3.6: the execute loop
(search -> claim -> edit -> validate -> complete) has no typed MCP tools
for search/ready/heartbeat/release/transition/index, forcing agents onto
the untyped `workspace`/`coordination` gateways or the CLI.

## Confirmed evidence

- Live `tools/list`: 13 tools; 11 typed with outputSchema; `workspace` and
  `coordination` gateways have none. Typed set is exactly the audit table.
- Backing CLI `--json` shapes already exist and are consumable via the
  existing `runTyped` pattern (`internal/mcp/typed.go:372`):
  `dyad search --json` (results + index state with generation),
  `dyad ready --json`, `dyad index status --json` (generation 17 here),
  `dyad task heartbeat|release|transition --help` (lease optional,
  `--accept-revision` supported; services in
  `internal/coordination/service.go:202,331,391`).
- `validate_workspace` output (`workspace.Report`,
  `internal/workspace/workspace.go:54`) has root/valid/documents/diagnostics
  but no index generation/digest (§2.3.6).
- Gap inside the audit suggestion: there is no CLI/service "update task"
  operation — progress/criteria edits are filesystem edits today. A typed
  `update_task` therefore needs a design decision (validation-gated edit
  service vs explicit deferral), not just a runTyped wrapper.

## Scope

- Add typed `search_tasks`, `list_ready_tasks`, `heartbeat_task`,
  `release_task`, `transition_task`, `index_status` with input+output
  schemas; canonical-UUIDv7 validation for ID inputs like existing tools.
- Resolve `update_task` explicitly: implement typed and validation-gated,
  or record deferral with rationale (question/decision per protocol)
  instead of silently omitting it.
- Expose index generation (and freshness/digest where available) in
  `validate_workspace` output so clients detect staleness in one call.
- Update gateway "prefer typed" descriptions and server `instructions`
  (§2.3.5 server half: typed MCP preferred when connected, CLI fallback).

## Progress / evidence (2026-12-25)

- Typed tools added in internal/mcp/typed.go: search_tasks (dyad search), list_ready_tasks (dyad ready), index_status (dyad index status), heartbeat_task (task heartbeat, ttl_seconds), release_task, transition_task — all with input+output schemas, canonical-UUIDv7 checks, lease/accept_revision passthrough mirroring claim/complete.
- validate_workspace now enriches workspace.Report with index_generation/index_fresh (additive, omitempty; CLI validate unchanged). Enrichment is best-effort: a failed index read leaves zeros instead of failing validation.
- update_task: DEFERRED by decision 01a2acfa-b2ee-79cb-a229-ab439840a8b8 (proposed) — no update operation exists; filesystem progress edits + validate + digest-guarded ops cover the loop. Criterion satisfied via the recorded decision, per the either/or wording.
- Server instructions flipped to typed-first/CLI-fallback (audit 2.3.5 server half); gateway descriptions updated.
- Verified: go vet ./... clean; go test -race ./internal/mcp/ ok; TestTypedLifecycleTools covers schemas, search/ready/index, invalid UUIDs, and the accept-revision heartbeat path; live stdio probe shows all 19 tools with outputSchema.
