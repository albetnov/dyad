---
schema: dyad/task@1
id: 01a25b69-5b63-7c7f-8b02-5111fd1bdf04
title: Replace the Dyad agent skills
status: "done"
parent_id: null
depends_on: []
decision_refs: []
release_id: null
path_scopes:
  - skills/**
  - internal/setup/**
  - docs/**
  - scripts/**
acceptance_criteria:
  - text: Deliver the five-command semantic skill with canonical offline protocol discovery and Markdown plan conversion.
    satisfied: true
  - text: Replace and safely upgrade existing skill installations while preserving modified user files and Classic migration.
    satisfied: true
  - text: Validate distribution, behavior, documentation, and required repository checks with evidence.
    satisfied: true
created_at: "2026-12-09T15:26:01Z"
updated_at: "2026-12-11T05:38:18.841688339Z"
---

# Replace the Dyad agent skills

Follow the approved user scope in new-skills.md and the investigation in docs/dyad-skill-s0-proposal.md. The canonical protocol is docs/protocol/v1.md; distribute an automatically checked copy for offline skill use. Preserve Markdown-plan conversion in plan. Raise consequential concerns before implementation.

## Progress and handoff

The five-command skill, offline protocol copy and drift check, setup migration, documentation, and targeted recovery regression tests are in the working tree. Independent Luna review found no concrete defect in the latest recovery design. Go tests, race tests, vet, skill validation, protocol synchronization, and workspace validation passed; see `docs/dyad-skill-evaluation.md` for the behavioral exercises and their limits. Legacy or unsupported file-identity cases fail closed and can require manual recovery.

Completion evidence (2026-12-11): the five-command skill, safe setup upgrade/migration for both retired skills, generated offline protocol reference with byte-for-byte sync check, documentation, and deterministic checks are implemented in the working tree (uncommitted at the operator's instruction; `new-skills.md` remains the user-provided untracked specification and is preserved). Behavioral evaluations now cover the `new-skills.md` §13.2 matrix — greenfield/existing init and reruns, Markdown-plan conversion with source preservation, a complex encrypted-backup plan whose undecided key-recovery mechanism is a linked open question (tightened `plan` playbook requires chat-reported unresolved items to exist as linked documents), a conflicting cloud-sync request against an accepted account-free decision (decision byte-identical, proposed decision + open question + blocked task), a simple-fix plan with duplicate detection on rerun, concurrent-edit refine, invalid-document correction, and missing-binary draft behaviour — see `docs/dyad-skill-evaluation.md`. A fresh executor given only the complex backup repository and task UUID implemented and tested the incremental/verified-restore/corruption/retention criteria and correctly left key recovery blocked on the open question. Re-run 2026-12-11: `gofmt` clean, `go vet ./...` clean, `go test ./...` pass, race tests pass for setup/coordination/skills/CLI/classicmigration, skill validator pass, protocol sync pass, `dyad validate` pass. Remaining release work beyond this task: comprehensive long-lived dogfooding and quantified context-efficiency baselines, tracked in the evaluation document; legacy or unsupported file-identity cases fail closed and can require manual recovery.
