---
schema: dyad/task@1
id: 01a26ddf-6df9-757b-b33e-d8b92fa15855
title: "Hook engine: dyad hook command with per-edit parse and Stop full validation"
status: "done"
parent_id: null
depends_on: []
decision_refs:
  - "01a26ddf-4992-7b5b-88ed-e604b643e11b"
release_id: null
path_scopes:
  - "internal/cli/**"
  - "internal/workspace/**"
  - "internal/document/**"
acceptance_criteria:
  - text: "Hidden dyad hook command consumes Claude Code/Codex-shaped JSON payloads for post-tool-use and stop events from stdin; non-edit tools, non-.dyad paths, malformed payloads, and missing workspaces are silent exit-0 no-ops that never write files."
    satisfied: true
  - text: "Per-edit tier parses only the touched managed file, returns only that file diagnostics as advisory harness context, never blocks the write, and records touched path plus content digest in ephemeral session state under the XDG state path (nothing written into the repository)."
    satisfied: true
  - text: "Stop tier runs the existing full workspace validation when managed documents were touched since the last clean pass in this session, including shell-mediated edits detected via git status on .dyad/** (settled maintainer decision), stays silent when clean or unchanged, and never reuses a stored verdict instead of validating current files."
    satisfied: true
  - text: "Repeated identical diagnostic sets are reported once per session by fingerprint dedup, and Stop blocks at most once per distinct diagnostic set per session (advisory thereafter) so an agent turn cannot loop on hook feedback."
    satisfied: true
  - text: "Table-driven tests with recorded Claude Code/Codex payload fixtures cover both tiers, scoping, dedup, corrupt/missing session state degradation, and exit-code/output shapes; gofmt, go vet ./..., and go test ./... pass."
    satisfied: true
created_at: "2026-12-13T05:28:08Z"
updated_at: "2026-12-13T05:37:34.28766305Z"
---

# Hook engine: `dyad hook` command (Claude Code/Codex payloads)

Provenance: maintainer request to plan Impeccable-inspired hooks instead of
relying on agents remembering `dyad validate`; design in accepted decision
`deliver-workspace-validation-through-agent-hooks-with.md` (id
01a26ddf-4992-7b5b-88ed-e604b643e11b).

## Scope

Add a hidden, machine-facing `dyad hook` command (not a user workflow) that
harness manifests invoke. It reads one harness JSON payload from stdin,
normalizes the event (`post-tool-use`, `stop`), scopes work to managed
documents, and emits harness-shaped output on stdout/stderr/exit code.
Business logic lives in domain packages (workspace/document), not the CLI
adapter, per AGENTS.md. Phase 1 payload support: Claude Code and Codex
shapes, which share session/tool/file-path fields.

Events and tiers:

- `post-tool-use` (tier 1, advisory): only for Edit/Write/MultiEdit-style
  tools whose target path is under `.dyad/` (`**/*.md`, `manifest.yaml`).
  Parse only the touched file (encoding, frontmatter/YAML, schema/ID/field
  validation via the existing document parser, plus location-kind check if
  practical) and return that file's diagnostics as additional context.
  Never block the write. Record the touched repo-relative path and content
  digest in session state.
- `stop` (tier 2): if the session state shows managed-document touches
  since the last clean full pass, run the existing full
  `workspace.Validate`. Shell-mediated edits bypass tier 1, so at Stop also
  check `git status` on `.dyad/**` for changes not covered by session
  touches (settled maintainer decision; Dyad already shells to git for
  tracking checks). Report diagnostics deduped against what this session
  already surfaced; stay silent when clean or unchanged. Blocking: at most
  one block per distinct diagnostic set per session, advisory afterwards.

Session state: ephemeral JSON under the XDG state path (never in the
repository), keyed by canonical repo root + harness session id, holding
touched paths/digests, last reported diagnostic fingerprint, and stop-block
count. Corrupt/missing state degrades to stateless behavior (treat as
touched) rather than failing the turn. This state is dedup/trigger
bookkeeping only — it never supplies a validation verdict; tier 2 always
re-reads current files via `Validate`.

Failure behavior: malformed payloads, unknown tools/events, non-`.dyad`
paths, missing workspace, and hook-internal errors are silent no-ops with
exit 0 in tier 1 (a broken hook must not derail an agent session); tier 2
blocks at most once per distinct diagnostic set per session (settled
maintainer decision). No source files are ever written by the hook.

Out of scope: manifest installation (setup task), Copilot adapter
(phase-2 task) and OpenCode plugin adapter (separate phase-1 task), any
persistent validation cache, changes to `dyad validate`
semantics or the CI gate.

## Evidence (2026-12-13)

Implemented `internal/hook` (payload normalization, two-tier service,
XDG-state session store), `workspace.ValidateFile`/`DiscoverRoot`,
`app.GitCLI.DyadChangedPaths` (porcelain -z), and the hidden `dyad hook`
CLI command. Tests: `internal/hook` payload/table/store cases,
`internal/workspace` per-file validation, `internal/cli` end-to-end
payloads against a real initialized repo, `internal/app` porcelain
parser. `go vet ./...` and `go test ./...` pass. Manual smoke against a
scratch repo: Write of an invalid task returned PostToolUse
additionalContext, first Stop returned decision=block, repeat Stop
returned advisory systemMessage.
