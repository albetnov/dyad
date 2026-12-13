---
schema: dyad/task@1
id: 01a26ddf-8cd7-770d-8f1a-23182c1f856a
title: "Setup integration: install Claude Code and Codex hook manifests for dyad validate"
status: "done"
parent_id: null
depends_on:
  - "01a26ddf-6df9-757b-b33e-d8b92fa15855"
decision_refs:
  - "01a26ddf-4992-7b5b-88ed-e604b643e11b"
release_id: null
path_scopes:
  - "internal/setup/**"
  - "internal/cli/**"
acceptance_criteria:
  - text: "dyad setup plan includes a hooks component that is default-off and included only when explicitly selected, with local consent recorded separately from shared manifests (settled maintainer decision, like Impeccable); preview shows exact manifest files and is covered by the existing plan-digest guard."
    satisfied: true
  - text: "Applying setup merges Dyad PostToolUse and Stop entries (pointing at the setup-resolved dyad binary, not a bare PATH name) into .claude/settings.local.json and .codex/hooks.json, preserving unrelated settings/hooks, refusing malformed JSON without overwriting it, and reporting that the harness trust step remains the user's."
    satisfied: true
  - text: "Updating or tearing down setup removes or rewrites only Dyad-owned hook entries, leaves foreign entries and files intact, and reports conflicts through existing setup conflict reporting."
    satisfied: true
  - text: "A status/doctor surface reports hook wiring truth from disk (installed, missing, drifted, binary path missing) for Claude Code and Codex without requiring a live agent session."
    satisfied: true
  - text: "Tests cover dry-run planning, merge with pre-existing foreign hooks, malformed manifest refusal, update/teardown ownership, and status reporting; gofmt, go vet ./..., and go test ./... pass."
    satisfied: true
created_at: "2026-12-13T05:28:16Z"
updated_at: "2026-12-13T05:40:51.848050828Z"
---

# Setup integration: install Claude Code/Codex hook manifests

Provenance: dependency of the hook engine task; design in accepted decision
01a26ddf-4992-7b5b-88ed-e604b643e11b. Consent settled by the maintainer
2026-12-13: default off like Impeccable — included only when explicitly
selected, local consent recorded separately from shared manifests.

## Scope

Extend `dyad setup` (project scope first) with a hooks component that
installs phase-1 harness manifests pointing at the `dyad hook` command from
the hook-engine task, using the binary resolved at setup time (the same
resolution MCP setup already uses — never a bare PATH lookup that could be
shadowed):

- Claude Code: entries in `.claude/settings.local.json` (local,
  gitignored) for PostToolUse (Edit/Write/MultiEdit matcher) and Stop.
- Codex: entries in `.codex/hooks.json` for the equivalent events.

Repo/AGENTS.md constraints: setup merges into shared settings JSON —
unrelated hooks and keys are preserved byte-for-byte where untouched;
malformed JSON stops planning rather than being overwritten; the existing
plan-digest guard covers hook files; teardown removes only Dyad-owned
entries and leaves foreign entries intact. User-scope installs, only when
explicitly selected, follow the existing user-scope patterns (Codex user
instructions path, `CLAUDE_CONFIG_DIR` exclusivity) rather than inventing
new ones.

Add a verification surface mirroring Impeccable's `hooks status`/`doctor`:
resolve, from the manifests on disk, why mismatch reporting exists —
installed vs enabled vs binary missing/stale path — without needing a live
agent session. Extend the existing `dyad doctor` or setup status output;
do not add a second unrelated command unless the CLI shape demands it.

Out of scope: the hook engine itself (prior task), Copilot adapter
(phase-2 task) and OpenCode plugin (separate phase-1 task), changing
harness trust prompts (inform the user
in output that the harness must still approve/trust the hooks).

## Evidence (2026-12-13)

Implemented `setup.ConfigureHooks`/`HookStatus` (Claude
`.claude/settings.local.json`, Codex `.codex/hooks.json`; hujson-patch
merge preserving foreign hooks/settings, malformed refusal, plan digest,
resolved-binary command), `dyad setup hooks` plus default-off `--hooks`
on setup (including the interactive option), doctor hook-status output,
and hook-group teardown in `planHooksTeardown`. Tests in
`internal/setup/hooks_test.go` cover merge/idempotence, malformed refusal,
plan-guard/unknown client, teardown ownership, and status states.
`go vet ./...` and `go test ./...` pass. Smoke on a scratch repo:
`setup hooks` created `.codex/hooks.json` pointing at the built binary,
repeat preview reported `unchanged`, `doctor --json` reported codex
`installed`.
