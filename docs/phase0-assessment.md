# Dyad Rewrite — Phase 0 Assessment

**Historical status:** At this report's 2026-12-06 inspection, Phase 0 was complete, the architecture review had authorized Phase 1, Phases 1–4 were being implemented in the `experimental/dyad` checkout, and the local `main` ref still matched the Classic baseline. Those branch and phase notes describe the inspection snapshot, not current repository state. The current phase and public-preview readiness are tracked in [`new-dyad.md`](new-dyad.md) and [`release-readiness.md`](release-readiness.md).

**Basis:** repository state at `94a99f5d6b197e2cd39bb3e581ebfb4ab2e78084`, inspected 2026-12-06; user-approved rewrite charter in [`new-dyad.md`](new-dyad.md) and its supplemental Phase 0 product clarifications. The authority boundary is DEC-104. DEC-105 through DEC-113 were accepted during the Phase 0 architecture review; DEC-115 records the corrected branch and handoff strategy; DEC-116 and DEC-117 resolve the Phase 3 confirmation and completion questions; DEC-120 supersedes DEC-119 on preserving invalid Classic tasks and blocking apply until source repair.

## 1. Executive summary

The rewrite is technically feasible, but it is a change of product authority, identity, and coordination model—not a storage-adapter replacement. The recommended target is:

- Markdown and deliberately promoted project files under `.dyad/` are authoritative for durable knowledge.
- A small manifest carries a portable project identity. Document IDs are immutable and independent of paths and display numbers.
- SQLite indexes the checkout and stores same-machine operational coordination. It is disposable for document discovery, but its claim state must fail closed when loss is detected.
- Git carries collaborative documents. Dyad never stages, commits, pushes, or treats a clone as a live coordination peer.
- For multi-clone organizations, the existing issue/PR tracker assigns work across clones; Dyad claims remain local to each clone and coordinate its linked worktrees and agent swarm. A required PR check validates the candidate merged workspace.
- `main` is the new-Dyad development line. The `classic` branch and preservation tag retain the pre-rewrite code and history. The existing local binary and XDG database still serve legacy work during the staged replacement; the XDG database and attachment tree are outside Git and are preserved independently.
- The first preview focuses on workspace initialization, validation, search, tasks and decisions, guarded task ownership, a functional TUI, and safe one-way migration. Release cutting, rich attachment management, Global Glance, web, and full MCP parity are deferred by default.

The largest design risk is the boundary between checked-out document revisions and repository-wide local claims. The local coordinator must bind a claim to a stable task ID and the exact task-document revision it observed. A second worktree may share the claim domain, but a divergent task revision must be reported as a conflict. Missing or corrupt coordination state must not be treated as an empty claim table without an explicit recovery step.

## 2. Evidence and preservation

### Git and working environments

- `main` and the local `classic` branch both started at `94a99f5d6b197e2cd39bb3e581ebfb4ab2e78084`; at inspection, `main` matched `origin/main`. `main` is designated for new Dyad; `classic` preserves the pre-rewrite baseline.
- Release tags `v0.2.0` through `v0.5.0` are present.
- A local annotated tag, `dyad-classic-pre-rewrite-2026-12-06`, now pins the inspected Classic commit. It is local and has not been pushed.
- The repository has a second detached worktree at `/home/albetnv/code/dyad-audit`, commit `1239b48`; its untracked `AGENTS.override.md` is preserved and the worktree was not changed.
- The main worktree had pre-existing untracked `docs/new-dyad.md` and `.claude/skills/impeccable`. The target spec received only the specific Phase 0 status, identity-example, and taxonomy corrections listed in this report; `.claude/skills/impeccable` remains untouched. This Phase 0 produced documentation changes only; no product code was changed.
- The installed `/home/albetnv/.local/bin/dyad` is 34 MB and reports `0.5.0-20-g94a99f5`. `scripts/install_local.sh` replaces this path, so it must not be used to install a preview while Classic remains the working product.

**Preservation plan (DEC-115):** keep existing history and tags; do not rewrite or squash the `classic` branch. Develop the new product on `main`. Complete Phase 1 in the current main worktree, then hand off this checkout on `experimental/dyad` for review. Keep the detached audit worktree unchanged. The `classic` branch preserves code and history; the live XDG database and attachments require separate preservation because Git does not contain them. Do not push the local preservation tag without explicit publishing authorization.

### Existing XDG state

The shared XDG store is live. It was inspected read-only except for the authorized self-tracking task TSK-201. Its database has a live WAL, so a raw file copy is not a safe backup method.

| Scope | Projects | Tasks | Task scopes | Criteria | Decisions | Questions | Releases | Attachment revision records |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| All registered projects | 8 | 817 | 2,651 | 2,490 | 516 | 73 | 5 | 196 |
| Dyad project (`PROJ-1`) after TSK-201 | 1 | 166 | 562 | 492 | 97 | 9 | 3 | 70 |

The Dyad project has 164 done tasks, one in progress, and one awaiting review (TSK-201 is the new Phase 0 task). Its 97 decision rows include 76 accepted and 21 superseded records; its nine questions include six open and three resolved. Its 70 attachment rows include 65 Markdown, one plain-text, and four PNG records; 43 are delta revisions and 27 full revisions. The attachment directory contains two derived `.final` caches in addition to the persisted records.

The global database also holds 1,247 MCP replay records, which are operational idempotency state, not durable engineering documents. It has no configured raw-sync settings, and none of the eight registered roots currently has a default `.dyad/ledger` mirror. The XDG directory is about 49 MB, including a 39 MB database, 5.4 MB WAL, and central attachments. No database, attachment, or binary was copied, deleted, or migrated.

**Backup rule:** before a future migration, make a SQLite online backup to a permission-restricted XDG location while preserving the original database and attachment tree. Do not copy a live `.db` file alone. Read attachment revisions through the attachment service so deltas are materialized and verified; never treat `.delta` files or `.final` caches as portable source data.

## 3. Classic product inventory

The canonical baseline is [`specification.md`](specification.md), [`architecture.md`](architecture.md), and the actual implementation. The code has feature packages for project, task, decision, question, release, attachment, search, export, ledger sync, workflow, setup, and path completion; SQLite, CLI, MCP, TUI, and web are adapters. The inspected tree contains 106 Go test files. Tests were read, not run.

