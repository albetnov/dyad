---
schema: dyad/decision@1
id: "01a26de3-d22d-7c1b-94cd-cdd6139bb90d"
title: "Should Dyad hooks be an explicit opt-in during dyad setup (default off), given that hooks run the dyad binary unsandboxed with the agent's environment and each harness additionally requires its own trust approval?"
status: "accepted"
context: "Resolves open question 01a26ddf-dc74-7623-8f48-5f834774607a: Should Dyad hooks be an explicit opt-in during dyad setup (default off), given that hooks run the dyad binary unsandboxed with the agent's environment and each harness additionally requires its own trust approval?\n\nBlocks criterion 1 of the setup-integration task (default/opt-in behavior of the hooks component). Options: (1) Recommended: explicit opt-in component in the setup plan, default off, separately recorded local consent like Impeccable hook.consent, harness trust prompt still required; (2) default on whenever Claude Code/Codex setup components are selected; (3) shared committed manifests for all harnesses (Copilot-style) as the default. Scope: internal/setup/**, internal/cli/**."
options_considered: []
decision: "Maintainer answered 2026-12-13: option 1 — hooks are default-off like Impeccable. The hooks component is included in a dyad setup plan only when explicitly selected, local consent is recorded separately from shared manifests, and each harness trust prompt still applies. Recorded in accepted umbrella decision 01a26ddf-4992-7b5b-88ed-e604b643e11b and the setup-integration task criteria."
consequences: "Setup never silently enables unsandboxed hook execution; users who do not select hooks keep today's instruction-based validation. The setup task criterion is settled and no longer contingent."
decided_at: "2026-12-13T05:32:56Z"
superseded_at: null
superseded_by_id: null
supersedes_id: null
path_scopes:
  - "internal/setup/**"
  - "internal/cli/**"
created_at: "2026-12-13T05:32:56Z"
updated_at: "2026-12-13T05:32:56Z"
---

## Decision

Maintainer answered 2026-12-13: option 1 — hooks are default-off like Impeccable. The hooks component is included in a dyad setup plan only when explicitly selected, local consent is recorded separately from shared manifests, and each harness trust prompt still applies. Recorded in accepted umbrella decision 01a26ddf-4992-7b5b-88ed-e604b643e11b and the setup-integration task criteria.

## Consequences

Setup never silently enables unsandboxed hook execution; users who do not select hooks keep today's instruction-based validation. The setup task criterion is settled and no longer contingent.
