# Dyad Architecture

**Status:** accepted target architecture; Phase 1 authorized on 2026-12-06. [`protocol/v1.md`](protocol/v1.md) defines the workspace and document format. Phases 1–5 and the runtime cutover are applied in this `main` change. `cmd/dyad` builds the new runtime as `dyad`; Classic runtime code remains on the `classic` branch, and this branch retains Classic source packages only for the migration importer. The source installer builds the current checkout and replaces `~/.local/bin/dyad`; Classic XDG state is unchanged. The first public distribution is `v1.0.0-preview.1`; Homebrew is deferred (DEC-121–DEC-123). The `classic` branch preserves the pre-rewrite implementation and history. [`phase0-assessment.md`](phase0-assessment.md) remains the historical Phase 0 investigation.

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
│   ├── archive/                   # sealed terminal-task packs + manifest (protocol v2, DEC-132)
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

Migration places attachments and execution artifacts in an ignored quarantine by default. A human explicitly promotes selected items, after seeing path, byte size, media type, checksum, and privacy classification. A missing/ignored/external reference remains unresolved/local-only with a remediation diagnostic; it is not copied into public workspace content. DEC-133 fixes the preview policy: durable, Git-tracked artifacts are limited to a fixed 1 MiB (`1 << 20` bytes), not configurable per workspace in `v1.0.0-preview.1`, and Git LFS is not supported — hosted LFS quota/bandwidth metering is typically more expensive than plain object storage, and plain Git has no universal size maximum (hosts such as GitHub warn above 50 MiB and reject above 100 MiB) to delegate the policy to. Files over 1 MiB are never promoted into tracked `.dyad/artifacts/`; they stay byte-identical in ignored quarantine under `.dyad/local/`, referenced at most as `visibility: local` with a sha256, and migration/promotion report them with size, digest, and remediation (shrink/compress/split under the limit, or operator-managed external storage linked by URL plus sha256). Dyad does not upload to, fetch from, or hold credentials for external storage in the preview; a tracked external-reference form may be revisited in a later protocol version. An over-limit durable artifact found in a checkout is a validation warning, not silent acceptance.

Initialization previews new files and ignore changes. It refuses to overwrite existing workspace content, unrelated ignore rules, or user-owned agent configuration. Setup owns the MCP client catalog and its scope/path policy in `internal/setup`; it merges the new `dyad mcp` stdio entry as `dyad_workspace` into the Classic-supported client set, previews all destinations before writes, and stops on a conflicting `dyad_workspace` entry. Antigravity (`agy`) and Zed have user-scope targets only, matching Classic's scope policy. Guarded `os.Root` paths reject symlinked project targets, verify exact preview digests, and use same-directory atomic writes. OpenCode, Claude Code, and Copilot CLI are registered in an isolated temporary configuration and read back before the resulting file is applied; missing CLI binaries are reported as an explicit limitation. A legacy `.dyad/ledger` mirror is detected as Classic data and is never reinterpreted as the new protocol automatically.

## 4. Per-worktree metadata and local ownership

Each worktree gets its own reconstructable index. The index records current file digests, parsed documents, search text, dependency and reference graphs, validation results, and watcher cursors. It is invalidated/reconciled when the checkout changes. Watchers improve latency but are not a correctness boundary: commands reread or hash relevant files before guarded writes.

Linked worktrees share a local coordinator database under XDG state, keyed by local repository coordination identity. The XDG registry binds that random ID to one local Git common directory; a copied `.git` configuration that presents the same ID from a second common directory is rejected until that checkout receives its own ID. The common-directory locator is a local consistency check, not portable project identity. Moving the common directory requires an explicit local rebind/recovery. Separate clones do not share claims, even when the tracked manifest UUID matches. This gives same-machine linked checkouts a shared claim domain without suggesting distributed or cross-machine ownership.

A claim binds to `(local repository ID, canonical task ID, worktree ID, session ID, task-document digest, lease ID)`. Acquiring the same task from a second worktree is rejected while the first lease is active. If task digests diverge, acquire, transfer, and completion fail with a conflict that identifies the expected and observed revisions. Completion rechecks lease, task digest, dependencies, required criteria, and workspace validation.