| Existing capability | Current representation and implementation | Engineering need |
|---|---|---|
| Projects and profile | `projects` rows keyed by registered root path; Markdown description shown on Glance | Select the current repository and give it a shared human-readable cover |
| Tasks | Rows with parent links, status, summaries, partial progress, decision and release references | Track hierarchical work and resume it across sessions |
| Task dependencies | No explicit dependency-edge table or field; parent/child hierarchy is the only task relationship in the current schema | Order work and exclude blocked work from readiness; new dependency edges have no Classic records to migrate |
| Scopes and criteria | Ordered `task_path_scopes` and `task_acceptance_criteria` rows | Bound code ownership and make completion reviewable |
| Decisions | Immutable ADR rows with accepted/proposed/rejected/superseded lifecycle and supersession links | Preserve architectural constraints and their history |
| Questions | Open/resolved rows with task, release, path, priority, and resolution-decision anchors | Make ambiguity visible and resolve it into durable guidance |
| Releases | Planned/cut rows with critical-question guardrails and passive Git metadata | Group milestone work and audit release cuts |
| Attachments | Central XDG payloads; project or task ownership; full/delta revisions; captions and indexed text | Preserve specs, evidence, images, and revision history |
| Search and bundle | SQLite FTS5; execution bundle joins task, explicit decisions, relevant questions, and attachments | Find context and give a fresh agent bounded, structured input |
| Path completion | Lazy directory-by-directory suggestions with ignore filtering; no repository-wide index | Help enter valid path scopes without scanning or changing repository contents |
| Coordination | Advisory claim fields in tasks; guarded status transitions; workflow transaction/replay for compound MCP writes | Coordinate callers and make retries safe |
| Portability and mirror | `.dyadpack` export/import plus optional deterministic raw JSON mirror | Move context and inspect or version exported records |
| CLI | Commands for register, project, task, decision, question, release, attachment, search, export/import, sync, setup, global, serve, version, TUI, and uninstall | Human scripting and administration |
| MCP | Stdio tools for project/task/decision/question/release/attachment/search plus resources and replay-safe workflows | Integrate agents without terminal UI interaction |
| TUI | Glance, Docket, Releases, Global Glance, Find, Markdown/image attachment reader, task/context editing | Human triage, navigation, and ledger editing |
| Web | Optional `dyad_web` build with LAN access code; Solid UI reads/writes projects, records, attachments, and cross-project search | Phone/browser access to shared ledger |
| Setup and skills | Agent configuration, managed instructions, planning and migration skills | Help supported agents discover and use Classic |
| Configuration and uninstall | XDG `config.toml`, `dyad.db`, attachments/exports; uninstall can remove the binary and optionally clear config | Local preferences and lifecycle management |

Current task statuses are `unassigned`, `in_progress`, `awaiting_review`, `blocked`, `done`, and `cancelled`. Claim fields are self-reported metadata today and do not authorize updates. Classic has parent/child task hierarchy but no independent dependency relation; do not infer dependency edges from parentage or `blocked` status. The rewrite adds explicit dependency edges as a new capability. Guarded task ownership becomes an actual local guarantee, while open file edits remain available.

## 4. Disposition matrix

`RETAIN` means the capability remains substantially unchanged; `ADAPT` changes its representation or interface; `REPLACE` supplies the need with another mechanism; `REMOVE` ends it; `DEFER` keeps it desirable but outside the first preview.

| Classic capability | Need | Disposition and target | Migration | First preview | Rationale |
|---|---|---|---|---|---|
| Project registration/profile | Identify and describe a repository | **ADAPT** — tracked workspace manifest plus profile document; local clone/worktree paths stay in local metadata | One workspace per registered project; preserve name, description, Classic ID alias, and timestamps | Required | Paths are checkout-local; profile is collaborative knowledge |
| Task hierarchy and lifecycle | Plan, act, block, review, complete, and reopen work | **ADAPT** — task Markdown with validated relationships; guarded commands for claim, transfer, and completion | One task per document; preserve status mapping, parent links, summaries, partial work, and legacy ID map | Required | Durable contract belongs in Git; ownership is runtime state |
| Path scopes and acceptance criteria | Bound work and review completion | **RETAIN** semantically in task frontmatter/body | Preserve scope order and normalized strings; preserve criterion order and satisfied state | Required | Core engineering contract; no reason to discard |
| Task decision references | Explain applicable constraints | **RETAIN** as typed references to decision IDs | Rewrite references through the migration ID map; report unresolved links | Required | Explicit references avoid accidental context injection |
| Task dependencies | Exclude work whose prerequisites are incomplete | **ADAPT** by adding explicit typed dependency references | No Classic dependency edges exist; migrate parent links as hierarchy only and never infer prerequisite direction | Required as a new capability | Parentage is not equivalent to an execution dependency |
| Decision/ADR log | Record constraints and tradeoffs | **ADAPT** to one decision document type with ADR-style sections | One document per decision; preserve options, chosen decision, consequences, status, and supersession graph | Required | Classic already uses decisions as ADRs |
| Open questions and resolutions | Surface ambiguity and retain its outcome | **ADAPT** to question documents linked to tasks/releases/scopes and decision documents | Preserve open/resolved state, priority, anchors, resolution IDs, timestamps | Basic create/list/resolve recommended for preview | Questions support blocked-work recovery; no second decision type |
| Releases and cut guardrails | Organize milestones and prevent unsafe cuts | **ADAPT**, but release UI and cut guardrails **DEFER** by default | Preserve every release document and question/task relation; retain Git metadata as historical caller-supplied values | Deferred | A milestone record is durable history; cut workflow is not required for initial task coordination |
| Attachment content and revisions | Keep evidence, specs, and binaries available | **ADAPT** to linked project files with explicit promotion; rich revision tooling **DEFER** | Materialize every revision; preserve captions, ownership, media type, supersession, timestamps, and old ATT IDs in an archive/map | Link/read ordinary files; revision UI deferred | Git history can version promoted files; private evidence must not be committed implicitly |
| Search and execution context | Discover relevant docs without loading all history | **RETAIN** via reconstructable SQLite index and explicit task references | Rebuild from documents; no FTS rows migrate | Required | Derived index is the intended SQLite role |
| Path completion | Enter path scopes and navigate files efficiently | **ADAPT** to lazy filesystem suggestions for TUI/CLI; typed paths still resolve literally | No index data migrates; preserve ignore semantics in the new workspace | Required for scope entry in the TUI | A filesystem-native product still benefits from scoped path discovery |
| Glance and cross-project overview | Triage across project work | **ADAPT**; cross-repository aggregate view **DEFER** | No unique source records beyond project/task docs | Per-workspace TUI required | Global view depends on local repository discovery and can follow the first preview |
| `.dyadpack` import/export | Move records between installs | **REPLACE** for normal collaboration with Git clone/branch/merge; retain a one-way Classic migration tool | Keep `.dyadpack` as a Classic source input if needed | Migration path required; general pack format deferred | Git is the new transport; avoid two competing collaboration protocols |
| Raw `.dyad/ledger` mirror and `dyad sync` | Version/read ledger records | **REPLACE** with authoritative Markdown documents; no automatic Git actions | Detect any legacy mirror; never overwrite or interpret it as the new protocol without an explicit migration plan | Required tracking policy; sync command removed from new interface | The mirror was derived; the target workspace is source data |
| Claims, MCP replay, partial tracking | Coordinate and make compound writes recoverable | **ADAPT** claims to local leases; replay IDs to operation journal; keep durable partial results in task docs | Claims become expired historical notes, never live leases; replay rows do not migrate | Guarded claim and completion required | Durable status and local ownership are different state categories |
| CLI and shell surface | Automate and operate work | **ADAPT** to a small filesystem-oriented command set (`init`, `validate`, `ready`, `search`, `task claim/complete`, `doctor`) | No CLI commands need one-to-one mapping; preserve underlying workflows through docs/commands | Required | Native file operations replace specialized metadata editing |
| MCP tools/resources | Integrate agents lacking shell/filesystem access | **DEFER** full compatibility; optional thin adapter after adoption research | No MCP replay/session state migrates; document references remain available to adapters | Optional, not required | Preserve workflow access, not every tool name |
| TUI | Human understanding and coordination | **ADAPT** over the new domain and local index | No TUI state needs migration; preserve useful navigation and visual language | Required | User requires a functional human-first interface |
| Optional LAN web interface | Browser/mobile ledger access | **DEFER** | No runtime/server/session state migrates | Deferred | User explicitly marks it deferred by default |
| Setup, agent config, skills | Onboard agents consistently | **ADAPT** to minimal repository instructions and optional skills | Preserve user-owned agent config; do not rewrite it during workspace migration | Minimal onboarding required | Agent independence favors a portable entry point over native integration breadth |
| User preferences and shared config | Control local behavior and workspace conventions | **ADAPT**: shared non-secret settings tracked; personal settings stay local | Split Classic config explicitly; never copy secrets into `.dyad` | Required precedence and path policy | Local preferences and project policy have different sharing semantics |
| Uninstall and version reporting | Remove or identify installed software | **ADAPT**; uninstall leaves repository documents untouched | Never delete `.dyad` or original Classic DB as part of migration | Basic install/version docs required | Project knowledge is user-owned |
| Release build/CI | Deliver a reproducible binary | **RETAIN** the supply-chain and platform discipline, adapt product name/version at public release | No project data migration | Required before public preview | Rewrite does not justify weakening current release safeguards |

