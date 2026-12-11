---
schema: dyad/task@1
id: 01a263d8-dfe7-7375-8f74-255b7380b200
title: Restore low-friction open-question tracking (CLI, MCP, and reporting)
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - internal/cli/**
  - internal/mcp/**
  - internal/document/**
  - internal/coordination/**
  - internal/setup/**
  - skills/**
  - docs/**
acceptance_criteria:
  - text: Deterministic CLI and MCP question operations (raise, list, show, resolve) create and update validated .dyad/questions documents with generated identity and timestamps, anchor and priority validation, and duplicate detection, without hand-authored frontmatter.
    satisfied: true
  - text: Resolving a question records and links a decision document (proposed by default; accepted only on explicit human authority), stamps resolution_decision_id and resolved_at, preserves reciprocal links, and passes validation.
    satisfied: true
  - text: Always-on agent instructions (setup guidance, MCP instructions, and skill shared behavior) direct agents to raise consequential ambiguity during any workflow and forbid count-only or ID-only reporting.
    satisfied: true
  - text: Session reports describe every filed question in full (verbatim text, priority, anchor, what it blocks, options or recommendation), invite in-session resolution, resolve in-session when the human answers, and state explicitly when a question remains open.
    satisfied: true
  - text: Open questions anchored to a task or release surface automatically in context resolution and status surfaces, and release cuts gate on anchored critical questions with a recorded override.
    satisfied: true
  - text: Tests cover CLI/MCP raise, list, show, and resolve, duplicate and anchor validation, reporting compliance, and release gating; gofmt, go vet, go test, skill validation, and workspace validation pass; docs/new-dyad.md and docs/architecture-new-dyad.md describe the behavior.
    satisfied: true
created_at: "2026-12-11T06:44:47Z"
updated_at: "2026-12-11T07:31:49.395921113Z"
---

# Restore low-friction open-question tracking

## Context

Dyad Classic made open questions a working loop, not just a document type:
an MCP `raise_open_question` tool created anchored, prioritized questions in
one call; always-on agent instructions said to use it for ambiguity during
any workflow; execution bundles surfaced anchored questions to executors
automatically; resolving promoted an accepted decision and linked it back;
and release cuts were gated on open critical questions.

New Dyad kept the protocol document type, validation, and context-resolution
surfacing, but dropped the operational loop: there is no `dyad question`
CLI and no MCP raise/list/resolve tool, so filing a question means
hand-authoring a managed file, which agents predictably skip under load.
Evidence: a complex-backup behavioral evaluation produced a settled-sounding
key-recovery criterion while the undecided mechanism lived only in the
agent's chat report; and this workspace currently has no question documents
even though `docs/architecture-new-dyad.md` records an undecided
preview-blocking choice (large-file limit / Git LFS), now filed separately
as `.dyad/questions/large-file-limit-and-external-storage.md`.

## Required reporting contract

Filing a question quietly must never mean reporting it vaguely. Whenever an
agent raises a question it must, in the same session:

- describe it in full in its report: verbatim question text, priority,
  anchor (task, release, or path scopes), why it matters or what it blocks,
  and options or a recommendation where it has one;
- never report only that questions were recorded, a count, or document IDs —
  the human must be able to answer without opening the TUI or documents;
- invite an in-session answer; if the human decides, record the decision
  and resolve the question in that session and confirm back; if they defer,
  state explicitly that it remains open;
- keep report and documents mirroring each other's unresolved items in full
  text.

This contract is already written into the skill (`skills/dyad/SKILL.md`
shared behavior, reinforced in the `plan`, `explore`, and `decide`
playbooks). The CLI/MCP instructions delivered by this task must carry the
same contract for agents that do not load the skill.

## Scope and boundaries

- Threshold: file only ambiguity that materially affects scope, product
  behavior, security, compatibility, or measurable acceptance. Routine
  implementation choices and deferrals stay in task notes. If a human is
  present and the answer is cheap, ask directly instead of filing.
- Duplicate handling: check open questions before raising; surface likely
  duplicates instead of silently creating a second entry. Require context
  (why it blocks) and an anchor where one exists.
- Priority defaults to medium; only critical questions gate release cuts,
  and any forced override is recorded on the release.
- Resolution authority follows the skill's `decide` rules: a recommendation
  is not acceptance; mark a decision accepted only on explicit human
  agreement.
- Business logic belongs in domain packages; CLI and MCP are adapters over
  the same question operations. Preserve stdout for protocol/output;
  diagnostics to stderr.

## Completion evidence (2026-12-11)

Implemented in the working tree (uncommitted at the operator's instruction):

- Workspace domain operations in `internal/workspace` (merged into
  `workspace.go`): raise with generated UUIDv7/timestamps, required context,
  priority and anchor validation, exact-duplicate rejection naming the
  existing question, near-duplicate (token-overlap) reporting, no-clobber
  creation under `.dyad/questions/`; list with open-first priority ordering;
  show by ID; resolve writing a linked decision under `.dyad/decisions/`
  (proposed by default, accepted only with explicit human authority) and
  stamping `resolution_decision_id`/`resolved_at`/`updated_at` under a
  digest-guarded write after validating the fully updated document.
- CLI `dyad question raise|list|show|resolve|check-release` with JSON and
  human output that prints the full question text (never only counts/IDs);
  `dyad ready` human output now summarizes open question counts.
- MCP typed tools `raise_open_question`, `list_open_questions`,
  `get_open_question`, `resolve_open_question`, and
  `check_release_questions`, plus legacy-gateway equivalents; server
  instructions carry the raise-and-describe-in-full reporting contract.
- Setup agent instructions (the installed Dyad section) carry the same
  contract for agents that do not load the skill; the skill shared behavior
  already did.
- Release gate: because new Dyad has no release-cut operation yet,
  `check-release` computes anchored open critical blockers (directly or via
  release tasks), fails while they exist, and `--force` records the override
  by setting `forced: true` on the release document under a guarded write.
- Tests: workspace, CLI end-to-end, and MCP typed-workflow tests cover
  raise/list/show/resolve, duplicate and anchor validation, proposed vs
  accepted resolution, and the release gate. Re-run 2026-12-11: `go vet
  ./...`, `go test ./...`, race tests for workspace/CLI/MCP/setup/skills,
  skill validation, protocol sync, and `dyad validate` all pass.
  `docs/new-dyad.md` and `docs/architecture-new-dyad.md` describe the
  behavior. The first tracked entry is
  `.dyad/questions/large-file-limit-and-external-storage.md`, still open.