Lease expiry means stale/unverified, not free. Heartbeat expiry alone does not establish that a worker stopped. Transfer or recovery requires checking local process/session liveness when possible, otherwise explicit operator acknowledgement. Cross-machine and cross-user coordination are out of scope.

### First-use and coordinator loss

An absent coordinator database is never treated as an empty claim set automatically. First use requires an explicit local coordinator bootstrap. If the database or its identity marker disappears or is corrupt after initialization, guarded operations return `coordination_unavailable` until recovery is acknowledged and active work is checked.

The local coordinator ID is stored under the Git common directory, each worktree ID under its Git administrative directory, and an XDG state registry binds coordinator IDs to canonical Git common-directory paths. The coordinator database and a separate identity marker live in that XDG state domain. These independent records detect ordinary database loss and copied Git metadata. If all local evidence is deleted, software cannot prove whether a checkout is new or whether workers remain active. First bootstrap or recovery must then ask the operator to confirm that no prior worker remains. A terminal prompt is used interactively; non-interactive use requires `--confirm-no-prior-workers`. Declining or omitting the acknowledgement leaves the local state unchanged.

`dyad coord init` explicitly bootstraps a first-use domain and joins an existing linked-worktree domain when identity evidence is already valid. `dyad coord recover` handles missing or corrupt state after the same acknowledgement. Corrupt databases and registries are preserved under recovery names before replacement. Recovery cannot infer that workers stopped; it relies on the operator's confirmation. This limitation and prompt are part of the coordination guarantee.

## 5. Open and guarded operations

Open operations deliberately include filesystem authoring. People and agents may create tasks; edit titles, bodies, descriptive fields, criteria text, context, references, progress notes, and prose; and author or revise decisions and questions before they are claimed. Lifecycle metadata — status, `updated_at`, event timestamps, criterion `satisfied` flags, resolution/supersession links, release cut metadata, and a claimed task's `path_scopes` — is tool-owned and written by guarded lifecycle operations. Subsequent validation reports malformed schemas, missing references, duplicates, dependency cycles, and static lifecycle inconsistencies, including a status that lacks its required event timestamp. Direct editing is not locked or prevented; lifecycle metadata edits made outside the tools remain possible but are not canonical and must satisfy the same invariants. Claimed path scopes require the guarded scope update because they are bound to the task digest.

Deterministic creation is available as a convenience on the same open-operation boundary: `dyad prepare task|decision` (MCP `prepare_task`, `prepare_decision`) encodes a new document in `internal/workspace` with generated UUIDv7 identity and timestamps, validates references against a valid snapshot, parses the encoded bytes before writing, and allocates the file without clobbering. Creation forces the initial lifecycle state (`unassigned` for tasks; `proposed` for decisions unless explicit human agreement is asserted); lifecycle transitions remain guarded operations. Questions use the analogous `dyad question raise`. Prepare never becomes the only authoring path: hand-written and migrated files remain valid, and validation stays authoritative.

Guarded operations use shared domain logic and local coordinator state:

| Operation | Required guard |
|---|---|
| Claim, renew, release, transfer, or recover ownership | Atomic coordinator operation, valid current document digest, eligibility check, and explicit stale-lease recovery |
| Claim-induced `unassigned` → `in_progress` | Journaled expected-digest document update coupled by recoverable operation protocol to lease acquisition |
| Change lifecycle state affecting readiness (`blocked`, review, `done`, `cancelled`, reopen) | Expected digest and graph validation; completion additionally verifies lease, dependencies, acceptance criteria, and diagnostics |
| Verify an acceptance criterion | Claimed task lease, expected digest, exact unique criterion text, and tool-generated `updated_at`; the lease rebinds to the new digest |
| Change a claimed task's path scopes | Claimed task lease, expected digest, normalized safe scopes, and tool-generated `updated_at`; the lease rebinds to the new digest |
| Accept, reject, or supersede a decision; cut a release | Valid snapshot, expected digest, legal transition, reciprocal links, forced-blocker gate for cuts, and tool-generated event/updated timestamps |
| Cancel an unassigned task | Current digest through the operation journal with no active lease |
| Create/edit ordinary document content | No Dyad lock; validation follows |