No domain category is discarded by default. In particular, deferred releases, questions, attachment revisions, and Classic interfaces remain represented in the disposition and migration report even when their old interaction surface is not rebuilt.

## 5. Proposed document taxonomy

Keep the workspace small and discoverable. Do not create empty directories or one file per historical database table automatically.

| Concept | Proposed representation | Notes |
|---|---|---|
| Workspace identity | `.dyad/manifest.yaml` | Versioned schema, immutable portable project UUID, creation metadata; no absolute path or clone identity |
| Project profile | `.dyad/PROJECT.md` | Human description and durable project-level context; local root path belongs in local metadata |
| Context | `.dyad/CONTEXT.md`; add child `CONTEXT.md` only when local scope needs it | Root `AGENTS.md` points here; context files explain discovery and scope, not duplicate record bodies |
| Implementation, review, and handoff artifacts | Existing project `docs/` locations or `.dyad/artifacts/` after explicit promotion | Durable findings and approved review artifacts are collaborative; scratch output, private notes, and active handoffs remain local until promoted |
| Task | `.dyad/tasks/<immutable-id>.md` | Frontmatter for identity, title, lifecycle, dependencies, typed references, scopes, and structured criteria; body for objective, constraints, progress, and result |
| Decision | `.dyad/decisions/<immutable-id>.md` | Single type; ADR sections for context, options, decision, consequences, status, and supersession |
| Open question | `.dyad/questions/<immutable-id>.md` | Status, priority, task/release/path anchors, and optional resolution decision; the resolution remains a decision document |
| Release | `.dyad/releases/<immutable-id>.md` | Name, version, status, historical Git values, and task/question references; cut workflow deferred |
| Specification | `.dyad/specs/<immutable-id>.md` only when a spec is a project coordination record | Product specs may remain in ordinary `docs/`; do not duplicate canonical repository docs |
| Durable artifact/attachment | `.dyad/artifacts/` with a small manifest or stable references | Only after explicit promotion; binary payload remains an ordinary Git file |
| Local/private artifacts | `.dyad/local/` | Ignored by Git; not a portable project source. Promotion copies to a deliberate durable path |
| Migration report/archive | `.dyad/migrations/` for shared report; local source snapshot remains outside repo | Report counts, ID mapping, warnings, and source digest; no whole-database dump in the repository |

**Accepted identity rule (DEC-113):** use UUIDv7 as the immutable canonical ID in frontmatter and every relationship. File path, title, sequence number, and branch are not identity. A short human alias may be displayed, but references resolve only through the canonical ID; aliases are advisory and duplicate aliases are diagnosed. Preserve Classic `TSK-n`, `DEC-n`, `Q-n`, `REL-n`, and `ATT-n` as migration aliases, not as the new identity.

The document schema must define unknown-field preservation, YAML typing, duplicate keys, line-ending/encoding rules, headings that map to fields, relation cardinality, deletion/tombstone policy, and forward-compatible schema migration. A parser must never reserialize a file merely to index it. When Dyad edits a field, it must preserve unrelated body bytes and reject a write if the expected base digest no longer matches.

## 6. Git tracking, privacy, and configuration

**Default:** `.dyad/` documents are Git-eligible; Dyad does not stage or commit them. A repository `.dyad/.gitignore` excludes `.dyad/local/`, index/cache/temp/log files, and machine-local files. The checked-in ignore file is conservative and never blanket-ignores all of `.dyad/`.

- Tasks, decisions, questions, releases, shared config, context, specs, templates, and deliberately promoted artifacts are collaborative documents.
- Credentials, tokens, host paths, local preferences, active sessions, leases, heartbeats, logs, private notes, scratch output, and generated indexes are local-only.
- Attachments are **not** automatically safe to commit. Migration imports unreviewed payloads into an ignored quarantine; an explicit promote action copies selected files into `.dyad/artifacts/` and reports size, media type, and destination. No Git LFS requirement is assumed.
- Large binary handling is unresolved: promotion must report byte size and checksum, but the project needs an explicit reviewed threshold and a policy for Git LFS or externally stored artifacts before it can promise portable handling of very large payloads. Until then, oversized items stay quarantined and migration reports them; they are never silently omitted.
- References to missing, ignored, or absolute external files validate as unresolved/local-only with a path and remediation. They must not be silently converted into public project files.
- Configuration precedence proposal: built-in defaults < user XDG config < tracked project config < environment < CLI flags. Secrets are valid only in the user/secret-provider layer; validation rejects secret-looking keys in tracked config.
- Initialization previews files and ignore changes. It does not overwrite unrelated `.gitignore`, agent configuration, or existing `.dyad` content.
- If `.dyad/ledger` exists from Classic raw sync, initialization identifies it as legacy, refuses implicit reinterpretation, and offers a dry-run migration. It remains untouched until an explicit apply step.

