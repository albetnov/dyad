---
schema: dyad/task@1
id: 01a26ddf-a959-710d-b419-0d264cf8b7c9
title: "Agent surfaces and docs: hook-first validation wording with manual fallback"
status: "done"
parent_id: null
depends_on:
  - "01a26ddf-6df9-757b-b33e-d8b92fa15855"
  - "01a26ddf-8cd7-770d-8f1a-23182c1f856a"
  - "01a26de3-58cf-7203-a9be-3fd4dd780406"
decision_refs:
  - "01a26ddf-4992-7b5b-88ed-e604b643e11b"
release_id: null
path_scopes:
  - "skills/**"
  - "internal/setup/**"
  - "internal/mcp/**"
  - "docs/**"
  - "README.md"
acceptance_criteria:
  - text: "Setup-installed instructions tell agents validation is automatic when hooks are wired and they must run dyad validate themselves before guarded completion when hooks are unwired, declined, or the binary is absent; no wording claims hook validation that did not run."
    satisfied: true
  - text: "Skill shared behavior and all five playbooks use the same hook-first/manual-fallback rule with actual-result reporting, and missing-binary draft behavior still forbids claiming validated state."
    satisfied: true
  - text: "MCP server instructions mention hook-delivered validation where wired while keeping validate_workspace as the typed manual path."
    satisfied: true
  - text: "docs/new-dyad.md, docs/architecture-new-dyad.md, and the canonical protocol (including its byte-identical skill copy) describe both hook tiers, ephemeral session dedup state, opt-in/trust, shell-edit limits, and the unchanged authoritative CI dyad validate gate."
    satisfied: true
  - text: "scripts/validate_skills.py passes, protocol copies remain byte-identical, gofmt/vet/test pass for touched packages, and dyad validate passes."
    satisfied: true
created_at: "2026-12-13T05:28:24Z"
updated_at: "2026-12-13T05:46:38.172086592Z"
---

# Agent surfaces and docs: hook-first validation with manual fallback

Provenance: depends on the hook engine and setup integration tasks; design
in accepted decision 01a26ddf-4992-7b5b-88ed-e604b643e11b.

## Scope

Reword every shipped agent surface from instruction-only validation to
hook-first with an explicit unwired fallback, mirroring Impeccable's
`MANUAL_DETECTOR_REQUIRED` pattern:

- Setup-installed instructions (`internal/setup/setup.go`): replace
  "run `dyad validate` before guarded completion" with wording that
  validation runs automatically when hooks are wired, and the agent must
  run `dyad validate` itself when they are not (other harnesses, hooks
  declined, binary absent). Guarded completion itself still validates
  internally; the instruction remains the fallback guarantee.
- Skill (`skills/dyad/SKILL.md` shared behavior plus init/explore/plan/
  decide/refine playbooks): "after managed documents change" now reads
  "the hook validates when wired; run the existing Dyad validation
  capability yourself when it is not, and report the actual result" —
  never claim hook validation that did not run. Missing-binary draft
  behavior is unchanged.
- MCP server instructions (`internal/mcp/server.go`): name hook-delivered
  validation where wired and keep `validate_workspace` as the typed manual
  path; direct filesystem edits remain the agent's authoring route.
- Product/architecture docs (`docs/new-dyad.md`,
  `docs/architecture-new-dyad.md`, canonical protocol in `docs/protocol/v1.md`
  and its byte-identical skill copy): document the two tiers, session-state
  dedup (not a cache), opt-in/trust, shell-edit limits, and that the CI
  `dyad validate` gate is unchanged and authoritative. README quick-start
  mentions hooks only if install flow changes; keep README lean per
  AGENTS.md.

Out of scope: implementing phase-2 harnesses (separate task), changing
validation rules or diagnostics, changing the CI gate.

## Evidence (2026-12-13)

Setup instructions (`internal/setup/setup.go`), skill shared behavior and
all five playbooks, and MCP server instructions are now hook-first with
an explicit manual `dyad validate`/`validate_workspace` fallback and
no-claims-without-running language. `docs/new-dyad.md` section 12,
`docs/architecture-new-dyad.md` hybrid collaboration section, and the
canonical protocol (`docs/protocol/v1.md`, copied byte-identical to the
skill reference) document both tiers, ephemeral session dedup state,
default-off opt-in/trust, shell-edit detection, and the unchanged CI
gate. Checks: `scripts/validate_skills.py` passes (via the project venv;
the environment's `uv` 0.13.5 does not satisfy the repo's `<0.12` pin),
protocol copies byte-identical (`cmp`), `go vet ./...`, touched-package
tests, and `dyad validate` pass.