The target keeps Classic status values `unassigned`, `in_progress`, `awaiting_review`, `blocked`, `done`, and `cancelled` as a starting point. `ready` is computed from valid status, dependencies, and claim state, not stored in the task. Directly editing lifecycle fields remains possible; it bypasses guarded guarantees. Static validation can report facts but cannot prove that a guard ran or prevent an arbitrary external write. Under DEC-117, guarded completion may transition directly from `in_progress` to `done` when the current workspace is valid, the lease and task digest match, all dependencies are done, and every acceptance criterion is satisfied. `awaiting_review` remains an optional workflow state.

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

### Phase 3 coordination implementation

`internal/coordination` owns readiness, lease rules, lifecycle guards, and journal reconciliation. `internal/coordination/sqlite` persists local leases, identity bindings, and guarded-operation records; it does not import Classic storage. `internal/cli` exposes `ready`, `coord init/status/recover`, and guarded `task` commands over these services. Every guarded operation rereads and validates current workspace documents rather than relying on the disposable search index.

Lease ergonomics for agent callers keep the same guarantees with less plumbing: the default TTL is 30 minutes; CLI lifecycle commands resolve the stored lease automatically when the caller runs in the lease's own worktree (`--lease` remains required for foreign explicit-token use); per-worktree session identities persist in state and are the default for claim/transfer and front-end sessions; `dyad task recover` may reclaim a live lease immediately from its own worktree (acknowledgement still required), while foreign takeover still needs expiry or an acknowledged transfer; and guarded operations accept an explicit `--accept-revision` attestation that journal-rebinds the lease to the current task digest — the documented remedy when the owner flips acceptance criteria before completing — instead of failing with an opaque conflict. Long-lived TUI/GUI sessions heartbeat their own session's leases in the background (best-effort, strict-digest, never silently rebinding).

Claims bind a canonical task ID, worktree ID, session ID, lease ID, and task digest. The coordinator serializes claims across linked worktrees in the same clone; independent clones have separate local identities. Expired leases remain reserved as stale/unverified until an acknowledged transfer or recovery. An owner may accept an externally edited revision only by supplying its exact digest. Claim, release, and lifecycle document writes use an operation journal and expected-digest atomic replacement; restart reconciliation commits when the intended digest is present, aborts when the base digest remains, and fails closed on any other content.

Guarded completion supports direct `in_progress` → `done` under DEC-117. It requires a live matching lease, current valid workspace, completed dependencies, and all acceptance criteria marked satisfied. Review is optional; `awaiting_review` tasks can be claimed and completed through the same guards. `dyad task verify-criterion` (MCP `verify_task_criterion`) records one verified criterion and rebinds the lease digest in one journaled operation, so agents do not hand-edit `satisfied` or `updated_at`. `dyad task set-scopes` (MCP `update_task_scopes`) replaces claimed task path scopes with normalized safe paths and rebinds the lease digest in the same way; agents include planned paths at prepare time and use this operation when execution reveals another path instead of editing frontmatter. `dyad task cancel` cancels a non-terminal task with or without a lease; when a lease exists it must match and is removed on commit.

`dyad task reopen TASK_ID --digest DIGEST` returns a `done` or `cancelled` task to `unassigned`. The caller supplies the exact terminal task digest they reviewed. Reopen requires no remaining lease and uses the same journaled expected-digest replacement as other lifecycle writes; readiness then reevaluates its dependencies.

### Phase 4 human-interface implementation

`cmd/dyad` exposes `dyad tui [--path PATH]` through `internal/cli`. The CLI adapter constructs the `internal/tui` Bubble Tea shell and implements its backend port using the current workspace, document, index, and coordination services. The TUI package does not import Classic packages or own persistence. Every read or operation runs in a Bubble Tea command; `Update` only changes model state.

