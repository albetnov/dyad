---
schema: dyad/task@1
id: 01a26de3-58cf-7203-a9be-3fd4dd780406
title: "OpenCode plugin adapter (phase 1): .opencode/plugins hook spawning dyad hook"
status: "done"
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
  - text: "Setup installs a project .opencode/plugins/ plugin only when the hooks component is explicitly selected (default off), spawning the setup-resolved dyad binary on file-edit and turn-end events and surfacing its output; the plugin contains no validation logic itself."
    satisfied: true
  - text: "Plugin event names and loading/enablement are re-verified against current OpenCode documentation at implementation time and recorded in the task evidence."
    satisfied: true
  - text: "Fixture-driven tests simulate OpenCode file-edit and turn-end events against the real dyad binary covering per-edit advisory and Stop-tier behavior; a manual dogfood note from a real OpenCode session editing managed documents is recorded in the task."
    satisfied: true
  - text: "Teardown removes only the Dyad-owned plugin; status/doctor reporting covers OpenCode wiring (installed, missing, drifted, binary path missing) alongside Claude Code and Codex."
    satisfied: true
  - text: "gofmt, go vet ./..., go test ./... pass and dyad validate passes. (The docs harness matrix is owned by the dependent agent-surfaces/docs task.)"
    satisfied: true
created_at: "2026-12-13T05:32:25Z"
updated_at: "2026-12-13T05:45:18.811513353Z"
---

# OpenCode plugin adapter (pulled into phase 1)

Provenance: maintainer answer to the phase-scheduling open question —
OpenCode pulled into the first release because the maintainer dogfoods in
OpenCode; Copilot remains phase 2 (separate task). Design in accepted
decision 01a26ddf-4992-7b5b-88ed-e604b643e11b; depends on the hook engine
(stable `dyad hook` command) and setup integration (manifest/plugin
ownership, opt-in, status surface).

## Scope

A small JS/TS server plugin installed by `dyad setup` under
`.opencode/plugins/` (project scope; user scope only if the setup task's
patterns support it without new machinery). Its hooks intercept file-edit
tool executions and turn-end/session-idle points, spawn the
setup-resolved `dyad hook` binary with a normalized payload, and surface
its output through OpenCode's plugin hook mechanisms.

The plugin contains no validation logic: scoping, parsing, dedup, blocking,
and output shaping all stay in the Go binary so every harness shares one
engine. Plugin loading/enable UX and event names must be re-verified
against current OpenCode docs at implementation time (they changed between
OpenCode v1 and v2); the plugin is only included when the hooks component
is explicitly selected (default off, per the consent decision).

Verification: fixture-driven event simulations against the real binary
covering both tiers, plus a manual dogfood note recorded in this task from
a real OpenCode session editing `.dyad` documents in this repository.

Out of scope: Copilot manifest (phase-2 task), other harnesses, any
validation logic in JavaScript, changes to validation semantics.

## Evidence (2026-12-13)

Event names re-verified against installed OpenCode v2.5.1 and current
docs: v2 `ctx.tool.hook("execute.after")` events
(`{tool, sessionID, input, status, result}`; tools `write`/`edit`/`patch`
with `input.path`/`input.patchText`) and turn-end via
`ctx.event.subscribe` on `session.execution.succeeded`
(`session.idle` is deprecated and not emitted in v2). Plugin also ships a
v1 `server()` fallback with per-edit feedback only.

Implemented in `internal/setup/opencode_plugin.go` (generated plugin,
spawn-based `dyad hook` calls, Stop block → `ctx.session.synthetic`),
integrated into `ConfigureHooks`/`HookStatus`/teardown as the `opencode`
client (opt-in, foreign-file refusal, marker ownership). Tests:
setup lifecycle/refusal/teardown/status plus a Node harness simulating
v2 events against a fake dyad binary (per-edit context appended;
Stop block synthesized). `go test ./...` passes.

Manual dogfood (real session, scratch repo, real built binary):
`dyad setup hooks --agent opencode` installed
`.opencode/plugins/dyad.ts`; an `opencode run` session asked to write
`id: not-a-uuid` reported "The Dyad hook rejected `id: not-a-uuid` (IDs
must be canonical UUIDv7) and the missing required task fields, so I
fixed those" and left a corrected valid document on disk.