## 7. Repository, worktree, and document identity

| Identity | Proposed source | Scope and behavior |
|---|---|---|
| Logical project | UUID in tracked `.dyad/manifest.yaml` | Preserved by clone and branch; identifies the same project history without asserting live coordination |
| Local clone/coordinator | Random ID stored in the shared local Git common-dir config or equivalent local Git metadata | Shared by linked worktrees; unique in a separate clone; no absolute path in tracked docs |
| Worktree | Local Git worktree identity plus current document-tree fingerprint | Each checkout has its own working revision and index snapshot |
| Document | Immutable random canonical ID in frontmatter | Survives file rename, branch, checkout, and merge; collision checked across the loaded workspace |
| Agent session | Caller-supplied label plus generated local session ID | Audit identity only; not authentication. Coordination is same-OS-user/local-host in preview |
| Task claim | `(local coordinator ID, canonical task ID)` plus lease ID, worktree ID, agent session, task revision digest, created/heartbeat/expiry | Shared among same-repo worktrees; independent clones never claim to share state |

The local coordinator database lives under XDG state, keyed by the local coordinator ID. It is distinct from the reconstructable index, even if both use SQLite. `git rev-parse --git-common-dir` is the discovery input for linked worktrees, not a portable project ID. A separate clone gets a new local coordinator ID even when its manifest UUID is identical.

Claim acquisition compares the worktree's task digest with the digest observed by the active claim. A divergent digest conflicts; the caller must reconcile or explicitly recover. Completion rechecks the claim token and task digest before writing. The lease record does not rewrite task Markdown; durable lifecycle status and runtime ownership are separate fields. A lease whose heartbeat expires becomes `stale/unverified`, not automatically available. Reassignment requires a liveness check or explicit human recovery. Same-machine, same-OS-user worktrees are in scope; cross-machine and cross-user filesystem coordination are deferred.

**Hybrid organization workflow (DEC-118):** the issue/PR tracker is authoritative for assignment across independent clones and references the canonical Dyad task ID. Tracked task documents remain authoritative for task contracts, dependencies, criteria, and durable lifecycle history. A local coordinator only arbitrates claims within one clone's linked worktrees. It cannot see, block, or infer claims in another developer's clone. The host's required PR status check validates the candidate merged `.dyad/` workspace; it does not synchronize claims or detect duplicate assignments.

If the coordinator DB is absent or corrupt for a known local coordinator ID, guarded commands return `coordination_unavailable` and fail closed. The Git common-directory identity, worktree identity, XDG binding registry, and coordinator marker provide separate local evidence. Recovery requires checking active work and explicit acknowledgement; it preserves corrupt state before replacement. When every local marker is missing, software cannot establish whether a worker remains, so bootstrap/recovery prompts interactively and requires `--confirm-no-prior-workers` for non-interactive use (DEC-116). Lease expiry remains stale/unverified until the operator confirms the prior worker stopped.

## 8. Filesystem/SQLite authority matrix

| Data | Authority | Derived/local representation | Writers and consistency | Recovery | Loss impact |
|---|---|---|---|---|---|
| Project identity and profile | Tracked manifest/profile document | SQLite parsed index | Native editor or Dyad; schema validation on read | Reparse from checkout | None if a clone or Git backup remains; uncommitted edits retain normal Git loss risk |
| Shared configuration, context, specifications, templates, and repository instructions | Tracked workspace/repository documents; secrets excluded | Parsed config/context index | Human or Dyad initializer; configuration precedence is deterministic; no secret values accepted | Re-read from checkout; restore from Git | Same as other tracked files; secret values are not part of this category |
| Tasks, decisions, questions, releases | Tracked Markdown documents | SQLite row/index/graph | Open edits allowed; supported guarded lifecycle writes use expected document digest | Rebuild indexes; preserve invalid source and report diagnostics | Durable knowledge is lost only if all file/Git copies are lost |
| Promoted artifacts | Git-tracked file and its manifest/reference | Search metadata and content hash | Explicit promotion/edit; content is not mutated through the index | Rehash/reindex from files | Same as other Git files; uncommitted binary changes may be unrecoverable |
| Local/private artifacts and preferences | Local XDG state or `.dyad/local/` | Optional local index | Current OS user only | May be lost; never presented as clone-portable | Expected local-only loss; no portable project knowledge is claimed |
| Credentials and secrets | User secret provider or protected local config | None; never indexed or migrated into tracked files | User or secret provider only | Re-enter/rotate through the provider | Secret must be reissued; no project document loss |
| FTS, parsed frontmatter, dependency graph, validation cache | SQLite derived index | None | Rebuildable; watcher accelerates but does not define correctness | Delete/rebuild safely from checkout | No durable knowledge loss |
| Watcher cursors, temporary files, and local diagnostics | Local cache/log files | None | Dyad process; bounded and ignored | Discard/recreate; logs may be unavailable | No durable knowledge loss; diagnostic history can be lost |
| Local task leases, session IDs, heartbeats, operation journal | Local coordinator SQLite | Redundant coordinator identity marker outside the DB | Guarded commands only; heartbeat and explicit expiry/recovery | Missing/corrupt state freezes claims until recovery | Claim history may be lost; ownership safety is preserved by blocking new claims until recovery |
| Migration manifest and coverage report | Tracked report after user review | Dry-run plan in memory/local temp | Migration command writes atomically; never edits source DB | Repeat by source digest; refuse conflicting modified targets | A lost plan is reproducible while the Classic source and attachments remain intact |
| Git history and branch state | Git | Worktree-local filesystem view | User/Git commands; Dyad never stages or commits | Resolve merges explicitly; refresh per-worktree index | Uncommitted work may be lost; pushed tracked documents remain portable |

### Failure and recovery contract

The table is the proposed observable contract for the scenarios requested in the authorization. “Fail closed” applies to guarded ownership and completion, not to reading source files.