The initial route is a workspace-local Glance cover, followed by the task Docket. The Docket keeps parent/child task relationships visible and lets the user fold branches. The shell renders task and decision Markdown, navigates current task and decision documents, searches through the disposable index, and displays workspace, index, and coordinator diagnostics. Refresh rescans current documents and synchronizes the index. It compares current task file digests with lease digests, labels external edits, and requires explicit revision acceptance before task lifecycle changes. Guarded actions call the Phase 3 coordinator service, including lease recovery, and explicit coordinator bootstrap/recovery confirmations.

The interface preserves the Docket Desk visual grammar, works with `NO_COLOR`, and uses a compact Tab switch between task list and detail below the two-column layout width. Glance-first, Docket, task detail, keyboard actions, and single-agent lifecycle behavior have terminal golden and integration coverage. Cross-project Glance, release cutting, attachment revision management, and Classic migration remain outside this phase.

The desktop GUI companion (`gui/`, binary `dyad-gui`) is a MyGo native app in the root Go module: `gui/mygo.json` is the MyGo app directory (name `dyad-gui`, identifier `com.albetnov.dyad.gui`) and MyGo is a root-module tool dependency, so the GUI imports `internal/...` directly while remaining a separate binary from `cmd/dyad`. Both front-ends compose `internal/app`, which owns the shared interactive backend — `Load`/`Search`/`Act`/`InitWorkspace` and coordinator bootstrap/recovery over the workspace, index, and coordination services, plus the `Data`/`Action`/`Task` view types and the task-derivation and action-availability rules. `internal/tui` re-exports those types as aliases and keeps its `Backend` port; `internal/cli` delegates its index/coordination/git composition helpers to `internal/app` and constructs `app.NewBackend` for `dyad tui`. The GUI presents one ranked triage inbox (stale, blocked, critical questions, ready, in-flight) with filtered views and record detail over the same backend; all blocking work runs off the MyGo main thread and writes signals only from handlers. Neither front-end owns persistence or a second source of truth.

## 7. Validation, search, and readiness

Validation is deterministic and independent of TUI/CLI. It covers schema and encoding, workspace structure, unique identities, references, parent and dependency cycles, decision supersession, attachment references, and static lifecycle consistency. Diagnostics include stable codes, file/field locations, severity, and remediation text, with human and machine-readable formats and meaningful exit codes. Callers distinguish `invalid_document` (source fails validation), `index_stale` (valid source is newer than its derived index), and `coordination_unavailable` (source may be valid, but guarded ownership cannot be established).

The index is disposable and scoped to one worktree snapshot. Search and readiness must expose stale/incomplete index state. A guarded operation must validate its current source files directly and cannot rely on an older search result. Readiness excludes invalid, completed, cancelled, blocked, dependency-blocked, and actively claimed tasks. Parent/child structure and execution dependencies are distinct relationships.

### Hybrid multi-clone collaboration

Git is the transport for durable workspace documents. The organization's existing issue/PR tracker is the assignment authority across independent clones and should reference the canonical Dyad task ID. Dyad's local coordinator is limited to one local clone coordination domain: linked worktrees in that clone share claims; separate clones do not. The task document remains the durable contract and lifecycle record. A local claim never implies that an external contributor is unassigned or that a remote clone has observed the claim.

Repositories that adopt this workflow require a PR status check running `dyad validate` on the host's candidate merge tree, and on merge-queue candidates when used. The check validates the whole tracked workspace and blocks invalid schemas, duplicate canonical IDs, broken references, dependency cycles, and static lifecycle errors. It uses no XDG index or coordinator state, and it cannot detect duplicate assignments. Same-document edits remain ordinary Git conflicts resolved by a human; the check must run again on the resolved candidate tree. Cross-clone live claims or assignment synchronization would require a separate networked coordination design and are not implied by this contract.

