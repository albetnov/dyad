---
schema: dyad/question@1
id: 01a263d8-dfe7-7375-8f74-255c411a3ef3
question: What large-file limit applies to the first preview, and is Git LFS or external storage supported for oversized artifacts?
priority: high
status: "resolved"
task_id: null
release_id: null
path_scopes:
  - docs/architecture-new-dyad.md
resolution_decision_id: "01a264c3-9a37-740a-bfd1-3660b6786242"
resolved_at: "2026-12-11T11:01:10Z"
created_at: "2026-12-11T06:44:47Z"
updated_at: "2026-12-11T11:01:10Z"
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

## Resolution (2026-12-11)

Resolved by DEC-133
(`.dyad/decisions/what-large-file-limit-applies-to-the-first-preview-and.md`,
accepted by the operator in-session):

- Fixed 1 MiB maximum for durable, Git-tracked artifacts in
  `v1.0.0-preview.1`; not configurable per workspace in the preview.
- Git LFS is not supported (hosted quota/bandwidth cost above plain object
  storage; plain Git has no universal maximum to rely on).
- Files over 1 MiB stay byte-identical in ignored local quarantine under
  `.dyad/local/`, referenced at most as `visibility: local` with a sha256,
  with migration/promotion warnings and remediation (shrink under the limit,
  or operator-managed external storage linked by URL + sha256). Dyad does
  not upload, fetch, or hold credentials in preview1.
- Enforcement implemented with the decision: `artifact_too_large` validation
  warning for over-limit durable artifacts (not for local ones) and a
  size-named migration quarantine warning (see DEC-133).
