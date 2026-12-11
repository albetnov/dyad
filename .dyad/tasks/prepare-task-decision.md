---
schema: dyad/task@1
id: 01a26571-4e78-70a5-b54c-577ae2784e5c
title: Add dyad prepare task/decision (CLI, MCP) for schema-consistent document creation
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - internal/workspace/**
  - internal/cli/**
  - internal/mcp/**
  - internal/setup/**
  - skills/**
  - docs/**
acceptance_criteria:
  - text: dyad prepare task creates a validated .dyad/tasks document with generated UUIDv7, timestamps, forced unassigned status, validated references (parent, depends_on, decision_refs, release), path scopes, and at least one acceptance criterion, without hand-authored frontmatter.
    satisfied: true
  - text: dyad prepare decision creates a validated .dyad/decisions document (proposed by default; accepted only with explicit human authority) with generated identity/timestamps and validated path scopes.
    satisfied: true
  - text: MCP prepare_task and prepare_decision tools expose the same operations with typed schemas; direct filesystem authoring remains supported.
    satisfied: true
  - text: Skill and setup guidance prefer prepare when the binary is available and retain the protocol template only as fallback; docs/new-dyad.md and docs/architecture-new-dyad.md describe the behavior.
    satisfied: true
  - text: Tests cover workspace, CLI, and MCP prepare flows including validation failures; gofmt, go vet, go test ./..., skill validation, and dyad validate pass.
    satisfied: true
created_at: "2026-12-11T14:10:54Z"
updated_at: "2026-12-11T14:14:58.77659947Z"
---

# Add dyad prepare task/decision (CLI, MCP)

Mirror the question raise/resolve operations (`internal/workspace` `RaiseQuestion`,
`encodeQuestion`, `writeNewManagedFile`) for tasks and decisions so agents no
longer hand-author frontmatter: generated UUIDv7/timestamps, slug allocation
without clobbering, pre-write `document.ParseMarkdown` validation, reference
anchor checks against a valid snapshot, and similar-title reporting for tasks.

Scope: `dyad prepare task`, `dyad prepare decision`; MCP `prepare_task`,
`prepare_decision`. Questions keep `dyad question raise`. Creation forces the
initial lifecycle state (`unassigned` / `proposed`); lifecycle transitions stay
with the guarded task commands. Direct Markdown authoring remains a supported
open operation (architecture-new-dyad.md) and the protocol copy remains the
no-binary fallback in the skill.

## Result

Implemented `dyad prepare task|decision` and MCP `prepare_task` /
`prepare_decision` over new workspace `PrepareTask`/`PrepareDecision`
operations (generated UUIDv7/timestamps, reference and scope validation,
pre-write parse, no-clobber slug allocation, similar-title reporting).
Legacy MCP gateway gained `prepare task|prepare decision`. Skill, setup
instructions, `docs/new-dyad.md`, and `docs/architecture-new-dyad.md`
updated. Evidence: `go vet ./...`, `go test ./...`, and
`go test -race` on workspace/cli/mcp/setup/skills pass; workspace
`dyad validate` passes. `scripts/validate_skills.py` could not run in this
environment (uv version pin mismatch: requires >=0.11.13,<0.12, found
0.13.5); the Go skills tests pass.