Agent-side, validation is also delivered through harness hooks. `internal/hook` exposes a hidden `dyad hook` command that consumes Claude Code/Codex-shaped JSON payloads (and normalized payloads from the generated OpenCode plugin): a per-edit tier parses only the touched managed file and returns advisory context, and a turn-end tier runs the existing full `workspace.Validate` when the session touched managed documents — including shell-mediated edits detected via `git status` on `.dyad/**` — blocking at most once per distinct diagnostic set per session. Session state (touched digests, clean-pass digests, blocked fingerprint) is ephemeral JSON under the XDG state root (`dyad/new/hooks`) keyed by repository root and session id; it triggers and dedupes validation but never supplies a verdict, and no persistent validation-result cache exists. `dyad setup` installs the manifests as an explicit default-off opt-in (Claude Code `.claude/settings.local.json`, Codex `.codex/hooks.json`, OpenCode `.opencode/plugins/dyad.ts`), merging into shared settings with plan digests and removing only Dyad-owned entries at teardown; `dyad doctor` reports wiring truth from disk. Hooks never run in CI and do not weaken the gate above.

### Phase 2 index implementation

`internal/index` turns the current `workspace.Snapshot` into document and artifact records plus typed relationship edges. The SQLite adapter lives in `internal/index/sqlite`; it is isolated from Classic's store and stores the index below the user cache directory using a hash of the canonical worktree path. Repository-local cache paths are rejected, including paths redirected into the checkout through symlinks.

Every search and status request scans current managed Markdown, hashes bytes, and synchronizes current state before reading FTS results. The parse cache is keyed by relative path and exact content digest. A matching entry avoids reparsing, while workspace-level checks and relationship validation still run over the current file set. Transactions reconcile changed, invalid, renamed, and deleted records. FTS5 indexes valid documents and explicitly referenced durable UTF-8 text artifacts up to 16 MiB each. Local and binary artifacts are excluded; skipped oversized artifacts receive a warning diagnostic.

Missing databases, including orphaned WAL/SHM sidecars, are recreated from source. Corrupt SQLite files and broken FTS indexes are discarded and rebuilt. A failed scan/index synchronization is surfaced as stale and cannot return old hits as current. The Phase 2 CLI entry points are `dyad search QUERY`, `dyad index status [PATH]`, and `dyad index rebuild [PATH]`. Filesystem watchers are not part of this phase; digest scans provide change detection and watchers may be added later only as an optimization.

## 8. Human and agent interfaces

The native filesystem and shell are the primary integration model. The minimal command surface is expected to cover `init`, `validate`, `ready`, `search`, `task claim/release/transfer/complete`, and `doctor`; final names and flags are not fixed here. Commands validate input, call shared domain services, and produce human and structured output.

Project onboarding is a separate `setup` service and CLI form. It composes the
existing workspace initializer with embedded repository skill files and a
bounded managed instruction section. Project scope is the default; explicit
user scope targets universal user skills and Codex user instructions. Setup
preflights target files, refuses conflicts and symlinks, and records hashes of
its managed content so later updates do not replace user edits. Project setup
metadata lives at `.dyad/setup.json`; user setup metadata is under the user
home. The manifest records content digests, setup ownership, created-file
status, and instruction separators. These metadata files track setup
ownership, not task state or leases.
The workspace-only `init` contract remains unchanged (DEC-130, DEC-131).

The `dyad` Agent Skill is the semantic interface for interpreting engineering
intent and authoring Dyad knowledge. It exposes five commands: `init`,
`explore`, `plan`, `decide`, and `refine`. The skill guides judgment and
filesystem edits; deterministic validation, context resolution, readiness,
and lifecycle operations remain CLI responsibilities. `plan` also supports
converting selected existing Markdown plans, with source provenance,
reconciliation against existing records, and validation. It preserves source
files and reports omissions and conflicts.

The skill discovers the canonical document protocol through an offline copy
of `docs/protocol/v1.md` generated from that source and checked byte-for-byte.
The binary remains the validator. The generated reference does not create a
second protocol authority. During upgrades from `dyad-planning` and
`dyad-migration`, setup preserves and reports modified or unowned files;
unmodified setup-owned content can be safely replaced or removed according to
the reviewed upgrade plan. Classic ledger migration remains the separate
`dyad migrate classic` CLI workflow and is never implicit in skill commands.