| Scenario | Caller outcome | Detection and authority | Recovery and human action |
|---|---|---|---|
| Direct Markdown edit | Ordinary file write succeeds; validation succeeds only if the document is valid | Next command reads current file; invalid source remains authoritative but is excluded from guarded actions | Reparse/reindex safely; author fixes invalid document |
| File changed while index is stale | Search refreshes or reports stale/incomplete; a guarded operation refuses to proceed on an old digest | Current file wins; diagnostics distinguish stale index from invalid document | Rebuild index from checkout; no human action if parsing succeeds |
| External rename/delete | Filesystem operation succeeds; validation reports missing files or dangling links | Stable ID finds a renamed file; missing referenced IDs are not silently deleted | Rescan automatically; human repairs links or confirms logical deletion |
| Concurrent direct edits | Both editors may report success; if a later save overwrote unseen bytes, Dyad may not detect the lost edit | Observed digest divergence or Git conflict is reported; source file/Git history remain authority | No safe automatic merge; human recovers from Git/editor history and resolves conflict |
| Guarded operation interrupted before file write | Caller receives no success; document is unchanged and operation remains pending | Journal and base digest show no file replacement; lease remains held/stale until reconciled | Cancel only if hashes prove no write occurred; otherwise operator recovers the lease |
| Interrupted after file write, before SQLite finalization | Filesystem update may have succeeded even though caller received no success | New file digest plus pending journal determines whether finalization is safe | Finalize idempotently and release lease only on exact match; otherwise require human repair |
| SQLite index update fails after document write | Document write succeeds and is reported as durable with degraded-index status; search is incomplete | File is authoritative; index generation is marked stale | Retry index rebuild; do not roll back the document |
| Index DB corrupted or deleted | Documents remain readable; search is unavailable until rebuild or rebuilds on demand | Derived index corruption is distinct from invalid source and from coordinator loss | Recreate from checkout; if coordinator state is uncertain, guarded operations remain unavailable |
| Lease heartbeat expires | New claim/transfer fails by default | Lease becomes stale/unverified; expiry is not proof that the agent stopped | Check local process/session or require explicit takeover acknowledgement |
| Operational metadata lost while agents may execute | Claim, renewal, transfer, and completion fail with `coordination_unavailable` | Independent local identity marker indicates a previously initialized coordinator; no empty claim table is assumed | Operator checks active work and explicitly acknowledges recovery; total loss of all markers requires explicit bootstrap confirmation |
| Git checkout changes documents | Git checkout succeeds; the current worktree index refreshes; completion fails if the claimed task digest changed | Each worktree retains its own source revision; shared lease carries the original digest | Reconcile task and claim; human resolves divergent edits before continuing |
| Merge introduces malformed/duplicate document | Git may complete, but validation fails and affected records cannot be used for guarded work | Stable diagnostics identify both paths/fields; invalid document is distinct from stale index | Preserve merge result; human resolves conflict/duplicate ID and reruns validation |
| Claim attempted on stale/divergent task | Claim or completion fails with a revision conflict | Diagnostic names expected/observed digest, task ID, and worktree | Refresh/reconcile; takeover is explicit and audited |
| Migration interrupted or repeated | Retry succeeds only when source digest and existing output hashes match; modified targets fail with conflict | Original DB and attachments remain authoritative and unchanged | Resume idempotently or clean only migration-owned temporary output; human resolves destination conflict |

**Guarded write protocol proposal:** journal the intent in local SQLite with operation ID and base digest; write a same-directory temp file; flush and atomically rename; flush the directory where supported; verify the new file digest; finalize the journal and lease in SQLite. On startup, reconcile pending journal entries from the file digest. This is recoverable sequencing, not a cross-filesystem/database transaction. If the filesystem cannot provide the required atomic rename/locking behavior, guarded operations fail with an explicit unsupported/degraded result. Watchers are an optimization; correctness checks reread or hash relevant files before guarded operations.

### Open edits and guarded lifecycle transitions

Ordinary editors may create tasks and edit titles, descriptions, context, scopes, criteria, references, progress notes, and proposed status values. Static validation can reject malformed schema, broken references, cycles, invalid criteria shape, and impossible lifecycle combinations, but it cannot prevent or reliably reconstruct every transition made outside Dyad. Direct edits remain a supported open operation and may bypass coordination guarantees.

The supported guarded lifecycle path is:

| Operation | Guard | Document effect | Direct-edit behavior |
|---|---|---|---|
| Create/edit descriptive fields or propose a status | None | Native file write | Allowed; subsequent validation checks static consistency |
| Acquire, renew, release, or transfer ownership | Atomic local coordinator check; exact task ID and base digest; readiness and validity checks | Claim/release changes local lease; claim may transition `unassigned` to `in_progress` through journaled write | Cannot create a valid lease; a manual status change does not grant ownership |
| Mark `blocked` or return to actionable work | Guarded CLI recommended; checks task revision and references | Updates durable status with expected digest | Direct edits remain possible but are not coordinated with claims or readiness |
| Submit for review or complete | Guard required; recheck lease token, digest, dependencies, criteria, and validation | Writes `awaiting_review` or `done`, journals result, releases lease when terminal | Directly setting these values is possible but bypasses the supported completion guarantee; static validation cannot attest that guarded checks ran |
| Cancel or reopen | Guard required because dependency/readiness effects can change | Writes lifecycle state against expected digest and records local operation outcome | Direct edits remain possible; impacted tasks are revalidated and any claim conflict blocks guarded execution |

The lifecycle set retains Classic's `unassigned`, `in_progress`, `awaiting_review`, `blocked`, `done`, and `cancelled` values. `ready` is a derived queue result, not a persisted status: valid, unassigned, dependency-satisfied, and unclaimed tasks are ready. Under DEC-117, review is optional; a guarded transition directly from `in_progress` to `done` is allowed when completion checks pass.

## 9. Migration coverage and procedure

Migration is one-way and non-destructive. It reads Classic repositories through the existing services and leaves the XDG database and central attachments unchanged. It does not migrate MCP replay keys or active claims as live ownership.

### Phase 0 source coverage snapshot

These are source counts observed on 2026-12-06, not completed migration counts. No migration was run. Therefore migrated and archived counts are both zero; unsupported-record counts and generated identifier mappings are **not assessed yet**, rather than zero. The table identifies the source population that a dry run must account for.

