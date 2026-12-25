---
schema: dyad/task@1
id: 01a2acf6-52cd-7b44-8425-6b215e186d76
title: "Skill: add $dyad execute workflow and widen trigger copy (audit 1.1, 1.3, 1.4)"
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - "skills/**"
acceptance_criteria:
  - text: "skills/dyad/SKILL.md description and routing cover executing a code/doc change under a claimed Dyad task: $dyad execute row added, and the 'authors specifications; does not implement planned code' prohibition (SKILL.md:67-68) is replaced by execute-loop guidance, so a plain bug fix or wording change matches the skill outside plan mode"
    satisfied: true
  - text: "skills/dyad/references/execute.md exists and mirrors plan.md rigor: find-or-create + claim before editing, progress notes in the task body, question/decision routing, criteria flipped only on verification, validate -> complete with the accept-revision rule, release-on-block; explore.md 'create a task only when requested' is softened for findings that must persist"
    satisfied: true
  - text: "skills/dyad/agents/openai.yaml default_prompt and short_description are neutral (plan or execute under a Dyad task), no longer plan-only"
    satisfied: true
  - text: "SKILL.md prefers typed MCP tools (prepare_task/prepare_decision/validate_workspace/resolve_context/claim_task/complete_task) when the dyad_workspace server is connected, with CLI named as the fallback (audit 2.3.5 skill half)"
    satisfied: true
  - text: "No protocol schema changes: references/protocol/v1.md, init.md pointer design, and the decide/SKILL.md question-reporting rule are unchanged; scripts/validate_skills.py, go test ./skills/... (embed verbatim incl. new execute.md), and dyad validate pass"
    satisfied: true
created_at: "2026-12-25T11:29:13Z"
updated_at: "2026-12-25T11:31:56.55492715Z"
---

# Objective

Fix audit findings ISSUES.md §1.1, §1.3, §1.4 (and the SKILL.md half of §2.3.5):
the Dyad skill only triggers for planning/authoring, so plain bug fixes and
copy changes never enter the Dyad task loop outside plan mode.

## Confirmed evidence (HEAD 6425ec2, re-verified 2026-12-25)

- `skills/dyad/SKILL.md:3-6` description names only durable context, findings,
  plans, decisions, refinements; lines 67-68: "interprets and authors
  specifications; it does not implement their planned code... A plan does not
  authorize implementation."
- `skills/dyad/references/` has init/explore/plan/decide/refine only — no
  execute playbook. `plan.md:61-66,98` forbids implementing;
  `explore.md:38-40` says "Create a task only when requested."
- `skills/dyad/agents/openai.yaml:3` default_prompt is plan-only.
- `SKILL.md:31-35` names CLI creation commands first, MCP as parenthetical.

Discrepancy vs audit: audit paths `.agents/skills/dyad/...` are installed
copies, absent in this repo. Canonical source is `skills/dyad/` (embedded by
`skills/embed.go`, installed by `dyad setup`). Fix the source.

## Scope

- Widen SKILL.md description/routing to cover executing a code/doc change
  under a claimed Dyad task; add `$dyad execute` row.
- New `references/execute.md` mirroring plan.md rigor: find-or-create + claim
  before editing, progress notes in task body, question/decision routing,
  criteria flipped only on verification, `validate` -> `complete`
  (accept-revision rule), release-on-block.
- Soften explore.md task-creation rule for findings that must persist.
- Neutral openai.yaml prompt/short_description ("plan or execute").
- SKILL.md: prefer typed MCP tools when dyad_workspace is connected; CLI is
  the fallback.

## Non-goals (audit "leave alone")

- init.md pointer-only block design, decide.md/SKILL.md question-reporting
  rule, protocol/v1.md schemas: unchanged.

## Progress / evidence (2026-12-25)

- SKILL.md description rewritten as a context pointer (writing-for-agents): one trigger per branch — durable context / plan / decision / execute loop — leading word "execute loop"; execute row + playbook link added; CLI-first creation wording flipped to typed-MCP-first with CLI fallback; lines 67-68 prohibition replaced with positive execute-loop guidance (plan alone authorizes nothing; the human change request does, under a claimed task).
- New references/execute.md mirrors plan.md rigor with a checkable completion bound per section.
- explore.md softened for findings that must persist; openai.yaml neutral prompt + short description (validate_skills: short_description 25-64 chars satisfied).
- Verified: `go test ./skills/...` ok (embed verbatim incl. execute.md); `.venv/bin/python scripts/validate_skills.py` OK, 0 errors 0 warnings (uv CLI version pin rejects local uv 0.13.5, so the project venv was used directly). Protocol/init/question-reporting unchanged.