Open-question tracking is a deterministic workspace operation, not a
skill-only convention. The workspace service owns raising, listing,
showing, and resolving questions as validated `.dyad/questions` documents
(generated UUIDv7 identities and timestamps, anchor and priority
validation, exact-duplicate rejection with the existing record, and
near-duplicate reporting). Resolution writes a linked decision document
through the same no-clobber creation and digest-guarded replacement
primitives as task lifecycle writes, then stamps the question's
`resolution_decision_id`, `resolved_at`, and `updated_at` only after the
fully updated document validates; a decision is `proposed` unless explicit
human acceptance is asserted. The CLI and MCP adapters share these
operations, MCP/setup instructions carry the requirement to raise
consequential ambiguity during any workflow and to describe every filed
question in full in session reports, and task/release-anchored questions
surface through context resolution. Because new Dyad has no release-cut
operation yet, the release gate is exposed as `dyad question
check-release`: it fails on open critical questions anchored to the release
directly or through its tasks, and `--force` records the override by
setting the release document's `forced` field under a guarded write.

The skill's structural and behavioral evaluation evidence is tracked
separately from this architecture contract; a valid generated reference or
successful command invocation alone does not establish behavioral quality
or release readiness.

`dyad teardown` removes only an identified new-Dyad `.dyad/` tree and the
current worktree's hashed derived-index directory after a digest-checked
preview. A `.dyad/ledger` legacy Classic raw mirror blocks all mutation, and a
`.dyad/` directory without a valid new-Dyad manifest is preserved as ambiguous
content. The index path stays lexical beneath the canonical user-cache root;
symlinks in any derived path component are conflicts. Trees are atomically
renamed to unique sibling quarantine names without replacement, then the moved
inode and digest are checked before deletion; changed objects are restored when
safe or retained in quarantine with an error. On platforms without an atomic
no-replace directory rename implementation, or when a target filesystem does
not support that operation, an apply-time capability probe fails before any
agent or configuration targets are changed; dry-run remains write-free.
`--remove-all` removes files marked setup-owned in the setup manifest only
when their content still matches; instruction cleanup removes only the marked
section and restores its recorded separator. It removes exact `dyad_workspace`
entries from each supported client's project or explicitly selected user
configuration, preserving other servers and settings. Customized, malformed,
or legacy-ambiguous content is reported as a conflict and aborts apply before
changes. Root-relative traversal refuses symlinks/special files, binds apply to
file and root identities, revalidates every target before mutation, and reports
completed targets if an unexpected failure occurs. The shared coordinator,
claims, registry, and Git identity remain outside teardown because linked
worktrees share them and live claims may exist.

The TUI is required for the first preview and uses the same services. It provides per-workspace task queues/tree/detail, rendered Markdown, decision navigation, search, diagnostics, essential lifecycle/ownership operations, and recovery guidance. Cross-project Glance, release cutting, rich attachment-revision management, advanced graph visualization, and optional web are deferred by default. An optional stdio MCP adapter exposes typed tools covering the full execute loop (creation, validation with index freshness, search/readiness, claim/heartbeat/transition/release/complete, questions) alongside output-schemed command gateways for remaining CLI operations, through the same service composition (DEC-128); existing Classic tool-name parity is not a requirement. It also serves `dyad://` resources with subscriptions driven by a `.dyad/**` digest-poll watcher emitting `notifications/resources/updated`, and `dyad plan`/`execute`/`decide` prompts sourced from the embedded skill playbooks. The adapter never opens Classic storage, and its catalog is separate from Classic's MCP server.

ICM contributes hierarchical context discovery, progressive disclosure, scoped instructions, persistent artifacts, explicit contracts, validation gates, and fresh-agent traversal. Dyad deliberately adds stable document identity, dependency edges, validated lifecycle, Git worktree awareness, and local guarded ownership. MCPFS informs filesystem-native interaction patterns only; its read-only/developer-demo status does not establish the target's writable coordination model.

