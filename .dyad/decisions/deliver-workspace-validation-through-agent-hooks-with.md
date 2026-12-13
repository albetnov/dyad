---
schema: dyad/decision@1
id: 01a26ddf-4992-7b5b-88ed-e604b643e11b
title: "Deliver workspace validation through agent hooks with instruction fallback"
status: "accepted"
context: "Agents are told to run dyad validate before guarded completion and after managed-document changes, but compliance depends on the agent remembering; feedback arrives at completion instead of while edits are in context. Impeccable hooks demonstrate deterministic per-edit plus turn-end checks delivered through harness hooks."
options_considered:
  - "Instruction-only validation (status quo)"
  - "Persistent digest-keyed validation-result cache"
  - "Hook-delivered two-tier validation with instruction fallback (chosen)"
decision: "Add a hidden dyad hook command fed by harness PostToolUse and Stop events: per-edit single-file parse feedback, plus one deduped full validation at turn end when managed documents were touched. Session state is ephemeral dedup/touched tracking in XDG state, not a validation cache. dyad setup installs harness manifests as an explicit plan-guarded opt-in component (default off, local consent recorded the same way Impeccable records hook.consent); instructions and skill become hook-first with manual dyad validate fallback for unwired harnesses. The Stop tier blocks at most once per distinct diagnostic set per session and is advisory thereafter; shell-mediated edits are detected at Stop via git status on .dyad/**. Phase 1: Claude Code, Codex, and the OpenCode plugin adapter (pulled forward because the maintainer dogfoods in OpenCode). Phase 2: Copilot committed manifest. CI dyad validate gate unchanged."
consequences: "Validation runs whether or not the agent remembers and findings arrive in context; duplicate skill-close and pre-completion scans collapse. Costs: safe merging/teardown of shared harness settings, drift/status reporting, explicit default-off opt-in because hooks run the dyad binary unsandboxed, one-block-per-distinct-set Stop caps, and a git status check at Stop for shell-mediated edits. No persistent validation cache is introduced."
decided_at: "2026-12-13T05:32:21Z"
superseded_at: null
superseded_by_id: null
supersedes_id: null
path_scopes:
  - "internal/cli/**"
  - "internal/workspace/**"
  - "internal/setup/**"
  - "skills/**"
  - "docs/**"
created_at: "2026-12-13T05:27:59Z"
updated_at: "2026-12-13T05:32:21Z"
---

# Hook-delivered validation with instruction fallback (accepted)

## Problem

Agents are instructed to run `dyad validate` before guarded completion (setup
instructions, `internal/setup/setup.go`) and after managed documents change
(the `dyad` skill, `skills/dyad/SKILL.md`). Like Impeccable's detector, this
only happens when the agent remembers: sessions that skip the step fail later
at guarded operations or ship invalid documents. Validation feedback also
arrives late — at completion rather than while an invalid edit is still in
context.

## Chosen direction (accepted 2026-12-13)

Deliver validation through agent hooks, inspired by Impeccable hooks
(<https://impeccable.style/docs/hooks/>), keeping instructions as the fallback
for unwired harnesses:

- A hidden `dyad hook` command in the binary consumes harness JSON payloads
  on stdin (Claude Code/Codex shape first). No detector engine download or
  launcher script is needed; Dyad diagnostics already carry code, path,
  line, field, message, and remediation.
- Two tiers. Per-edit (`PostToolUse` on Edit/Write/MultiEdit touching
  `.dyad/**/*.md` or `manifest.yaml`): parse only the touched file and return
  its document diagnostics as advisory context. Turn-end (`Stop`): if the
  session touched managed documents, run the existing full workspace
  validation once, deduped so unchanged/clean passes stay silent.
- Session state is ephemeral dedup state only (touched digests, last
  reported diagnostic fingerprint, block count) under the XDG state path,
  keyed by repository root + session id. It is not a validation cache: the
  Stop tier re-reads and revalidates whenever touched content changed. No
  persistent validation-result cache is introduced; the search index parse
  cache remains the only derived parse cache and is not consulted for
  validation verdicts.
- `dyad setup` installs harness hook manifests as an explicit, plan-guarded
  component (merge into shared settings, never overwrite unrelated entries;
  refuse malformed manifests; teardown removes only Dyad entries). Settled
  2026-12-13: default off like Impeccable — the component is included only
  when explicitly selected, local consent is recorded separately from
  shared manifests, and harness trust prompts remain the harness's own.
  The Stop tier blocks at most once per distinct diagnostic set per session
  and is advisory thereafter; shell-mediated edits are detected at Stop via
  `git status` on `.dyad/**` (maintainer answers recorded on the linked
  questions).
- Instructions and the skill are reworded to hook-first with an explicit
  manual fallback when hooks are unwired (the `MANUAL_DETECTOR_REQUIRED`
  pattern), so Claude/Codex/Copilot/OpenCode agents that cannot use hooks
  retain today's behavior.
- Phase 1 covers Claude Code and Codex command hooks plus the OpenCode
  plugin adapter (`.opencode/plugins/` JS spawning the `dyad hook`
  command), pulled forward because the maintainer dogfoods in OpenCode.
  Phase 2 adds Copilot (committed `.github/hooks/dyad.json`). Other
  harnesses fall back to instructions until they expose a suitable hook.
- CI is unchanged: hooks never run there, and the `dyad validate` PR gate
  remains the authoritative check (`docs/architecture-new-dyad.md`).

## Consequences

Positive: validation happens whether or not the agent remembers; findings
arrive while edits are in context; the duplicate full scans from
skill-close plus pre-completion gating collapse into the Stop pass;
works for agents that never loaded the skill, as long as setup installed
the manifests.

Costs/risks: setup/teardown must merge shared harness settings safely and
report drift (a hooks-status/doctor surface); hooks run the `dyad` binary
unsandboxed with the agent's environment, so manifests must point at the
binary resolved at setup time and opt-in is explicit and default-off;
shell-mediated edits bypass file-edit hooks and are caught by a
`git status` check at Stop; Stop blocking is capped at one block per
distinct diagnostic set per session.

## Alternatives considered

- Instruction-only (status quo): simplest, but unreliable by construction.
- Persistent validation cache keyed by digest: rejected in discussion —
  parsing is a minor cost versus read/hash/git work, cache open/integrity
  overhead exceeded savings at current scale (validate ~28ms vs indexed
  search ~42ms on this repository), and a verdict cache adds invalidation
  and rule-version hazards.
- Blocking writes (`PreToolUse` gate): rejected for the per-edit tier —
  multi-file edits are legitimately transiently invalid; only the Stop
  tier sees a coherent set.
