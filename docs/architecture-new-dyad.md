# Dyad Architecture

**Status:** accepted target architecture; Phase 1 authorized on 2026-12-06. [`protocol/v1.md`](protocol/v1.md) freezes the Phase 1 workspace and document format. Phase 1 implements workspace initialization, read, and validation; Phase 2 adds the disposable per-worktree index and search described below. Both phases are implemented in the `experimental/dyad` checkout and await integration into the `main` development line. Guarded ownership, TUI, and Classic migration remain later phases. The `classic` branch preserves the pre-rewrite implementation and history. [`phase0-assessment.md`](phase0-assessment.md) records the Classic inventory, migration mapping, acceptance plan, and remaining review questions.

## 1. Product boundary

Dyad coordinates software engineering work through repository documents, deterministic validation, a reconstructable local index, and explicit local ownership operations. Filesystem access is the primary authoring interface. The CLI and TUI use the same workspace and coordination services. MCP is optional; an optional web interface is outside the first preview.

This architecture separates three concerns:

1. **Durable project knowledge:** Git-eligible documents and deliberately promoted project files in the checkout.
2. **Derived workspace metadata:** per-worktree SQLite indexes, search data, relationship graphs, and validation results.
3. **Local operational coordination:** same-machine leases, heartbeats, session IDs, and guarded-operation journals shared among linked worktrees of one local repository.

The filesystem is authoritative for category 1. SQLite is authoritative only for explicitly local categories 2 and 3. No durable record has two independent authorities.

## 2. Workspace documents

The proposed initial workspace is intentionally small:

```text
repository/
├── AGENTS.md
├── .dyad/
│   ├── manifest.yaml
│   ├── PROJECT.md
│   ├── CONTEXT.md
│   ├── config.toml                 # shared non-secret settings only
│   ├── .gitignore
│   ├── tasks/<document-id>.md
│   ├── decisions/<document-id>.md
│   ├── questions/<document-id>.md
│   ├── releases/<document-id>.md
│   ├── contexts/<document-id>.md  # only for directory-scoped context
│   ├── templates/                 # only when the workspace needs templates
│   ├── artifacts/                 # promoted, collaboration-safe artifacts
│   └── local/                     # ignored local scratch/quarantine
└── src/
```

Directories are created only when needed. Product specifications may remain in repository `docs/`; they are not copied into `.dyad/specs/` unless they are separate coordination records. Implementation notes, research, handoffs, and review material follow the same durable-versus-local promotion rule rather than receiving a new document type for each activity.

### Document types

- **Task:** objective, lifecycle, parent, explicit dependency edges, path scopes, acceptance criteria, typed references, progress and result.
- **Decision:** one type for decisions and ADRs, with ADR-style context, options, chosen outcome, consequences, status, and supersession fields.
- **Open question:** question, priority, status, relevant task/release/path anchors, and optional resolution-decision ID. Its resolution is a decision document.
- **Release:** milestone metadata and task/question references. Release cutting is not required in the first preview.
- **Project profile/context:** shared project description plus progressive-discovery instructions. Child context files are added only for genuinely scoped context.
- **Artifacts:** references to files, with explicit promotion and provenance metadata where needed. Binary revisions may use Git history after promotion; the migration archive must preserve every Classic attachment revision and its legacy ID.

All managed Markdown has a versioned schema and immutable canonical identity. A parser must preserve unknown fields and body bytes; indexing never rewrites source files. A guarded writer edits against an expected base digest, preserving unrelated body content, and rejects a stale write.

### Identity

| Identity | Proposed representation | Guarantee |
|---|---|---|
| Logical project/workspace | Random UUID in tracked manifest | Same across clones/branches; indicates shared project history only, not live coordination |
| Local repository coordination domain | Random local ID in the repository's untracked Git common-dir configuration, checked against a local XDG binding to that common Git directory | Shared by linked worktrees; copied Git metadata must not silently merge two clones into one claim domain |
| Worktree | Random local ID associated with that worktree's Git administrative directory | Distinguishes checked-out document snapshots even when linked to one coordinator |
| Document | Immutable UUIDv7 canonical ID in frontmatter (DEC-113) | Stable across rename, branch, revisions, and merges; duplicate IDs fail validation |
| Human alias | Optional display alias, including Classic IDs after migration | Never used to resolve a relationship when ambiguous |
| Agent session | Generated local ID plus caller-supplied label | Audit metadata only; not authentication |

