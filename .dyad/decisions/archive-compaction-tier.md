---
schema: dyad/decision@1
id: 01a2640c-1069-724a-9882-a362d33da293
title: Archive compaction for sealed tasks (DEC-132)
status: accepted
context: >-
  File-per-task growth is acceptable for active work but unbounded over a
  project's life: thousands of done/cancelled task files accumulate in
  .dyad/tasks/, taxing checkout, directory listing, editor indexing, and
  full-workspace scans, while the active set that needs per-file editing,
  claiming, and blame stays small. The product promises durable,
  clone-portable project knowledge, so deleting history or delegating it to
  Git history alone is not acceptable, and any compaction is itself a
  modification of durable records that requires explicit operator intent.
options_considered:
  - >-
    Keep one .md file per task forever. Simplest and preserves per-file
    diff and blame, but checkout and scan costs grow without bound as
    terminal tasks accumulate.
  - >-
    Pack all tasks (hot and cold) into one file or JSONL store. Rejected
    for hot work: same-document edits would collide on every branch and
    per-record navigation, claiming, and guarded writes would suffer.
  - >-
    Delete cold tasks from HEAD and rely on Git history or tags. Rejected:
    breaks reference resolution from a fresh clone and violates the
    repository-ownership principle that cloning must provide the
    coordination documents.
  - >-
    Store packs with Git LFS. Rejected for task records: packs are plain
    text that Git compresses and diffs natively; LFS pointer files add a
    fetch step, break offline grep, and remove diffs. Large binary
    artifacts remain a separate policy question.
  - >-
    Automatic compaction on release, startup, or threshold. Rejected:
    compaction modifies durable records, so it must never happen without
    an explicit, confirmed operator action.
  - >-
    Manual, confirmed sealing of terminal tasks into per-release
    plain-text packs under .dyad/archive/, byte-preserving, with a
    doctor-only suggestion that projects and users can suppress. Chosen.
decision: >-
  Adopt a two-tier task store. Hot (non-terminal) tasks remain individual
  .md files under .dyad/tasks/. Terminal (done/cancelled) tasks may be
  sealed, only by an explicit operator command, into per-release
  plain-text packs under .dyad/archive/ with a manifest; record bytes are
  preserved verbatim behind per-record digests. Sealing requires a
  digest-bound preview and confirmation on every run: preview by default,
  --apply to proceed, an interactive prompt on a terminal, and --yes in
  addition for non-interactive use. There is no automatic compaction and
  no auto config key. A suggestion appears only in dyad doctor output,
  above a configurable candidate threshold, and can be disabled in
  workspace config or overridden per user. Task packs never use Git LFS.
  Sealed records resolve through the disposable index (UUID to pack and
  offset) and are expanded for full CI validation. Reopening a sealed
  task unpacks its single record back to a hot file with the same UUID,
  or creates a corrective child. The full format is defined in docs/protocol/v2.md (accepted
  2026-12-11) and implemented with it.
consequences: >-
  Checkout, directory listing, editor indexing, and interactive scans
  stop growing with project history, while hot-task workflows are
  unchanged. Sealed records lose per-file diff, blame, and direct
  editability, which is acceptable because they are terminal and sealed
  read-only. Sealing is a normal, revertible Git commit (file deletions
  plus one pack addition plus a manifest entry), never a silent rewrite.
  References from hot tasks to sealed tasks keep resolving via the index.
  Concurrent sealing on different branches can conflict in the archive
  manifest, resolved like any Git conflict and revalidated before merge.
  This decision does not resolve the open large-file question for binary
  artifacts: oversized binaries stay quarantined until that policy is
  decided separately. (Resolved later by DEC-133: fixed 1 MiB tracked limit,
  local-only quarantine above it, no Git LFS.)