| Source family | Dyad Classic project (`PROJ-1`) | All registered projects | Phase 0 mapping status | Migrated / archived now | Validation and warning |
|---|---:|---:|---|---:|---|
| Projects/profiles | 1 | 8 | Manifest + profile; aliases preserved | 0 / 0 | Not run; root paths stay local |
| Tasks | 166 | 817 | One task document per row | 0 / 0 | Not run; claim fields are not live leases |
| Task scopes | 562 | 2,651 | Ordered task fields | 0 / 0 | Not run; preserve literal scope strings |
| Acceptance criteria | 492 | 2,490 | Ordered task fields | 0 / 0 | Not run; preserve satisfied state |
| Explicit dependency edges | 0 in schema | 0 in schema | No source mapping; do not infer from parent links | 0 / 0 | Schema has no dependency-edge entity |
| Decisions | 97 | 516 | Single decision/ADR document type | 0 / 0 | Not run; preserve lifecycle and supersession |
| Open questions/resolutions | 9 | 73 | Question document + decision link | 0 / 0 | Not run; preserve anchors and resolution |
| Releases | 3 | 5 | Release document | 0 / 0 | Not run; release cut workflow may be deferred |
| Attachment rows/revisions | 70 | 196 | Materialized artifact files + revision manifest/archive | 0 / 0 | Not run; original payloads are in central XDG store |
| MCP replay records | Project-specific count not collected | 1,247 | Explicitly excluded operational idempotency state | 0 / 0 | Source DB remains intact; no replay guarantee migrates |
| Raw mirror settings | 0 configured | 0 configured | Detect/leave legacy mirror if encountered elsewhere | 0 / 0 | No current project has sync configured |
| User configuration | Not enumerated by key | Shared installation config | Split shared non-secret and local settings | 0 / 0 | Key inventory required in dry run; secrets never enter tracked files |

Every eventual dry-run report must add source IDs/counts by project, migrated and archived counts, unsupported rows with reasons and retrieval locations, canonical-ID-to-Classic-ID mappings, reference validation results, payload hashes, destination conflicts, and warnings. For each record family the counts must balance; an unclassified row is a hard failure, not an implicit exclusion. The reviewable report must omit secret values and machine-specific absolute paths; private retrieval locations belong in a separate local run manifest.

| Classic source | Target mapping | Special handling |
|---|---|---|
| Project row/description | Manifest and project profile | Keep old `PROJ-n` alias; no absolute root path in tracked docs |
| Task row | Task document | Preserve hierarchy, status, description, summaries, partial ratio, release/decision refs, timestamps, and metadata; claim data is historical, never an active lease |
| Task scopes/criteria | Ordered task fields | Preserve order, text, satisfied flags; validate paths and link every mapping |
| Decision rows | Decision/ADR document | Preserve status, options, consequences, timestamps, and supersession links |
| Question rows | Question document | Preserve priority, anchors, resolution link, status, and timestamps |
| Release rows | Release document | Preserve status, forced-cut flag, cut time, version, and passive Git fields |
| Attachment rows and payloads | Artifact manifest plus materialized payloads | Materialize every revision through service; preserve old ATT IDs and links; quarantine by default until explicitly promoted to Git |
| Search index | No migration | Rebuild from documents and promoted text artifacts |
| `sync_settings` and raw mirror | No active runtime setting migration | Detect existing mirror path; archive or explicitly import; never overwrite |
| MCP replay rows | No document mapping | Operational retry state expires with Classic; source DB remains preserved |
| XDG config | Split shared project config from local preferences | Secrets/preferences remain local; report every key with its target or exclusion reason |

For every project and record family, the coverage report must satisfy:

`source count = migrated count + archived count + explicitly excluded count`

Every archived or excluded record includes its source ID, reason, and retrieval location. Every payload includes source/target size and SHA-256; every mapped reference resolves. No unsupported record is silently dropped. Claim/session fields are retained only as clearly labeled historical audit metadata and never treated as a lease; session identifiers are excluded from tracked documents by default and reported in the migration manifest as local-only/excluded.

**Dry run:** reads the live DB and attachments, emits proposed files, counts, IDs, warnings, privacy classifications, and destination conflicts without writing. **Apply:** requires explicit confirmation; writes to a temporary sibling workspace; validates all generated documents and references; atomically renames into place only if the target is unchanged. **Retry:** source digest plus per-file hashes make a completed run idempotent; interrupted runs resume or clean only their own temp directory. Existing `.dyad/ledger`, non-empty workspace, symlinked destinations, and modified migration outputs are conflicts, never overwrite targets.

## 10. First preview and measurable acceptance

| Capability | Preview decision | Pass condition |
|---|---|---|
| Init and repository discovery | Required | A clean clone can initialize or discover one manifest without writing outside `.dyad` plus XDG local state; existing files remain byte-identical |
| Single-agent execution | Required | Starting from a ready task, a fresh process discovers the task, reads linked context, claims it, records results, completes through the guard, and passes workspace validation; any stale digest or unsatisfied criterion blocks completion |
| Document protocol | Required | Valid/invalid/duplicate-ID fixtures produce deterministic parse results, field locations, error codes, and exit codes; updates preserve unrelated body bytes |
| Filesystem changes and index | Required | Create/edit/rename/delete fixtures are reflected in `ready`, `search`, and TUI after explicit refresh; stale index never approves guarded writes |
| External document authoring | Required | A task or decision created/edited in an ordinary editor becomes discoverable and validated without manual SQLite access; malformed frontmatter remains visible as an invalid document and is excluded from guarded actions |
| Tasks and dependencies | Required | Ready set excludes blocked, completed, dependency-blocked, invalid, and actively claimed tasks; reference cycles and missing links fail validation |
| Decisions | Required | Task navigation reaches explicit decisions; superseded decisions resolve to current guidance without changing historical IDs |
| Open questions | Basic support recommended | Create/list/resolve works; resolution creates/links one decision; release cut UI is not required |
| Guarded claims | Required | In a synchronized two-process race, exactly one claim succeeds for the same task; independent tasks can be claimed; different worktrees share the coordinator; different clones do not claim shared guarantees |
| Multi-clone PR collaboration | Required | Five independent clones each coordinate at least two local agent worktrees separately; the external tracker assigns cross-clone work by canonical task ID; the required PR check validates the candidate merge tree without local XDG state; independent valid PRs pass, while combined duplicate IDs, invalid schemas, broken references, dependency cycles, or static lifecycle errors block merge with actionable diagnostics |
| PR conflict handling | Required | Concurrent edits to one document are resolved through Git and human review; validation reruns against the resolved candidate tree and never auto-selects or overwrites a version |
| Revision conflict | Required | If two worktrees hold different task digests, the stale claim/completion fails with a diagnostic naming both worktree and digest |
| Coordinator loss | Required | Deleting/corrupting coordinator DB while retaining its identity marker blocks claims until explicit recovery; the index database can be deleted/rebuilt without losing docs |
| Interrupted execution | Required | After the claimed agent stops, a fresh agent sees an unverified lease, checks liveness or receives explicit takeover acknowledgement, and resumes from task/context documents; heartbeat expiry alone never grants the claim |
| Repository portability | Required | A clean clone recovers all tracked workspace documents, links, and decisions without the original XDG database; missing durable files produce diagnostics rather than a successful empty workspace |
| Failure classification | Required | Fixtures distinguish `invalid_document`, `index_stale`, and `coordination_unavailable`; each produces a distinct stable code and remediation |
| TUI | Required | Search, task/decision navigation, lifecycle operations, validation diagnostics, and Markdown rendering work at the repository’s declared terminal sizes; no separate domain semantics exist |
| Fresh-agent handover | Required | A scripted walk test from an empty conversation discovers assigned task, reads only linked context, writes result, and passes validation |
| Migration | Required | Per-type count equation holds; all relationships resolve; every payload hash matches; dry run changes no files/DB; interrupted and repeated apply do not overwrite modified targets |
| Git behavior | Required | `git status` shows eligible docs; ignored/private fixtures remain untracked; no `git add`, commit, or push occurs |
| Optional web, full MCP parity, release cut workflow | Deferred by default | No preview blocker unless Phase 0 adoption evidence changes disposition |

