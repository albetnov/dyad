---
schema: dyad/question@1
id: "01a26ddf-f3aa-7e5e-bc76-3d9572d22d92"
question: "How should the Stop tier detect managed-document changes made through shell tools (sed, scripts, python) that bypass Edit/Write PostToolUse hooks?"
priority: "medium"
status: "resolved"
task_id: "01a26ddf-6df9-757b-b33e-d8b92fa15855"
release_id: null
path_scopes:
  - "internal/cli/**"
  - "internal/workspace/**"
resolution_decision_id: "01a26de3-e7b4-7553-a417-8e8ac82a7130"
resolved_at: "2026-12-13T05:33:02Z"
created_at: "2026-12-13T05:28:43Z"
updated_at: "2026-12-13T05:33:02Z"
---

## Context

Blocks the Stop-tier trigger criterion of the hook-engine task. Options: (1) Recommended: at Stop, also check git status for .dyad/** changes not covered by session touches (Dyad already shells to git for tracking checks), no bash parsing; (2) rely on tracked PostToolUse touches only and accept shell edits are caught only by guarded operations or manual validate; (3) match Bash PostToolUse payloads and heuristically parse commands mentioning .dyad paths (fragile, false positives). Scope: internal/cli/**, internal/workspace/**.

## Unresolved

No decision has been recorded for this question. Resolve it by recording a decision (for example `dyad question resolve 01a26ddf-f3aa-7e5e-bc76-3d9572d22d92`), which links the decision back to this question.