The document ID is generated independently of path, title, branch, and sequence. A branch merge that introduces duplicate canonical IDs is invalid; Dyad reports both paths and requires a human to keep one identity or assign a new identity and update references. Classic IDs remain migration aliases. Short aliases are optional display aids and never resolve references.

## 3. Git tracking and privacy

The checked-in ignore policy is conservative and never ignores `.dyad/` wholesale. Tasks, decisions, questions, releases, shared non-secret configuration, context, specifications, templates, and explicitly promoted artifacts are Git-eligible. Dyad never stages, commits, pushes, or publishes them.

The default ignored set is `.dyad/local/`, temporary files, indexes, caches, watcher state, local logs, active sessions, leases, heartbeats, host-specific paths, credentials, secrets, personal preferences, private notes, and unpublished execution output. Credentials and secret-looking values are rejected from tracked configuration. Configuration precedence is proposed as built-in defaults < user XDG settings < tracked workspace settings < environment < CLI flags; secret values may come only from the user/secret-provider layers.

Migration places attachments and execution artifacts in an ignored quarantine by default. A human explicitly promotes selected items, after seeing path, byte size, media type, checksum, and privacy classification. A missing/ignored/external reference remains unresolved/local-only with a remediation diagnostic; it is not copied into public workspace content. The first preview must define a large-file limit and decide whether Git LFS or external storage is supported. Until then, oversized binaries stay quarantined and appear in migration warnings.

Initialization previews new files and ignore changes. It refuses to overwrite existing workspace content, unrelated ignore rules, or user-owned agent configuration. A legacy `.dyad/ledger` mirror is detected as Classic data and is never reinterpreted as the new protocol automatically.

## 4. Per-worktree metadata and local ownership

Each worktree gets its own reconstructable index. The index records current file digests, parsed documents, search text, dependency and reference graphs, validation results, and watcher cursors. It is invalidated/reconciled when the checkout changes. Watchers improve latency but are not a correctness boundary: commands reread or hash relevant files before guarded writes.

Linked worktrees share a local coordinator database under XDG state, keyed by local repository coordination identity. The XDG registry binds that random ID to one local Git common directory; a copied `.git` configuration that presents the same ID from a second common directory is rejected until that checkout receives its own ID. The common-directory locator is a local consistency check, not portable project identity. Moving the common directory requires an explicit local rebind/recovery. Separate clones do not share claims, even when the tracked manifest UUID matches. This gives same-machine linked checkouts a shared claim domain without suggesting distributed or cross-machine ownership.

A claim binds to `(local repository ID, canonical task ID, worktree ID, session ID, task-document digest, lease ID)`. Acquiring the same task from a second worktree is rejected while the first lease is active. If task digests diverge, acquire, transfer, and completion fail with a conflict that identifies the expected and observed revisions. Completion rechecks lease, task digest, dependencies, required criteria, and workspace validation.

Lease expiry means stale/unverified, not free. Heartbeat expiry alone does not establish that a worker stopped. Transfer or recovery requires checking local process/session liveness when possible, otherwise explicit operator acknowledgement. Cross-machine and cross-user coordination are out of scope.

### First-use and coordinator loss

An absent coordinator database is never treated as an empty claim set automatically. First use requires an explicit local coordinator bootstrap. If the database or its identity marker disappears or is corrupt after initialization, guarded operations return `coordination_unavailable` until recovery is acknowledged and active work is checked.