## 9. Dyad Classic migration boundary

Classic migration is one-way, dry-run-first, non-destructive, and repeatable. The original XDG database and central attachment tree remain intact. The migration report maps every source family, counts source/migrated/archived/excluded records per project, records every identifier mapping, hashes materialized attachment revisions, validates all references, lists unsupported records and warnings, and balances counts by family. Unsupported data is an error until explicitly archived or excluded with reason and retrieval location.

Classic claim/session fields are historical audit metadata only and never become active leases. MCP replay records, local preferences, secrets, live sessions, and active claims are excluded or kept in local archive according to the migration policy. A source digest and destination hashes make reruns idempotent. Changed existing targets are conflicts; migration never overwrites them and never edits the original database.

The migration edge lives in `internal/classicmigration` and is composed by `cmd/dyad` through `internal/classicmigration/cli`. The regular `internal/cli` package has no Classic imports. `internal/classicmigration/classic` opens the XDG database in SQLite read-only/query-only mode and uses Classic domain read services; it does not run schema migrations. Attachment revisions are streamed through the read-only export path without creating or trusting Classic cache files. Dry run writes nothing. Apply requires a complete, valid plan, writes new files without replacement, and installs the review report last. Deterministic UUIDv7 identities and output hashes allow safe no-op retries; changed targets stop the retry.

The migration adapter coordinates setup previews for Git repository destinations before applying records, then applies the digest-checked agent changes. Classic-generated instruction and skill fingerprints permit bounded replacement; edited material stops the cutover. MCP entries are switched only when recognized, and shared user skills and MCP registrations require separate selection. Record and agent writes are not a single transaction; failures after record apply report the partial cutover.

The context resolver is a separate read model used by `dyad context resolve`. It returns bounded file references for root and applicable directory context, the selected task and parent chain, direct dependencies and record links, and the linked release or question context. Agents read those files progressively; the resolver does not concatenate document bodies or recursively expand every relationship.

The initial 2026-12-07 dogfood dry run exposed 231 validation errors across 177 tasks. Under DEC-120, affected acceptance criteria were repaired in the Classic source while preserving historical statuses. The final read-only dry run covered all eight registered projects and 840 task documents with `ready=true`, `complete=true`, zero validation errors, zero conflicts, balanced source-family coverage, and no unsupported tables. It created no target files. Migration apply has not run for any registered project.

## 10. Phase boundary and review

This is the accepted architecture for new Dyad, with consequential decisions recorded in DEC-104 through DEC-126. DEC-116 defines interactive bootstrap/recovery confirmation; DEC-117 allows guarded direct completion from `in_progress`; DEC-120 preserves invalid historical Classic task meaning; DEC-121 chooses public GitHub releases and defers Homebrew; DEC-123 marks the first distribution as an experimental prerelease; DEC-124 versions the workspace protocol independently from CLI semver; DEC-125 defines the runtime cutover; DEC-126 staged it until explicit integration authorization, which was given on 2026-12-08. DEC-132 defines protocol v2 archive compaction: hot tasks stay individual files, terminal tasks may be sealed — only via the explicit, confirmed `dyad task archive` command, never automatically — into per-release plain-text packs under `.dyad/archive/` with a digest-verified manifest; sealed records resolve through the disposable index, are excluded from search/TUI by default, expand for full CI validation, and never use Git LFS. The `dyad doctor` suggestion (configurable, suppressible) is the only compaction hint. DEC-133 fixes the large-file policy its binary-artifact question left open: a fixed 1 MiB ceiling for durable tracked artifacts in the first preview, no Git LFS, no Dyad-managed external storage, and oversized files preserved only as local quarantined artifacts (`visibility: local`, sha256-verified) with shrink-or-externalize remediation. This change applies the new runtime to `cmd/dyad` on `main`; `classic` preserves Classic implementation and history. Classic XDG databases and attachments remain outside Git and are preserved independently. Public release work remains a separate action.