The default supported build matrix should retain the currently documented Linux, macOS, and Windows targets until a concrete filesystem/locking limitation is demonstrated. The first preview targets local filesystems with atomic same-directory rename and local SQLite locking; network filesystem and cross-user coordination claims are out of scope. TUI golden and lifecycle tests should retain the existing project terminal-size/color discipline.

### Human workflow parity

| Classic workflow | New Dyad preview support | Parity boundary |
|---|---|---|
| Select project and inspect profile | Discover one repository workspace; browse tracked profile/context | Per-workspace required; cross-project Global Glance deferred |
| Use Glance queues to choose work | TUI readiness and blocked/active queues from current documents and derived index | Required; ranking must not treat stale index or active claim as ready |
| Browse Docket task tree and inspect/edit task | TUI task tree/detail with rendered Markdown; edit documents natively; guarded lifecycle commands | Required; field editors do not need one-to-one Classic controls |
| Read linked decisions, questions, attachments | Navigate task references to decisions; basic question browsing/resolution; open ordinary linked artifacts | Decisions required; question authoring/resolution recommended; rich attachment revision UI deferred |
| Find across ledger | Per-workspace full-text search across valid docs and promoted text artifacts | Required; global multi-project search deferred |
| Coordinate claims and task completion | CLI/TUI guarded ownership, readiness, review, completion, and recovery diagnostics | Required; advisory Classic claim fields do not migrate as active claims |
| Use releases and guarded cut | Browse imported release documents; no cut UI required in preview | Record preservation required; operational parity deferred |
| Operate via MCP or optional web UI | Filesystem plus shell/CLI as primary; MCP optional; web deferred | Workflow access matters; API parity does not |
| Recover an agent handoff | Task/context documents plus fresh-agent traversal test | Required without planner conversation or Classic DB |

## 11. Architectural decisions

The user's product-level authority boundary is accepted as [DEC-104](dyad://decision/DEC-104): repository documents are the durable authority for new Dyad; legacy Classic data remains available during the staged rewrite. DEC-4 and DEC-71 continue to describe the old XDG-backed implementation, not the new product contract.

These implementation-level decisions were accepted at the Phase 0 review:

| Proposed ADR | Recommendation | Alternatives/tradeoff needing review |
|---|---|---|
| DEC-105 — Document and repository identity | Immutable IDs; separate portable project, local clone, and worktree identities; claims bind to task revision | Sequential and path IDs are unstable; copied or moved `.git` metadata needs explicit local handling |
| DEC-106 — Guarded writes and lease recovery | Operation journal, atomic replacement, digest reconciliation, fail-closed coordinator loss | No cross-store atomicity claim; lease expiry alone does not prove work stopped |
| DEC-107 — Artifact privacy | Ignored quarantine and explicit promotion before Git tracking | Automatic promotion risks publishing private evidence |
| DEC-108 — Preview boundary | Required workspace/task/decision/validation/TUI/migration workflows; defer web, release cut, Global Glance, rich attachment UI, and full MCP parity by default | Broad parity delays preview; narrower scope risks daily-use replacement |
| DEC-109 — Lifecycle transitions and readiness | Keep the six Classic statuses as a starting point; compute `ready`; guard coordination-sensitive transitions | Direct edits remain possible; DEC-117 resolves review as an optional workflow state |
| DEC-110 — Artifact privacy and large-file promotion | Quarantine by default; require explicit promotion; oversized files remain quarantined until a size/storage policy is approved | Portability of very large binaries depends on Git LFS/external-storage policy |
| DEC-111 — Coordinator bootstrap and recovery | Missing state never becomes an empty claim set automatically; require explicit first-use/recovery confirmation | Total loss of all local markers cannot be distinguished from a new clone by software alone |
| DEC-112 — Local coordination identity binding | Bind a random coordinator ID to one Git common directory; reject copied IDs and require explicit relocation rebind | Path is only a local consistency check; repository moves require operator recovery |
| DEC-113 — Canonical identifier format | Use UUIDv7 for workspace and document identity; resolve relationships by the canonical UUID | Human aliases are display-only; duplicate IDs require explicit repair |
| DEC-116 — Interactive bootstrap and recovery acknowledgement | Prompt when interactive; require `--confirm-no-prior-workers` for non-interactive use after total state loss | Software cannot prove that all prior workers stopped when all coordinator evidence is missing |
| DEC-117 — Guarded direct completion | Allow `in_progress` → `done` when current validation, lease/digest, dependency, and acceptance-criteria checks pass; keep `awaiting_review` optional | Repositories choose whether their own workflow uses a review state |
| DEC-118 — Hybrid multi-clone collaboration | The issue/PR tracker assigns work across clones; Dyad coordinates local swarms; required PR validation gates the merged document tree | No shared service or cross-clone claims; duplicate assignment prevention depends on following the tracker workflow |

DEC-105 through DEC-113 and DEC-115 through DEC-118 are accepted for the new Dyad. DEC-112 refines the local-identity mechanism in DEC-105; DEC-113 fixes the canonical UUID format. DEC-116 resolves the total-state-loss prompt; DEC-117 makes review optional before guarded completion. DEC-118 defines the hybrid collaboration model for independent clones. DEC-115 supersedes DEC-114's initial branch framing: `main` is the new-Dyad line, `classic` is the preserved baseline, and the Phase 1 handoff uses `experimental/dyad`. DEC-4 (ledger as agent-context authority) and DEC-71 (XDG ledger plus derived mirror) describe the old implementation and are not the new product's authority model. DEC-99’s repository-canonical-document rule remains compatible. DEC-103’s optional web implementation is deferred in the new preview.

## 12. Documentation transition

