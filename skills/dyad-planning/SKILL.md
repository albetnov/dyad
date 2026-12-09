---
name: dyad-planning
description: Plan and track work in a new Dyad workspace. Use when creating or reorganizing tasks, deciding whether work needs a separate task, or defining acceptance criteria.
---

# Dyad planning

The repository's `.dyad/` documents are authoritative. Follow repository
instructions first, including any explicit project-specific tracking exception.
Read `.dyad/CONTEXT.md`, search relevant workspace records with `dyad search`,
and use `dyad context resolve TASK_UUID` with `--for-path` as needed to find
the task, applicable context, and linked records. Read the returned files.
When using the optional new-Dyad MCP server, use `resolve_context`,
`validate_workspace`, `claim_task`, and `complete_task` for those operations.
Its `workspace` and `coordination` gateways expose the remaining CLI operations,
including accepting a reviewed task revision. The Classic MCP catalog uses a
separate ledger and does not operate on new-Dyad workspace documents.

Record independently meaningful work as a task with a clear title, relevant
path scopes, and verifiable acceptance criteria. Add separate tasks for
independent ownership, persistent visibility, or a separate completion
contract; keep ordinary implementation steps in your own plan. Parent links
express organization, while `depends_on` expresses prerequisites. Do not impose
a numbering scheme or hierarchy.

Author task, decision, and question documents using the workspace's existing
conventions and the Dyad workspace protocol. Document IDs are UUIDv7; use
canonical IDs for references. Record consequential architectural choices as
decisions and gating ambiguity as an open question. Keep routine choices and
remaining work in the task. Documents are authored through the filesystem.

Use `dyad ready` and `dyad task claim TASK_UUID` for guarded local ownership.
Retain the returned lease token, renew it when needed, and follow command help
for transitions. If the task document changes while claimed, review its exact
revision and use `dyad task accept-revision` before guarded lifecycle actions.
Claims coordinate linked worktrees in one clone, not separate clones. Follow
the explicit confirmation requirements for coordinator initialization,
recovery, and takeover; never infer that another worker has stopped.

Update the task's criteria and handoff with evidence as work progresses. Run
`dyad validate`, then use `dyad task complete TASK_UUID` with the lease only
when all criteria and dependencies are satisfied. Validation and guarded
completion report conflicts rather than silently accepting stale revisions.