There is a hard limit: if every local marker and database is deleted, software cannot prove whether a checkout is new or whether operational state was lost while agents remain active. Therefore an apparently uninitialized workspace must require explicit bootstrap confirmation that no prior local workers remain; it may not silently create a new claim domain. A persistent marker outside the database improves detection but cannot make total deletion detectable by itself. This limitation and recovery prompt are part of the coordination guarantee, not an implementation detail.

## 5. Open and guarded operations

Open operations deliberately include filesystem authoring. People and agents may create tasks; edit descriptive fields, scopes, criteria, context, references, progress notes, and proposed lifecycle values; and author or revise decisions and questions. Subsequent validation reports malformed schemas, missing references, duplicates, dependency cycles, and static lifecycle inconsistencies. Direct editing is not locked or prevented.

Guarded operations use shared domain logic and local coordinator state:

| Operation | Required guard |
|---|---|
| Claim, renew, release, transfer, or recover ownership | Atomic coordinator operation, valid current document digest, eligibility check, and explicit stale-lease recovery |
| Claim-induced `unassigned` → `in_progress` | Journaled expected-digest document update coupled by recoverable operation protocol to lease acquisition |
| Change lifecycle state affecting readiness (`blocked`, review, `done`, `cancelled`, reopen) | Expected digest and graph validation; completion additionally verifies lease, dependencies, acceptance criteria, and diagnostics |
| Create/edit ordinary document content | No Dyad lock; validation follows |

The target keeps Classic status values `unassigned`, `in_progress`, `awaiting_review`, `blocked`, `done`, and `cancelled` as a starting point. `ready` is computed from valid status, dependencies, and claim state, not stored in the task. Directly editing lifecycle fields remains possible; it bypasses guarded guarantees. Static validation can report facts but cannot prove that a guard ran or prevent an arbitrary external write. Whether `awaiting_review` must precede `done` is an architecture-review decision.

## 6. Filesystem/SQLite consistency and recovery

Guarded document mutation uses a recoverable sequence:

1. Read and hash the current task; validate the current workspace and lease preconditions.
2. Record an operation ID, base digest, intended new digest, and lease in the local journal.
3. Write a same-directory temporary file, flush it, atomically rename it over the target, and flush the directory where supported.
4. Verify the target digest, finalize the journal/lease, and return success.
5. On restart, reconcile pending operations only when disk digest and journal state prove an unambiguous outcome; otherwise fail closed for coordination and request repair.

This is not a transaction spanning SQLite and the filesystem. If the filesystem cannot supply required local atomic rename/locking behavior, guarded operations report unsupported/degraded and fail. Source documents always remain authoritative. Index failure after a successful file write degrades search but does not roll back the document. Corrupt or deleted indexes are rebuilt. Lost or uncertain coordinator state blocks claims, renewals, transfers, and completion until recovery.

