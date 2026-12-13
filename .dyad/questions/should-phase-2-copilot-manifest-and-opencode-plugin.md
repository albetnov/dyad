---
schema: dyad/question@1
id: "01a26ddf-ff87-7499-b70a-ed7ac9e7ddde"
question: "Should phase 2 (Copilot manifest and OpenCode plugin) stay sequenced after the Claude Code/Codex phase 1, or should the OpenCode adapter be pulled into the first release so this repository can dogfood hooks in OpenCode sessions?"
priority: "medium"
status: "resolved"
task_id: "01a26ddf-cc55-76e8-a48b-3cfb79125c34"
release_id: null
path_scopes:
  - "internal/setup/**"
  - "skills/**"
  - "docs/**"
resolution_decision_id: "01a26de3-f1d7-74b9-89cd-432f837507b3"
resolved_at: "2026-12-13T05:33:04Z"
created_at: "2026-12-13T05:28:46Z"
updated_at: "2026-12-13T05:33:04Z"
---

## Context

Blocks scheduling/scope of the phase-2 task, not phase 1. Options: (1) Recommended: keep phase 1 Claude Code/Codex only (shared payload/command-manifest shape, lowest risk), phase 2 after; (2) pull only the OpenCode plugin adapter into the first release for dogfooding here, Copilot later; (3) ship all four harnesses in the first release. Note OpenCode hooks are a JS/TS plugin spawning the binary (no JSON command manifest), so it is the most divergent adapter. Scope: internal/setup/**, skills/**, docs/**.

## Unresolved

No decision has been recorded for this question. Resolve it by recording a decision (for example `dyad question resolve 01a26ddf-ff87-7499-b70a-ed7ac9e7ddde`), which links the decision back to this question.
