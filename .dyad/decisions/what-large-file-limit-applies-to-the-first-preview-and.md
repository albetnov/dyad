---
schema: dyad/decision@1
id: "01a264c3-9a37-740a-bfd1-3660b6786242"
title: "Large-file limit for tracked artifacts (DEC-133)"
status: "accepted"
context: >-
  `docs/architecture-new-dyad.md` (Migration / quarantine) required the first
  preview to define a large-file limit and decide whether Git LFS or external
  storage is supported, leaving oversized binaries quarantined with migration
  warnings until then. Promotion is a human decision today (there is no
  promote command), and migration already quarantines every Classic
  attachment under ignored `.dyad/local/migrations/` regardless of size, so
  the open choice was the durable/tracked ceiling and the fate of anything
  above it — not a storage backend to build.
options_considered:
  - >-
    Git LFS for oversized artifacts. Rejected: hosted LFS is quota- and
    bandwidth-metered and is typically more expensive per byte than ordinary
    object storage, and it makes plain clones incomplete (pointer files
    until fetch) for a local-first tool.
  - >-
    Rely on plain Git's own maximum. Rejected: Git itself imposes no useful
    universal cap; hosts differ (for example GitHub warns above 50 MiB and
    rejects above 100 MiB), and a file committed under one host's rules is
    permanent clone weight under every host's rules.
  - >-
    A tracked external-reference stub now (URL or object key plus sha256 and
    size, fetched and verified by Dyad). Deferred, not rejected forever: it
    is portable, but it needs protocol fields, fetch/auth/availability
    semantics, and credential handling that preview1 does not need.
  - >-
    Allow promotion above the limit behind a force/confirmation override.
    Rejected for the preview: one mistaken promotion is irreversible clone
    bloat and may be unpushable on the chosen host.
  - >-
    Fixed 1 MiB tracked limit, not configurable in preview1, with oversized
    files kept local-only in quarantine. Chosen: 1 MiB covers the evidence
    Dyad artifacts exist for (screenshots, diagrams, short logs, small PDFs)
    with headroom to raise later by decision, while shrinking an already
    bloated history is the expensive direction.
decision: >-
  Fixed 1 MiB (1<<20 bytes) maximum for durable, Git-tracked artifacts in
  v1.0.0-preview.1; not configurable per workspace in the preview. Git LFS is
  not supported. Files larger than 1 MiB are never promoted into tracked
  .dyad/artifacts/; they stay byte-identical in ignored local quarantine
  under .dyad/local/ (migrations: .dyad/local/migrations/), referenced at
  most as visibility: local with a sha256, and are reported with size,
  digest, and remediation: shrink/compress/split under the limit, or store
  externally by the operator and link the URL plus sha256 in the referencing
  document. Dyad does not upload to, fetch from, or hold credentials for
  external storage in preview1; a tracked external-reference form may be
  revisited in a later protocol version. Raising the fixed limit later is a
  recorded decision.
consequences: >-
  Tracked artifacts stay clone-cheap in every clone and durable references
  remain portable; oversized evidence is preserved locally with integrity
  (sha256) but is explicitly non-portable until the operator shrinks it or
  manages an external copy, so a fresh clone reports it unresolved/local-only
  rather than silently missing it. Migration and promotion must warn on
  oversized items instead of copying them into tracked content, and an
  over-limit durable artifact found in a checkout is a validation warning,
  not silent acceptance. DEC-132 archive compaction is unaffected: text
  packs never use Git LFS either. Enforcement is implemented: validation
  emits an `artifact_too_large` warning for durable artifacts over the limit
  (local artifacts do not warn), and migration reporting names the size when
  an attachment stays quarantined for exceeding it.
decided_at: "2026-12-11T11:01:10Z"
superseded_at: null
superseded_by_id: null
supersedes_id: null
path_scopes:
  - "docs/architecture-new-dyad.md"
created_at: "2026-12-11T11:01:10Z"
updated_at: "2026-12-11T11:01:10Z"
---

# Large-file limit for tracked artifacts (DEC-133)

## Context

`docs/architecture-new-dyad.md` (Migration / quarantine) stated:

> The first preview must define a large-file limit and decide whether Git
> LFS or external storage is supported. Until then, oversized binaries stay
> quarantined and appear in migration warnings.

Interim behavior until this decision: migration places attachments and
execution artifacts in an ignored quarantine by default, a human explicitly
promotes selected items, and oversized binaries remain quarantined with
warnings rather than being copied into tracked workspace content.

