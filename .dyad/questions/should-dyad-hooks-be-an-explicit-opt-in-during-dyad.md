---
schema: dyad/question@1
id: "01a26ddf-dc74-7623-8f48-5f834774607a"
question: "Should Dyad hooks be an explicit opt-in during dyad setup (default off), given that hooks run the dyad binary unsandboxed with the agent's environment and each harness additionally requires its own trust approval?"
priority: "high"
status: "resolved"
task_id: "01a26ddf-8cd7-770d-8f1a-23182c1f856a"
release_id: null
path_scopes:
  - "internal/setup/**"
  - "internal/cli/**"
resolution_decision_id: "01a26de3-d22d-7c1b-94cd-cdd6139bb90d"
resolved_at: "2026-12-13T05:32:56Z"
created_at: "2026-12-13T05:28:37Z"
updated_at: "2026-12-13T05:32:56Z"
---

## Context

Blocks criterion 1 of the setup-integration task (default/opt-in behavior of the hooks component). Options: (1) Recommended: explicit opt-in component in the setup plan, default off, separately recorded local consent like Impeccable hook.consent, harness trust prompt still required; (2) default on whenever Claude Code/Codex setup components are selected; (3) shared committed manifests for all harnesses (Copilot-style) as the default. Scope: internal/setup/**, internal/cli/**.

## Unresolved

No decision has been recorded for this question. Resolve it by recording a decision (for example `dyad question resolve 01a26ddf-dc74-7623-8f48-5f834774607a`), which links the decision back to this question.
