---
schema: dyad/question@1
id: "01a26ddf-e7a1-7b5d-af44-3321d36e1608"
question: "Should the Stop-tier hook block the agent from ending its turn when full validation fails, or should it only return advisory findings like Impeccable's per-edit pass?"
priority: "high"
status: "resolved"
task_id: "01a26ddf-6df9-757b-b33e-d8b92fa15855"
release_id: null
path_scopes:
  - "internal/cli/**"
  - "internal/workspace/**"
resolution_decision_id: "01a26de3-dd11-7e41-9012-71fb2f1ac0ff"
resolved_at: "2026-12-13T05:32:59Z"
created_at: "2026-12-13T05:28:40Z"
updated_at: "2026-12-13T05:32:59Z"
---

## Context

Blocks the Stop-tier and loop-cap criteria of the hook-engine task. Options: (1) Recommended: block at most once per distinct diagnostic set per session, advisory afterwards, with per-edit tier always advisory and never blocking writes; (2) advisory only at both tiers (Impeccable never blocks writes; its Stop pass returns context on Claude Code/Codex); (3) block every Stop until validation is clean (rejected risk: turn loops and agent frustration, mitigated only by harness stop-loop flags). Scope: internal/cli/**, internal/workspace/**.

## Unresolved

No decision has been recorded for this question. Resolve it by recording a decision (for example `dyad question resolve 01a26ddf-e7a1-7b5d-af44-3321d36e1608`), which links the decision back to this question.