Two facts bound the choice. First, plain Git has no universal maximum to
delegate the policy to: hosts impose their own (GitHub, for example, warns
above 50 MiB and rejects above 100 MiB per file), so "the Git limit" is not
one number and anything committed is clone weight forever. Second, hosted
Git LFS is metered by storage *and* bandwidth quota and is usually priced
well above plain object storage for the same bytes — the opposite of what a
local-first tool should tax its users with — while also leaving a plain
clone with pointer files instead of artifacts.

1 MiB is deliberately conservative, and that is the point for a first
preview: the artifacts Dyad tracks (a screenshot, a diagram, a short log
excerpt, a small PDF) normally fit under it after ordinary cropping or
compression, raising a limit later is a one-line recorded decision, and
un-bloating a repository history is the expensive direction. A fixed limit
also means every clone validates the same workspace the same way;
per-workspace configurability can be revisited with usage evidence.

## Decision

- **Tracked ceiling:** 1 MiB (`1 << 20` bytes) for durable artifacts under
  `.dyad/artifacts/`, fixed for `v1.0.0-preview.1`. No workspace config key
  in the preview.
- **No Git LFS.** Dyad neither requires nor writes LFS pointer files for
  artifacts (consistent with DEC-132 for archive packs).
- **Above 1 MiB: local-only quarantine, permanently in preview1.** The file
  stays byte-identical under ignored `.dyad/local/` (migration:
  `.dyad/local/migrations/<run-id>/attachments/...`), may be referenced only
  as `visibility: local` with its `sha256`, and must be reported with byte
  size, media type, and digest plus remediation. It is never copied into
  tracked content by migration or promotion.
- **Remediation paths for the operator:** shrink, compress, crop, or split
  the artifact under 1 MiB and promote that derivative; or keep the original
  in self-managed external storage (object storage, release asset, internal
  file share) and record its URL and sha256 in the referencing document.
  Dyad itself does not upload, fetch, sign, or hold credentials in preview1.
- **Fresh-clone semantics:** a local artifact is expected to be unresolved
  on other clones. That is a visible, documented local-only state with a
  digest to verify against — not a silently missing durable reference.
- **Later change:** a tracked external-reference form (`url`/object key,
  sha256, size) or a different fixed limit requires a new recorded decision
  and, for the reference form, a protocol revision.

Enforcement (implemented with this decision): validation warns
(`artifact_too_large`, warning severity) on a durable artifact over 1 MiB
and does not warn for local artifacts; migration reporting names size as
the quarantine reason for oversized attachments. The defaults underneath
already held the line: migration quarantines every attachment regardless
of size, and there is no promotion command that could copy an oversized
file into tracked content. A general quarantine/promote command remains
future work, not a preview requirement.

## Consequences

Positive:

- Every clone stays cheap; no user's evidence imposes Git object weight or
  LFS bandwidth bills on every other clone.
- Durable references remain honestly portable: what validates as durable
  exists in every clone, and what is local is labelled local with a digest.
- The operator keeps freedom of storage provider and price for large
  evidence without Dyad becoming a storage or credential broker.

Costs and risks:

- Oversized evidence (retina screenshot sets, screen recordings, large
  PDFs, core dumps, traces) is not portable in preview1; collaborators need
  the operator's external copy or a shrunken derivative.
- 1 MiB will occasionally bite legitimate artifacts; the recorded-decision
  path to raise it is intentional friction, not an oversight.
- A manually committed over-limit file is only a warning under this policy,
  so hosts may still reject a push; the warning exists to keep that from
  being a surprise.

## Alternatives rejected

- **Git LFS:** quota/bandwidth metering and cost above plain object storage;
  plain clones degrade to pointer files; fetch/auth semantics to own.
- **"Git's maximum" as policy:** no such single maximum exists, and committed
  bytes are permanent clone cost regardless of host.
- **Tracked external-reference stub in preview1:** deferred (see Context in
  frontmatter) — sound eventually, but protocol and fetch semantics are
  larger than the preview needs.
- **Force-promote override above the limit:** one mistake becomes permanent
  history weight and may be unpushable; rejected for the preview.
- **Higher fixed limit (e.g. 5 MiB):** fits more screenshots unmodified at
  roughly five times the per-file clone exposure; can be adopted later by
  decision with evidence.

## References

- Resolves: `.dyad/questions/large-file-limit-and-external-storage.md`
  (`01a263d8-dfe7-7375-8f74-255c411a3ef3`)
- Architecture: `docs/architecture-new-dyad.md` §3 (Git tracking and
  privacy) and §10 (DEC-133 summary)
- Related: DEC-132 (`.dyad/decisions/archive-compaction-tier.md`) — Git LFS
  likewise rejected for plain-text archive packs; its "still open" notes on
  binary artifacts are superseded by this decision.
