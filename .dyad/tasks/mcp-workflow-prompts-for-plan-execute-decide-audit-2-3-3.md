---
schema: dyad/task@1
id: 01a2acf6-532d-7c76-83a2-48c8c5c33b9f
title: "MCP: workflow prompts for plan/execute/decide (audit 2.3.3)"
status: "done"
parent_id: null
depends_on:
  - "01a2acf6-52cd-7b44-8425-6b215e186d76"
decision_refs: []
release_id: null
path_scopes:
  - "internal/mcp/**"
  - "skills/**"
acceptance_criteria:
  - text: "prompts/list returns at least dyad plan, dyad execute, and dyad decide prompts, and prompts/get for each returns messages carrying the current playbook text sourced from skills/dyad/references/ with no divergent copied prose (dependency: execute.md comes from the skill task)"
    satisfied: true
  - text: "Workflow arguments (requirements/objective, task id) are substituted into the returned messages; unknown prompt or argument errors cleanly; server capabilities advertise prompts"
    satisfied: true
  - text: "Tests cover prompts/list and a prompts/get round-trip per prompt against the embedded skill files; go test ./internal/mcp/... passes and dyad validate passes"
    satisfied: true
created_at: "2026-12-25T11:29:14Z"
updated_at: "2026-12-25T11:37:47.663323493Z"
---

# Objective

Fix audit suggestion ISSUES.md §2.3.3: expose the Dyad workflows as MCP
prompts so clients that surface prompts deliver the workflow directly,
instead of relying on skill-description matching.

## Confirmed evidence

- Live probe: `prompts/list` -> []; server registers no prompts
  (`internal/mcp/server.go` registers tools only).
- SDK v1.8.0 provides `Server.AddPrompt` (`mcp/server.go:278`); no upgrade
  needed.
- Playbook sources live in `skills/dyad/references/{init,explore,plan,
  decide,refine}.md`; the execute playbook is created by the skill task
  (dependency) — the execute prompt must not precede it.

## Scope

- Prompts: `dyad plan`, `dyad execute`, `dyad decide` (extend only if the
  remaining playbooks map cleanly) carrying current playbook text sourced
  from `skills/` at server build/run time — no divergent copied prose.
- Arguments per workflow (e.g. requirements/objective, task id) substituted
  into the prompt messages; unknown prompt/argument handling errors cleanly.
- Capabilities advertise prompts; tests cover prompts/list and prompts/get
  round-trip per prompt.

## Progress / evidence (2026-12-25)

- Prompts dyad plan / dyad execute / dyad decide in internal/mcp/prompts.go, sourced at runtime from skills.Files (references/plan.md, execute.md, decide.md) — no copied prose; execute prompt validates task_id as canonical UUIDv7 and substitutes change/requirements/question arguments.
- Verified: TestWorkflowPrompts (list + get round-trip per prompt, missing-argument and bad-task_id errors); live probe prompts/list returns all three, prompts/get carries playbook + request.