The full scenario-by-scenario observable contract is in the [Phase 0 assessment](phase0-assessment.md#failure-and-recovery-contract). In summary:

- Invalid or conflicting documents remain on disk and are excluded from guarded actions; Dyad never silently substitutes an older indexed version.
- External rename and deletion are reconciled by stable document ID; missing links are diagnosed rather than cascaded.
- Direct concurrent editor saves cannot be made atomic by Dyad. Detected conflicts require a human merge; an overwrite that happened before observation may only be recoverable through Git/editor history.
- Git checkout refreshes only the current worktree index. Another worktree's task digest remains distinct and is checked against the shared claim.
- A malformed Git merge is preserved for repair and cannot be used for guarded coordination.

## 7. Validation, search, and readiness

Validation is deterministic and independent of TUI/CLI. It covers schema and encoding, workspace structure, unique identities, references, parent and dependency cycles, decision supersession, attachment references, and static lifecycle consistency. Diagnostics include stable codes, file/field locations, severity, and remediation text, with human and machine-readable formats and meaningful exit codes. Callers distinguish `invalid_document` (source fails validation), `index_stale` (valid source is newer than its derived index), and `coordination_unavailable` (source may be valid, but guarded ownership cannot be established).

The index is disposable and scoped to one worktree snapshot. Search and readiness must expose stale/incomplete index state. A guarded operation must validate its current source files directly and cannot rely on an older search result. Readiness excludes invalid, completed, cancelled, blocked, dependency-blocked, and actively claimed tasks. Parent/child structure and execution dependencies are distinct relationships.

### Phase 2 index implementation

`internal/index` turns the current `workspace.Snapshot` into document and artifact records plus typed relationship edges. The SQLite adapter lives in `internal/index/sqlite`; it is isolated from Classic's store and stores the index below the user cache directory using a hash of the canonical worktree path. Repository-local cache paths are rejected, including paths redirected into the checkout through symlinks.

Every search and status request scans current managed Markdown, hashes bytes, and synchronizes current state before reading FTS results. The parse cache is keyed by relative path and exact content digest. A matching entry avoids reparsing, while workspace-level checks and relationship validation still run over the current file set. Transactions reconcile changed, invalid, renamed, and deleted records. FTS5 indexes valid documents and explicitly referenced durable UTF-8 text artifacts up to 16 MiB each. Local and binary artifacts are excluded; skipped oversized artifacts receive a warning diagnostic.

Missing databases, including orphaned WAL/SHM sidecars, are recreated from source. Corrupt SQLite files and broken FTS indexes are discarded and rebuilt. A failed scan/index synchronization is surfaced as stale and cannot return old hits as current. The Phase 2 CLI entry points are `dyad-preview search QUERY`, `dyad-preview index status [PATH]`, and `dyad-preview index rebuild [PATH]`. Filesystem watchers are not part of this phase; digest scans provide change detection and watchers may be added later only as an optimization.

## 8. Human and agent interfaces

The native filesystem and shell are the primary integration model. The minimal command surface is expected to cover `init`, `validate`, `ready`, `search`, `task claim/release/transfer/complete`, and `doctor`; final names and flags are not fixed here. Commands validate input, call shared domain services, and produce human and structured output.

The TUI is required for the first preview and uses the same services. It provides per-workspace task queues/tree/detail, rendered Markdown, decision navigation, search, diagnostics, essential lifecycle/ownership operations, and recovery guidance. Cross-project Glance, release cutting, rich attachment-revision management, advanced graph visualization, and optional web are deferred by default. MCP may be added when adoption evidence shows a workflow that shell/filesystem access cannot support; existing tool-name parity is not a requirement.

ICM contributes hierarchical context discovery, progressive disclosure, scoped instructions, persistent artifacts, explicit contracts, validation gates, and fresh-agent traversal. Dyad deliberately adds stable document identity, dependency edges, validated lifecycle, Git worktree awareness, and local guarded ownership. MCPFS informs filesystem-native interaction patterns only; its read-only/developer-demo status does not establish the target's writable coordination model.

## 9. Dyad Classic migration boundary

Classic migration is one-way, dry-run-first, non-destructive, and repeatable. The original XDG database and central attachment tree remain intact. The migration report maps every source family, counts source/migrated/archived/excluded records per project, records every identifier mapping, hashes materialized attachment revisions, validates all references, lists unsupported records and warnings, and balances counts by family. Unsupported data is an error until explicitly archived or excluded with reason and retrieval location.

Classic claim/session fields are historical audit metadata only and never become active leases. MCP replay records, local preferences, secrets, live sessions, and active claims are excluded or kept in local archive according to the migration policy. A source digest and destination hashes make reruns idempotent. Changed existing targets are conflicts; migration never overwrites them and never edits the original database.

## 10. Phase boundary and review

This is the accepted architecture for the new-Dyad rewrite, with consequential decisions recorded in DEC-104 through DEC-115. Phase 1 is authorized and Phase 2 implementation is complete in the current review checkout; later phases remain gated by their own acceptance criteria. Exact migration large-file limits and the `awaiting_review` transition gate remain explicit follow-up decisions before migration or guarded lifecycle implementation. The `classic` branch preserves the pre-rewrite code and history; Classic XDG databases and attachments remain outside Git and must be preserved independently.
