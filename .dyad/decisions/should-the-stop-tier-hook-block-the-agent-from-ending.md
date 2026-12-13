---
schema: dyad/decision@1
id: "01a26de3-dd11-7e41-9012-71fb2f1ac0ff"
title: "Should the Stop-tier hook block the agent from ending its turn when full validation fails, or should it only return advisory findings like Impeccable's per-edit pass?"
status: "accepted"
context: "Resolves open question 01a26ddf-e7a1-7b5d-af44-3321d36e1608: Should the Stop-tier hook block the agent from ending its turn when full validation fails, or should it only return advisory findings like Impeccable's per-edit pass?\n\nBlocks the Stop-tier and loop-cap criteria of the hook-engine task. Options: (1) Recommended: block at most once per distinct diagnostic set per session, advisory afterwards, with per-edit tier always advisory and never blocking writes; (2) advisory only at both tiers (Impeccable never blocks writes; its Stop pass returns context on Claude Code/Codex); (3) block every Stop until validation is clean (rejected risk: turn loops and agent frustration, mitigated only by harness stop-loop flags). Scope: internal/cli/**, internal/workspace/**."
options_considered: []
decision: "Maintainer answered 2026-12-13: option 1 — the Stop tier blocks at most once per distinct diagnostic set per session and is advisory afterwards; the per-edit tier is always advisory and never blocks writes. Recorded in accepted umbrella decision 01a26ddf-4992-7b5b-88ed-e604b643e11b and the hook-engine task criteria."
consequences: "Agents get one enforced fix opportunity per new problem set at turn end without turn loops; unchanged problems do not re-block. The hook-engine loop-cap criterion is settled."
decided_at: "2026-12-13T05:32:59Z"
superseded_at: null
superseded_by_id: null
supersedes_id: null
path_scopes:
  - "internal/cli/**"
  - "internal/workspace/**"
created_at: "2026-12-13T05:32:59Z"
updated_at: "2026-12-13T05:32:59Z"
---

## Decision

Maintainer answered 2026-12-13: option 1 — the Stop tier blocks at most once per distinct diagnostic set per session and is advisory afterwards; the per-edit tier is always advisory and never blocks writes. Recorded in accepted umbrella decision 01a26ddf-4992-7b5b-88ed-e604b643e11b and the hook-engine task criteria.

## Consequences

Agents get one enforced fix opportunity per new problem set at turn end without turn loops; unchanged problems do not re-block. The hook-engine loop-cap criterion is settled.