decided_at: "2026-12-11T07:40:41Z"
superseded_at: null
supersedes_id: null
superseded_by_id: null
path_scopes:
  - docs/protocol/v2.md
  - .dyad/archive/**
  - .dyad/config.toml
  - docs/architecture-new-dyad.md
  - docs/new-dyad.md
created_at: "2026-12-11T07:40:41Z"
updated_at: "2026-12-11T07:40:41Z"
---

# Archive compaction for sealed tasks (DEC-132)

## Context

The scaling concern is historical accumulation, not active work. A healthy
project keeps a small hot set — tasks that are claimed, handed off, or
awaiting review — while `done` and `cancelled` records accumulate
indefinitely. Keeping every terminal record as its own file makes clone,
checkout, editor indexing, and every full-workspace scan pay for history
that is never edited again.

Dyad's durability promise cuts the other way: coordination records are
repository-owned, must survive a plain clone, and must not exist only in a
database or in Git history archaeology. Compaction therefore has to
preserve every record, cloneably, while collapsing the file count — and
because sealing modifies durable records, it needs the same explicit,
confirmed, digest-bound treatment as other guarded operations.

Preventing bloat at the source still matters: a task should be
independently claimable across sessions or agents. Checklist steps belong
in the parent task's acceptance criteria, and high-churn assignment stays
in the external tracker (DEC-118). Compaction handles the history of
legitimate tasks; it is not a license to file every ticket as a Dyad task.

## Decision

Two tiers:

- **Hot tier** — non-terminal tasks as individual Markdown files under
  `.dyad/tasks/`, unchanged: per-file diff, blame, guarded writes, claims.
- **Cold tier** — terminal tasks sealed into `.dyad/archive/<pack>.md`
  plain-text packs (one pack per release, which bounds pack size),
  records concatenated verbatim behind per-record sentinel digests, with
  `.dyad/archive/manifest.yaml` recording pack digests, counts, and record
  IDs.

Sealing rules:

- Explicit operator command only (sketch: `dyad task archive --release
  <tag>`); never on startup, validation, completion, or release cut.
- Preview by default, writing nothing. `--apply` proceeds only after a
  confirmation bound to the previewed plan: interactive prompt on a
  terminal; non-interactive use additionally requires `--yes`.
- The plan is digest-bound and revalidated at apply time; any candidate
  changed since preview aborts the seal. A pre-seal validation must pass.
- No "remember my choice": every seal confirms. Scripted automation is
  possible only by passing the explicit flags in the script itself.
- Reversible as an ordinary commit (`git revert`), and a sealed record
  can be unpacked back to a hot file with its original UUID.

Suggestion and configuration:

- The only suggestion surface is `dyad doctor` output (warning diagnostic
  `archive_candidate`), shown only above a configurable candidate
  threshold. It never prompts during other commands and never blocks work.
- `.dyad/config.toml` gains an `[archive]` section: `suggest` (default
  `true`) and `min_candidates` (default `500`). Users may override
  per-user via XDG config or environment without editing the tracked repo.
- There is deliberately no `auto` key; if present it is an unknown-field
  warning with no effect.

Reading and validation:

- The disposable index maps UUID → pack + offset from sentinel lines,
  without parsing sealed bodies. References to sealed tasks resolve
  through it; search and TUI exclude sealed records by default.
- Full validation (CI) expands packs into virtual documents and runs the
  same schema, reference, cycle, and lifecycle checks. Duplicate UUIDs
  across hot files and packs are errors, as are manifest or record digest
  mismatches.
- Packs are plain text and never use Git LFS. The open question on
  large-file limits and storage for binary artifacts is unaffected by this
  decision (later resolved by DEC-133).

The concrete pack grammar, manifest schema, sealing/unpacking semantics,
and config keys are defined in `docs/protocol/v2.md`, accepted alongside
this decision (schema evolution stays independent of CLI semver,
DEC-124).

## Consequences

Positive:

- File count, checkout cost, and directory-listing cost in `.dyad/tasks/`
  stop growing with project age; sparse-checkout users can also exclude
  `.dyad/archive/` entirely.
- Interactive commands only parse hot files plus on-demand sealed records;
  CI still validates the complete record set.
- Every record remains cloneable and human-readable in the pack; nothing
  moves to a database, external storage, or Git-history-only retention.

Costs and risks:

- Sealed records lose per-file diff and blame and are read-only; editing
  one requires unpacking or a corrective child task.
- Pack files are poor GitHub web citizens (no rendering, weak blame) —
  acceptable for cold, terminal history.
- Two branches sealing different releases concurrently can conflict in
  `archive/manifest.yaml`; resolution is an ordinary merge-conflict union
  followed by revalidation on the merged tree, consistent with the
  multi-clone PR model (DEC-118).
- A v1 reader cannot resolve references into packs. Protocol v2 must make
  a v1 binary diagnose sealed workspaces explicitly rather than silently
  report missing references (see the draft).

## Alternatives rejected

- **File-per-task forever:** unbounded history cost in every clone.
- **Pack everything, hot included:** maximal merge contention on the pack
  file and loss of per-record tooling where it matters most.
- **Delete-and-rely-on-Git-history:** breaks clone portability and
  reference resolution; violates repository ownership.
- **Git LFS packs:** solves a binary problem this design does not have,
  at the cost of pointer files, extra fetch steps, and no offline text
  access. Explicitly avoided for task records per operator preference.
- **Automatic compaction:** modifies durable records without operator
  intent; incompatible with the durability promise and with the
  confirmation pattern used by bootstrap, recovery, migration, and
  teardown.

## References

- Protocol: `docs/protocol/v2.md`
- Binary artifacts (not resolved here; see DEC-133):
  `.dyad/questions/large-file-limit-and-external-storage.md` (resolved) and
  `.dyad/decisions/what-large-file-limit-applies-to-the-first-preview-and.md`
