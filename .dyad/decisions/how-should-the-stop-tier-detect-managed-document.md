---
schema: dyad/decision@1
id: "01a26de3-e7b4-7553-a417-8e8ac82a7130"
title: "How should the Stop tier detect managed-document changes made through shell tools (sed, scripts, python) that bypass Edit/Write PostToolUse hooks?"
status: "accepted"
context: "Resolves open question 01a26ddf-f3aa-7e5e-bc76-3d9572d22d92: How should the Stop tier detect managed-document changes made through shell tools (sed, scripts, python) that bypass Edit/Write PostToolUse hooks?\n\nBlocks the Stop-tier trigger criterion of the hook-engine task. Options: (1) Recommended: at Stop, also check git status for .dyad/** changes not covered by session touches (Dyad already shells to git for tracking checks), no bash parsing; (2) rely on tracked PostToolUse touches only and accept shell edits are caught only by guarded operations or manual validate; (3) match Bash PostToolUse payloads and heuristically parse commands mentioning .dyad paths (fragile, false positives). Scope: internal/cli/**, internal/workspace/**."
options_considered: []
decision: "Maintainer answered 2026-12-13: option 1 — at Stop, also check git status on .dyad/** for changes not covered by session touches; no Bash payload parsing. Recorded in accepted umbrella decision 01a26ddf-4992-7b5b-88ed-e604b643e11b and the hook-engine task criteria."
consequences: "Shell-mediated edits trigger the Stop-tier full validation like file-tool edits, at the cost of one git status call per Stop when session state is present. The hook-engine trigger criterion is settled."
decided_at: "2026-12-13T05:33:02Z"
superseded_at: null
superseded_by_id: null
supersedes_id: null
path_scopes:
  - "internal/cli/**"
  - "internal/workspace/**"
created_at: "2026-12-13T05:33:02Z"
updated_at: "2026-12-13T05:33:02Z"
---

## Decision

Maintainer answered 2026-12-13: option 1 — at Stop, also check git status on .dyad/** for changes not covered by session touches; no Bash payload parsing. Recorded in accepted umbrella decision 01a26ddf-4992-7b5b-88ed-e604b643e11b and the hook-engine task criteria.

## Consequences

Shell-mediated edits trigger the Stop-tier full validation like file-tool edits, at the cost of one git status call per Stop when session state is present. The hook-engine trigger criterion is settled.