The transition is explicit in `AGENTS.md`, `docs/specification.md`, and `docs/architecture.md`: those retain the legacy Classic contract for reference. `docs/new-dyad.md` is the approved product specification for the `main` development line; [`architecture-new-dyad.md`](architecture-new-dyad.md) is its accepted target architecture; this assessment supplies the original evidence, dispositions, migration coverage, acceptance scenarios, and review decisions. The branch and phase descriptions in this assessment are historical notes from its inspection snapshot. The `classic` branch preserves the old implementation. The transitional `dyad` binary does not implement the `.dyad/` protocol.

The target paths are established: `docs/new-dyad.md` and `docs/architecture-new-dyad.md` govern new-Dyad work on `main`; `docs/specification.md` and `docs/architecture.md` preserve the Classic contract on `classic`. `AGENTS.md` states this boundary. Classic's existing binary and XDG data remain usable during the rewrite; Phase 1 does not replace the install path.

## 13. Phased backlog after Phase 0

The following status labels record this report's historical backlog snapshot; see the current product and release-readiness documents for present status.

1. **Phase 1 — Protocol (implementation complete 2026-12-06; awaiting integration at the time):** freeze schemas, identity, taxonomy, ignore policy, and path/encoding rules; implement read/validate/init only. Fixtures, preservation cases, repository-wide checks, and clean-clone validation pass.
2. **Phase 2 — Index/recovery (implementation complete 2026-12-06; awaiting integration at the time):** use a disposable per-worktree XDG SQLite index with digest-keyed parse reuse, FTS5 search, typed relationships, current-checkout reconciliation, stale-index reporting, and missing/corrupt database recovery. External edit, rename, delete, invalid-source, promoted/local artifact, per-worktree isolation, and recovery tests pass. Change detection scans and hashes source files on each index operation; watchers are deferred.
3. **Phase 3 — Coordination (implementation complete 2026-12-07; awaiting integration at the time):** local coordinator and worktree identities, fail-closed bootstrap/recovery, digest-bound leases, readiness, journaled guarded writes, direct guarded completion and reopen, and CLI operations. Real SQLite, separate-process claim races, linked-worktree sharing, copied-clone isolation, digest conflicts, and interrupted-write recovery tests pass. Claims are local to one clone and shared only by its linked worktrees.
4. **Phase 4 — Human experience (implementation complete 2026-12-07; awaiting integration at the time):** `dyad-preview tui` opens workspace Glance then the task Docket over the same domain services; the Docket presents foldable parent/child task branches. Task/decision navigation, Markdown rendering, current-workspace search, diagnostics, digest-aware edit acceptance, and essential guarded lifecycle actions are covered. Exit: 60x12, 80x24, and wide terminal goldens and the single-agent workflow pass.
5. **Phase 5 — Adoption/migration (in progress at the time):** bounded context resolution, onboarding conventions, read-only Classic source adapter, dry-run and guarded one-way apply, and complete source-family coverage reports. A read-only dogfood run covered all eight registered projects and classified every source table. Three projects contain tasks with no acceptance criteria; five contain tasks marked done whose criteria are missing or not all satisfied, with overlap. DEC-120 preserves every task and status and blocks apply until humans repair invalid Classic source records and rerun the dry run. No real project was applied.
6. **Phase 6 — Preview preparation:** public protocol docs, install/update path that coexists with Classic, platform matrix, supply-chain verification, and user-facing migration guide. Exit: all preview acceptance scenarios pass and architecture review explicitly authorizes release work.

At the report's inspection snapshot, Phases 1–4 were implemented on `experimental/dyad` but not integrated into `main`, and Phase 5 migration work was underway. Phase 1 added the document protocol and workspace validation, Phase 2 added the disposable metadata index and search, Phase 3 added local coordination, and Phase 4 added the workspace TUI. Applying migration to real project workspaces, replacing the Classic install, and product cutover were outside that snapshot's scope.

## 14. Human review decisions

The following choices remain explicit follow-ups for the phase where they affect implementation:

1. Set a large-binary promotion limit and decide whether Git LFS or external artifact references are in scope before Classic attachment migration.
2. Confirm the supported filesystem/platform matrix if testing reveals a concrete atomic-rename or locking limitation; Phase 0's default remains Linux/macOS/Windows local filesystems.

The large-file limit/storage mechanism remains a follow-up for migration. The two Phase 3 choices are resolved by DEC-116 and DEC-117.

## 15. Charter review findings

The initial target charter in [`new-dyad.md`](new-dyad.md) is a strong product direction, but it was not sufficient by itself to authorize an implementation contract. These gaps are now addressed by this assessment and the proposed architecture document; the remaining choices are listed above.

| Charter gap or inconsistency | Why it matters | Phase 0 treatment |
|---|---|---|
| Original illustrative layout had separate `decisions/` and `adrs/` folders; task sample linked both | Implied two concepts and split discovery/history despite Classic already storing decisions as ADRs | Corrected in the target spec to one decision document type with ADR-style sections and one directory |
| Original sample used sequential `TASK-n` identity and persisted `ready` status | Independent branch creation can collide; readiness is derived from status, dependencies, validity, and claims | Corrected to an immutable random ID example; `ready` is a computed queue result |
| Project documents are Git-native, but privacy and tracking rules were not explicit | Attachment or execution evidence could expose secrets or private work if promoted blindly | Conservative ignore policy, ignored quarantine, explicit promotion, and an open large-binary policy |
| Worktree awareness did not establish portable project vs local clone vs worktree identity | Same project clones must not imply a shared live claim domain | Separate identities; only linked worktrees share same-machine coordinator state |
| Shared claims were not bound to a task document revision | Divergent task copies could acquire or complete work against incompatible contracts | Claims bind to canonical task ID, worktree, agent session, and exact digest |
| Filesystem/SQLite consistency listed topics but not caller-visible outcomes for required failures | “Reconstructable” alone does not prevent duplicate claims after operational-state loss | Failure/recovery table with journal proposal and fail-closed ownership semantics |
| Classic migration named tasks/decisions/attachments but not a complete source-family coverage equation | Unsupported rows could disappear while appearing successful | Source snapshot, one-way mappings, explicit exclusions, count balance, dry-run/resume behavior |
| Preview success criteria used phrases such as “works reliably” and “without material regression” | They cannot be independently evaluated | Measurable tests and human workflow parity table |
| Product and architecture docs did not distinguish the running Classic contract from the target | A documentation switch could be mistaken for a runtime switch | Classic docs remain current; target specification and architecture drafts are explicit and Phase 0 only |

Reference boundary: [MCPFS](https://github.com/openai/mcpfs) is a read-only filesystem projection and developer demonstration relevant to filesystem-native interaction, not evidence for a writable Git-backed coordination architecture. [ICM Architect](https://github.com/RinDig/icm-architect) informs progressive, scoped context and validation, while Dyad retains explicit dependency graphs, guarded lifecycle operations, stable identities, and local worktree coordination rather than adopting ICM wholesale.

