---
schema: dyad/decision@1
id: "01a26de3-f1d7-74b9-89cd-432f837507b3"
title: "Should phase 2 (Copilot manifest and OpenCode plugin) stay sequenced after the Claude Code/Codex phase 1, or should the OpenCode adapter be pulled into the first release so this repository can dogfood hooks in OpenCode sessions?"
status: "accepted"
context: "Resolves open question 01a26ddf-ff87-7499-b70a-ed7ac9e7ddde: Should phase 2 (Copilot manifest and OpenCode plugin) stay sequenced after the Claude Code/Codex phase 1, or should the OpenCode adapter be pulled into the first release so this repository can dogfood hooks in OpenCode sessions?\n\nBlocks scheduling/scope of the phase-2 task, not phase 1. Options: (1) Recommended: keep phase 1 Claude Code/Codex only (shared payload/command-manifest shape, lowest risk), phase 2 after; (2) pull only the OpenCode plugin adapter into the first release for dogfooding here, Copilot later; (3) ship all four harnesses in the first release. Note OpenCode hooks are a JS/TS plugin spawning the binary (no JSON command manifest), so it is the most divergent adapter. Scope: internal/setup/**, skills/**, docs/**."
options_considered: []
decision: "Maintainer answered 2026-12-13: option 2 — pull only the OpenCode plugin adapter into the first release (the maintainer dogfoods in OpenCode), as its own phase-1 task depending on the hook engine and setup integration; Copilot remains phase 2. Recorded in accepted umbrella decision 01a26ddf-4992-7b5b-88ed-e604b643e11b; the phase-2 task is now Copilot-only."
consequences: "First release covers Claude Code, Codex, and OpenCode; Copilot follows in phase 2. OpenCode dogfood evidence is part of the first release. The phase-2 task scope is settled."
decided_at: "2026-12-13T05:33:04Z"
superseded_at: null
superseded_by_id: null
supersedes_id: null
path_scopes:
  - "internal/setup/**"
  - "skills/**"
  - "docs/**"
created_at: "2026-12-13T05:33:04Z"
updated_at: "2026-12-13T05:33:04Z"
---

## Decision

Maintainer answered 2026-12-13: option 2 — pull only the OpenCode plugin adapter into the first release (the maintainer dogfoods in OpenCode), as its own phase-1 task depending on the hook engine and setup integration; Copilot remains phase 2. Recorded in accepted umbrella decision 01a26ddf-4992-7b5b-88ed-e604b643e11b; the phase-2 task is now Copilot-only.

## Consequences

First release covers Claude Code, Codex, and OpenCode; Copilot follows in phase 2. OpenCode dogfood evidence is part of the first release. The phase-2 task scope is settled.
