---
schema: dyad/task@1
id: 01a26ddf-cc55-76e8-a48b-3cfb79125c34
title: "Phase 2 harness adapter: Copilot committed hook manifest"
status: unassigned
parent_id: null
depends_on:
  - "01a26ddf-6df9-757b-b33e-d8b92fa15855"
  - "01a26ddf-8cd7-770d-8f1a-23182c1f856a"
decision_refs:
  - "01a26ddf-4992-7b5b-88ed-e604b643e11b"
release_id: null
path_scopes:
  - "internal/setup/**"
  - "skills/**"
  - "docs/**"
acceptance_criteria:
  - text: "Copilot: setup can install a committed .github/hooks/dyad.json manifest invoking the dyad hook command, presented as a shared default-branch opt-in, with merge-safe apply, conflict reporting, and teardown removing only Dyad entries."
    satisfied: false
  - text: "Fixture-driven tests simulate Copilot events against the real dyad binary covering per-edit advisory and Stop-tier behavior where Copilot supports them."
    satisfied: false
  - text: "Status/doctor reporting covers Copilot wiring (installed, missing, drifted, binary path missing) alongside the phase-1 harnesses (Claude Code, Codex, OpenCode); other harnesses remain on the documented instruction fallback."
    satisfied: false
  - text: "Docs update harness support matrix with per-harness trust/loading caveats; gofmt, go vet ./..., go test ./... pass and dyad validate passes."
    satisfied: false
created_at: "2026-12-13T05:28:33Z"
updated_at: "2026-12-13T05:32:21Z"
---

# Phase 2 harness adapter: Copilot committed hook manifest

Provenance: phase 2 of accepted decision
01a26ddf-4992-7b5b-88ed-e604b643e11b; depends on the hook engine (stable
`dyad hook` command interface) and setup integration (manifest ownership,
status surface). Scheduling settled by the maintainer 2026-12-13: the
OpenCode plugin was pulled into phase 1 as a separate task because the
maintainer dogfoods in OpenCode; Copilot stays phase 2.

## Scope

- GitHub Copilot: generate/commit guidance for `.github/hooks/dyad.json`
  wiring the same `dyad hook` command (per-edit events where Copilot
  supports them; Copilot loads hooks from the default branch, so this is a
  shared, team-visible opt-in that setup must present as such, never a
  silent local toggle). Setup integration follows phase-1 ownership rules:
  merge-safe, conflict-reporting, teardown removes only Dyad entries.

Verification: fixture-driven Copilot event simulations against the real
binary (no live Copilot cloud run required). Update the phase-1 status
surface to report Copilot wiring.

Out of scope: the OpenCode plugin adapter (separate phase-1 task),
Cursor/Pi/Zed/omp/agy adapters (fall back to instructions
until each exposes a supported hook), blocking writes pre-tool-use, any
change to validation semantics.
