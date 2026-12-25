---
schema: dyad/decision@1
id: 01a2acfa-b2ee-79cb-a229-ab439840a8b8
title: "Defer typed update_task MCP tool: progress edits stay filesystem-authored"
status: "proposed"
context: "Audit 2.3.2 suggests a typed update_task for progress/criteria edits. There is no CLI or workspace-service update operation today; progress and criteria edits are direct filesystem edits, guarded downstream by validation and lease digest checks (accept-revision)."
options_considered:
  - "Implement a validation-gated update service now"
  - "Defer: filesystem edits + validate_workspace + digest-guarded lifecycle ops already cover the loop"
decision: "Defer typed update_task. Record progress and flip criteria by editing the task document through the filesystem, then validate_workspace and complete with accept-revision when the digest moved. Revisit only if a second writer surface proves necessary."
consequences: "Typed lifecycle completion ships search/ready/heartbeat/release/transition/index_status now; update_task is explicitly deferred, not omitted. The execute playbook documents filesystem progress edits as the single path."
decided_at: null
superseded_at: null
superseded_by_id: null
supersedes_id: null
path_scopes: []
created_at: "2026-12-25T11:34:00Z"
updated_at: "2026-12-25T11:34:00Z"
---

# Defer typed update_task MCP tool: progress edits stay filesystem-authored

## Context

Audit 2.3.2 suggests a typed update_task for progress/criteria edits. There is no CLI or workspace-service update operation today; progress and criteria edits are direct filesystem edits, guarded downstream by validation and lease digest checks (accept-revision).

## Decision

Defer typed update_task. Record progress and flip criteria by editing the task document through the filesystem, then validate_workspace and complete with accept-revision when the digest moved. Revisit only if a second writer surface proves necessary.

## Consequences

Typed lifecycle completion ships search/ready/heartbeat/release/transition/index_status now; update_task is explicitly deferred, not omitted. The execute playbook documents filesystem progress edits as the single path.
