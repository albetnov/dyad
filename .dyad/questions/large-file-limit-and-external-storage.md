---
schema: dyad/question@1
id: 01a263d8-dfe7-7375-8f74-255c411a3ef3
question: What large-file limit applies to the first preview, and is Git LFS or external storage supported for oversized artifacts?
priority: high
status: open
task_id: null
release_id: null
path_scopes:
  - docs/architecture-new-dyad.md
resolution_decision_id: null
resolved_at: null
created_at: "2026-12-11T06:44:47Z"
updated_at: "2026-12-11T06:44:47Z"
---

## Context

`docs/architecture-new-dyad.md` (Migration / quarantine) states:

> The first preview must define a large-file limit and decide whether Git LFS
> or external storage is supported. Until then, oversized binaries stay
> quarantined and appear in migration warnings.

Interim behavior until this is decided: migration places attachments and
execution artifacts in an ignored quarantine by default, a human explicitly
promotes selected items, and oversized binaries remain quarantined with
warnings rather than being copied into tracked workspace content.

## Decision needed

A human decision is needed on:

- the numeric large-file limit for the first preview (`v1.0.0-preview.1`),
- whether Git LFS, external storage, both, or neither is supported for
  oversized artifacts,
- the resulting promotion/migration behavior for oversized items.

Resolution should be recorded as a linked decision document referenced by
`resolution_decision_id` when this question is resolved. The planned preview
release does not yet have a release document in this workspace; link this
question to that release when it is created.
