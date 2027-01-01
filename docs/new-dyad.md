# DYAD — The Grand Rewrite

> **Approved target product specification.** The Phase 0 architecture review approved this contract and authorized Phase 1 on 2026-12-06. `main` is the new-Dyad line; `classic` preserves the pre-rewrite implementation and history. Phases 1–5 and the runtime cutover are applied in this main change. `cmd/dyad` builds the new product as `dyad`; the Classic runtime remains on `classic`, while `main` retains its source packages only for the explicit migration importer. The source installer builds the current checkout and installs it to `~/.local/bin/dyad`, replacing any existing binary. Classic XDG data remains unchanged. The first public build is `v1.0.0-preview.1`; stable `v1.0.0` is reserved until the preview is ready for a stable compatibility promise (DEC-121–DEC-124). See `docs/phase0-assessment.md` for the historical investigation and `docs/architecture-new-dyad.md` for the accepted target architecture.

## 1. Mission

We are undertaking a fundamental architectural rework of Dyad before its first public release.

The existing implementation is stable, functional, and actively used by its creator. However, its database-centric, tool-first architecture no longer represents the desired long-term product direction.

The existing implementation shall henceforth be known internally as **Dyad Classic**.

The new implementation shall simply be called **Dyad**.

This is not Dyad 2.0 from a public versioning perspective. Dyad has not been publicly released, and the new implementation will become its first official public release.

**Product philosophy: Coordinate work, not agents.**

Dyad shall become a repository-native coordination system for human and AI software engineers, built around structured, interpretable, and persistent project context.

---

## 2. Architectural References

Investigate and draw inspiration from:

- ICM Architect: [https://github.com/RinDig/icm-architect](https://github.com/RinDig/icm-architect)
- OpenAI MCPFS: [https://github.com/openai/mcpfs](https://github.com/openai/mcpfs)

ICM (Interpretable Context Methodology) is the primary methodological inspiration, particularly its approach to:

- Progressive context disclosure.
- Hierarchical context discovery.
- Scoped instructions and responsibilities.
- Persistent intermediate artifacts.
- Explicit execution contracts.
- Validation gates.
- Filesystem-based context handover.
- Fresh-agent context recovery.

MCPFS represents the broader movement toward filesystem-native agent interaction.

Neither project should be treated as a mandatory runtime dependency or adopted verbatim. Investigate their principles and determine which are applicable to Dyad's software engineering use cases.

Dyad must remain opinionated about engineering coordination rather than becoming a general-purpose agent workspace generator.

---

## 3. Naming and Preservation of Dyad Classic

Before performing destructive architectural changes:

- Inspect the existing repository, architecture, working tree, and implementation.
- Establish a recoverable preservation strategy for the current implementation.
- Designate the preserved implementation as Dyad Classic.
- Preserve existing user data and working projects.
- Ensure Dyad Classic remains usable while the new Dyad is developed.
- Identify reusable components, domain knowledge, tests, and TUI infrastructure.

Do not assume that a ground-up rewrite is necessarily superior to an incremental architectural replacement. Determine the appropriate implementation strategy after examining the codebase.

Do not maintain two public product lines.

Dyad Classic is an internal legacy implementation and a functional reference, not a separate product requiring ongoing feature development.

---

## 4. Non-Negotiable Architectural Principles

### Filesystem-first

Durable coordination records must reside in repository-tracked files. The `.dyad/` directory is their default workspace. Existing product specifications and source documentation may remain in the repository's canonical `docs/` paths and be referenced from `.dyad/`; they must not be duplicated merely to fit a directory convention.

Tasks, decisions (using an ADR-style structure where appropriate), specifications, implementation findings, handoffs, and other persistent coordination documents must not exist exclusively inside a database.

### Repository ownership

Dyad manages project knowledge but does not own it.

Uninstalling Dyad must not make project knowledge inaccessible.

Cloning a repository containing its `.dyad/` directory must provide access to its version-controlled coordination documents without requiring a database export.

### Human-readable by default

Persistent coordination documents shall primarily use Markdown with formally defined, versioned frontmatter.

Humans and agents must be able to read and author documents using ordinary text editors and filesystem operations.

### Reconstructability

Derived project metadata must be reconstructable from repository documents.

Losing the SQLite metadata database must not result in losing durable project knowledge.

Transient operational state may be lost and must have an explicit recovery strategy.

### Agent independence

Dyad must not depend on a particular:

- LLM provider.
- Agent framework.
- Coding agent.
- Agent harness.
- Orchestration framework.
- Model-specific integration.

Any sufficiently capable agent with filesystem and shell access should be able to participate.

### Progressive context disclosure

Agents should discover and consume only the context necessary for their current responsibilities.

Do not require agents to load the entire project history, all tasks, all decisions, or a large coordination-specific tool catalog.

### Git-native

Git is a fundamental architectural consideration, not an afterthought.

Project knowledge should travel alongside the source code it describes.

### Complexity proportionality

A simple task should require minimal structure.

A complex architectural initiative may require specifications, decisions, dependencies, research, and review artifacts.

Do not impose enterprise project management ceremony on small engineering tasks.

---

## 5. Repository-Native Workspace

The `.dyad/` directory becomes the durable coordination workspace of each repository.

The following is the proposed initial structure; `architecture-new-dyad.md` defines its Phase 0 review semantics. Create optional directories only when they hold real project content.

```
repository/
├── AGENTS.md
├── .dyad/
│   ├── manifest.yaml
│   ├── CONTEXT.md
│   ├── config.toml                # shared non-secret settings only
│   ├── .gitignore
│   ├── tasks/
│   │   ├── CONTEXT.md
│   │   └── <document-id>.md
│   ├── decisions/
│   │   └── <document-id>.md
│   ├── questions/
│   ├── releases/
│   ├── archive/                   # sealed terminal-task packs + manifest (protocol v2, DEC-132)
│   ├── artifacts/                 # only promoted collaboration-safe files
│   └── local/                     # ignored local state and quarantine
└── src/
```

Investigate the appropriate workspace taxonomy using both ICM principles and the existing Dyad domain model.

The initial workspace must remain minimal. Additional directories should be introduced only when needed.

Directory-local context documents should explain:

- The directory's purpose.
- Its document conventions.
- Relevant responsibilities.
- How to discover additional context.
- Applicable validation requirements.

Avoid unnecessarily duplicating information across context documents.

Avoid moving documents between directories merely because their lifecycle status changes.

Document paths and identities should remain stable.

---

## 6. Markdown as a Coordination Protocol

Markdown is not merely a presentation or serialization format. It is Dyad's persistent coordination protocol.

Each managed document type must have a formally defined frontmatter schema.

An illustrative task document:

```
---
schema: dyad/task@1
id: 0190a219-7c00-7000-8000-000000000014
title: Implement optimistic timeout handling
status: unassigned
depends_on:
  - 0190a219-7c00-7000-8000-000000000012
references:
  - 0190a219-7c00-7000-8000-000000000010
---

## Objective

Implement the established timeout semantics.

## Constraints

Respect the referenced architectural decisions.

## Acceptance Criteria

- [ ] Timeout preserves optimistic state.
- [ ] Authoritative confirmation reconciles state.

## Implementation Notes

## Result
```

Determine the final schemas based on actual coordination requirements.

Requirements include:

- Explicit schema versioning.
- Stable document identity.
- Typed relationships between documents.
- Machine-readable lifecycle information.
- Human-readable document bodies.
- Deterministic parsing and serialization.
- Preservation of unrelated document content during updates.
- Explicit schema migration support.
- Meaningful validation diagnostics.

Avoid creating excessively large frontmatter schemas or duplicating information between frontmatter and Markdown bodies.

Schema design must account for concurrent document creation and Git branches, including potential identifier collisions.

The document protocol should eventually be publicly documented so third-party tools can interact with Dyad workspaces without depending on Dyad internals.

---

## 7. SQLite as Metadata Infrastructure

SQLite shall no longer be the primary storage system for durable project knowledge.

Its responsibilities should be divided into two categories.

### Derived metadata

Examples:

- Document indexes.
- Full-text search.
- File fingerprints.
- Parsed frontmatter indexes.
- Dependency graphs.
- Relationship indexes.
- Validation results.
- Repository discovery metadata.

This category must be reconstructable.

### Operational metadata

Examples:

- Active agent sessions.
- Task ownership leases.
- Heartbeats.
- Temporary coordination state.
- Runtime synchronization metadata.
- Local application preferences.

This category may be authoritative for runtime operations, but must not become the exclusive storage location of permanent engineering knowledge.

Establish explicit consistency and recovery semantics between the filesystem and SQLite.

Investigate:

- Filesystem watching.
- Incremental indexing.
- External document modifications.
- Deleted and renamed documents.
- Stale indexes.
- Interrupted writes.
- Database reconstruction.
- Git checkout and branch switching.
- Concurrent access by multiple Dyad processes.

Avoid unnecessary dual-write architectures.

The filesystem owns durable documents. SQLite indexes documents and coordinates transient operations.

---

## 8. Native Agent Interaction

The primary agent-facing interface shall be the filesystem.

Agents should be able to:

- Discover their assignment.
- Read task contracts.
- Discover relevant decisions.
- Create specifications.
- Author decisions with ADR-style sections when recording architectural tradeoffs.
- Record implementation findings.
- Persist handoff context.
- Inspect dependencies.
- Resume interrupted work.

These operations should primarily use ordinary filesystem capabilities.

Dyad should expose commands or specialized tools only where they provide meaningful value beyond native file manipulation.

Examples include:

```
dyad init
dyad validate
dyad validate TASK-014
dyad context TASK-014
dyad search "timeout"
dyad ready
dyad task claim TASK-014
dyad task complete TASK-014
dyad doctor
dyad tui
```

These commands are conceptual examples. Determine the final CLI surface after examining the existing implementation.

Do not unnecessarily replace ordinary filesystem operations with specialized APIs.

MCP integration may remain available as an optional compatibility layer, particularly for agents without unrestricted shell access.

Do not make MCP the architectural foundation of the new Dyad.

### Dyad Agent Skill

The `dyad` Agent Skill complements the CLI with six semantic commands:
`init`, `explore`, `plan`, `decide`, `refine`, and `execute`. It interprets
human intent, discovers relevant context, and guides authorship of durable
Dyad documents. `execute` runs the task loop around an implementation
change — find-or-create and claim the covering task before editing, record
progress and verified criteria in it, then validate and complete it — so
plain fixes and wording changes enter the loop without plan mode. It does
not replace deterministic CLI operations or create a separate document
protocol or task lifecycle.

`plan` can convert selected existing Markdown plans into canonical Dyad
records. Conversion preserves source files and provenance, reconciles against
existing records, validates the result, and reports omissions and conflicts.
Classic ledger migration remains the explicit `dyad migrate classic` CLI
workflow; invoking the skill does not authorize or start it.

The skill carries an offline generated copy of the canonical
[`protocol/v1.md`](protocol/v1.md). Generation is checked byte-for-byte
against that source, and the Dyad binary remains responsible for validation.
The copy is a distribution mechanism, not an independent schema authority.
When upgrading from `dyad-planning` and `dyad-migration`, setup preserves and
reports modified or unowned files, and handles setup-owned unchanged content
through a reviewed upgrade plan.

New task and decision documents can be created deterministically with
`dyad prepare task|decision` (MCP `prepare_task`, `prepare_decision`)
instead of hand-authored frontmatter: identities and timestamps are
generated, references (parent, dependencies, decision links, release) and
path scopes are validated before writing, and the file is allocated without
clobbering an existing document. A prepared task starts `unassigned` with
every acceptance criterion unsatisfied; a prepared decision starts
`proposed` unless a human has explicitly agreed, in which case `accepted`
records that agreement. Similar existing task titles are reported at
creation. Direct Markdown authoring remains a supported open operation for
content and titles, and the protocol copy in the skill remains the fallback
when no binary is available.

Lifecycle metadata is tool-owned. Guarded tools change task status and
criterion satisfaction (`dyad task transition|cancel|complete|reopen|
verify-criterion|set-scopes`), decision status and supersession (`dyad decision
accept|reject|supersede`), release cuts (`dyad release cut`), and question
resolution (`dyad question resolve`). They generate `updated_at` and event
timestamps from the service clock and validate the resulting document.
`updated_at` means the last lifecycle or tool mutation, not every raw content
edit; Git carries content history. Agents and humans edit titles, bodies, and
prose directly, and validation rejects statuses whose required event timestamp
or lifecycle link is missing. Task `path_scopes` are planned at prepare/claim
time — preferring directory or glob scopes that include planned tests — and
changed after claim only through the guarded scope update, which validates the
paths and rebinds the lease digest instead of leaving an edited frontmatter
digest conflict.

Open questions are tracked as first-class documents under
`.dyad/questions/`. The CLI (`dyad question raise|list|show|resolve|
check-release`) and the MCP tools (`raise_open_question`,
`list_open_questions`, `get_open_question`, `resolve_open_question`,
`check_release_questions`) file, surface, and resolve them without
hand-authored frontmatter: identities and timestamps are generated,
anchors (task, release, path scopes) and priorities are validated, exact
duplicates of open questions are rejected naming the existing question, and
near-duplicates are reported. Resolving records a linked decision document
(proposed unless a human explicitly accepts it) and stamps the question's
resolution reference. Questions anchored to a task or release surface
automatically through context resolution, and a release check fails on
anchored open critical questions unless an override is recorded on the
release document. Agent instructions require filing consequential ambiguity
quietly during any workflow and describing every filed question in full in
the session report — verbatim text, priority, anchor, what it blocks, and
options or a recommendation — never only that questions were recorded, and
inviting in-session resolution before the session ends.

Structural checks and model-dependent behavioral evaluations are distinct.
Passing structural checks or generating valid Markdown does not by itself
demonstrate command quality, successful dogfooding, or release readiness.

---

## 9. Context Architecture and Handover

Adopt ICM-inspired progressive context discovery.

Conceptually:

```
Repository instructions
    ↓
Dyad workspace context
    ↓
Directory-scoped context
    ↓
Task-specific contract
    ↓
Explicitly referenced knowledge
    ↓
Execution artifacts
```

A task should contain sufficient information for an agent to discover:

- What must be accomplished.
- Why it must be accomplished.
- Applicable constraints.
- Relevant decisions.
- Dependencies.
- Expected deliverables.
- Acceptance criteria.
- Existing implementation progress.

Planner–executor handover must not require transferring the planner's entire conversation history.

A planner should be able to persist its reasoning, decisions, and assignments into the workspace. An executor should be able to consume the relevant subset independently.

Dyad should eventually support deterministic context resolution based on document relationships.

However, do not automatically concatenate every transitively referenced document into an enormous context bundle.

Context discovery and context injection are distinct responsibilities.

The agent should retain control over progressive reading.

Avoid requiring an LLM to maintain indexes, resolve deterministic relationships, or perform schema validation.

---

## 10. Coordination and Concurrency

Dyad must support multiple execution arrangements without requiring different workspace protocols:

- A single agent performing sequential work.
- A human coordinating one or more agents.
- Planner–executor workflows.
- Parallel agents performing independent tasks.
- Human-only engineering coordination.

The number of participating agents should be irrelevant to the persistent document model.

Retain meaningful coordination guarantees where necessary.

Investigate:

- Atomic task claiming.
- Ownership leases.
- Lease expiration and recovery.
- Dependency-aware task readiness.
- Concurrent document modifications.
- Optimistic concurrency control.
- Lifecycle transition validation.
- Interrupted execution recovery.
- Conflicting assignments.

Lease operation must stay usable by autonomous agents without weakening those guarantees: same-worktree callers resolve their stored lease without token plumbing, session identity persists per worktree, an owner reclaiming its own worktree's lease does not wait for expiry, and an explicit accept-revision attestation rebinds a lease after the owner edits its task (including flipping acceptance criteria) — all journaled, with foreign takeover still requiring expiry or acknowledged transfer.

A critical distinction must be maintained between open and guarded operations.

Open operations allow agents and humans to directly edit Markdown documents.

Guarded operations use Dyad's coordination mechanisms when transactional guarantees are required.

Direct filesystem modifications can bypass guarded operations. Dyad must detect inconsistencies where possible and report them transparently.

Do not claim stronger consistency guarantees than the implementation can actually provide.

---

## 11. Git and Worktree Awareness

The supported organization model is hybrid: Git carries durable Dyad documents across branches and clones; the organization's existing issue/PR tracker assigns work across independent developer clones; Dyad's local coordinator manages agent claims only among linked worktrees in one clone. The tracker should reference the canonical Dyad task ID so an assignment maps unambiguously to its repository document. Dyad does not need a provider-specific tracker integration to enforce this boundary.

The tracker is authoritative for cross-clone assignment. The task document remains authoritative for its objective, dependencies, acceptance criteria, and durable lifecycle history. A local Dyad claim coordinates agents inside one local clone and does not represent an organization-wide assignment. Separate clones have independent coordinators, even when their manifest contains the same workspace ID. GitHub, another PR host, or another issue tracker may provide the shared assignment workflow; Git itself does not.

Repositories using this model require a CI status check that runs `dyad validate` on the candidate merged tree for every pull request and merge-queue candidate. The check validates the complete workspace, including schema, canonical ID uniqueness, references, dependency cycles, and static lifecycle consistency. It must not depend on a contributor's XDG database or local coordinator state. This gate detects invalid combined document state; it does not detect duplicate work or synchronize claims across clones.

When separate PRs edit the same document, ordinary Git conflict resolution and human review decide the content. The required validation check runs again on the resolved candidate merge result. Branch changes and checkouts refresh each local index from the current tracked documents; they do not import another clone's operational state. Native distributed or cross-machine claims remain outside the initial product scope.

---

## 12. Validation as a First-Class Capability

Validation is a flagship feature of Dyad.

It must extend beyond checking whether YAML frontmatter is syntactically valid.

Consider the following validation categories:

- Syntax validation.
- Schema validation.
- Workspace structure validation.
- Document identity uniqueness.
- Referential integrity.
- Dependency cycle detection.
- Lifecycle consistency.
- Decision supersession consistency.
- Missing required artifacts.
- Workflow prerequisite verification.
- Invalid or stale context references.

Agents should not have to remember to validate. When validation hooks are installed (explicit `dyad setup` opt-in, default off), the harness delivers findings while edits are still in context: an advisory per-document parse check after each managed-document edit, then the same full validation at turn end when managed documents changed, blocking the turn at most once per distinct diagnostic set. Shell-mediated edits are detected at turn end via `git status`, since file-edit hooks cannot see them. When hooks are not wired — unsupported harness, hooks declined, or no binary — instructions and the skill fall back to running `dyad validate` explicitly. Hook session state is ephemeral dedup bookkeeping in the user state directory, never a validation verdict cache, and hooks never replace the CI gate below, which remains authoritative because hooks never run in CI.

Validation must be suitable for both human and agent consumption.

Provide:

- Human-readable terminal diagnostics.
- Machine-readable diagnostics.
- File and field locations.
- Stable error codes.
- Meaningful remediation guidance.
- Appropriate process exit codes.

Validation should be callable independently and suitable for CI integration.

Automatic fixes must be conservative and must not silently make substantive engineering decisions or discard user-authored content.

Distinguish objective structural validation from subjective judgments about document quality or implementation correctness.

---

## 13. Dyad TUI

The TUI remains a first-class product experience.

The architectural rewrite must not reduce Dyad to a collection of CLI utilities.

The TUI is the human-facing interface for understanding and coordinating engineering work.

It should eventually provide:

- Repository and workspace discovery.
- Task browsing and lifecycle management.
- Rendered Markdown.
- Decision browsing, including ADR-style records.
- Full-text search.
- Dependency visualization.
- Document relationship navigation.
- Validation diagnostics.
- Agent activity and ownership information.
- Cross-repository visibility.
- Live updates when documents change externally.

Inspect the existing Dyad Classic TUI and preserve valuable interaction patterns and visual identity.

Do not rebuild working UI infrastructure without justification.

The TUI, CLI, and optional MCP interface operate over the same underlying domain logic.

The optional `dyad mcp` stdio server provides typed tools with structured
inputs and successful results covering the full execute loop:
`prepare_task`, `prepare_decision`, `validate_workspace` (which also reports
the disposable index generation and freshness), `resolve_context`,
`search_tasks`, `list_ready_tasks`, `index_status`, `claim_task`,
`heartbeat_task`, `transition_task`, `accept_revision_task`, `release_task`,
`cancel_task`, `verify_task_criterion`, `update_task_scopes`, `complete_task`,
`reopen_task`, `accept_decision`, `reject_decision`, `supersede_decision`,
`cut_release`, `archive_tasks`, `unarchive_task`, and the typed question
tools. Every tool —
including the legacy
`workspace` and `coordination` command gateways kept for remaining CLI
operations and existing clients — carries an output schema. The server also
exposes `dyad://workspace`, `dyad://ready`, `dyad://questions/open`, and
`dyad://tasks/{id}` resources with `resources/subscribe`: a `.dyad/**`
digest watcher emits debounced `notifications/resources/updated` so a
subscribed client learns of edits by other agents without re-calling. The
`dyad plan`, `dyad execute`, and `dyad decide` MCP prompts carry the skill
playbooks. Titles, progress, and prose stay filesystem-authored (DEC
deferring a typed `update_task`); lifecycle metadata and criterion
satisfaction use the typed tools, and validation plus digest-guarded lifecycle
operations protect them. All surfaces use the same lease and explicit
confirmation requirements as the CLI. The server does not access the
Classic ledger; clients configure it separately from a Classic server.

Do not implement separate coordination semantics for each interface.

The TUI must not become an independent source of truth.

### Dyad GUI companion

`dyad-gui` is a MyGo native desktop companion to the TUI: a separate binary
over the same domain services and the same `.dyad/` documents, never a
second source of truth. Its primary job is next-action triage: it opens on
one ranked inbox stream — stale claims, blocked work, critical questions,
ready tasks, then in-flight work — where every row carries its state stamp,
the evidence for that stamp, and the one guarded action that resolves it.
Filtered views (Ready, In flight, Blocked, All tasks, Decisions, Questions,
Releases, Diagnostics, Search) and record detail carry the same capability
scope as TUI v1 in GUI-native form: rendered Markdown, workspace search,
guarded lifecycle actions with confirmation, workspace initialization, and
coordinator bootstrap/recovery. It borrows the TUI's state language (amber
focus, teal in motion, coral held, always as words) without terminal chrome.
Release cutting, artifact promotion/opening, and cross-project aggregation
remain outside it, exactly as in the TUI.

---

## 14. Dyad Classic Migration

Existing Classic projects and historical coordination data remain valuable during the new product's public preview.

Investigate the current storage schema and determine how existing records can be exported into the new workspace protocol.

Consider a one-way migration or export mechanism that:

- Preserves existing task identities where practical.
- Preserves decisions, including ADR-style records.
- Preserves dependencies and relationships.
- Preserves meaningful timestamps and historical content.
- Reports unsupported or ambiguous records.
- Does not modify or destroy the original database.
- Supports validation of the generated workspace.

There is no requirement for indefinite backward compatibility or bidirectional synchronization with Dyad Classic.

Do not sacrifice the new architecture merely to reproduce every historical implementation detail.

---

## 15. Scope Boundaries

Dyad is not:

- An autonomous coding agent.
- An LLM inference platform.
- An agent hosting service.
- A mandatory multi-agent orchestration framework.
- A general-purpose project management platform.
- A proprietary knowledge database.
- A general-purpose ICM workspace generator.
- A virtual filesystem implementation.

Dyad coordinates engineering work and its associated context.

Do not introduce FUSE, mandatory background services, cloud infrastructure, vector databases, or embedded LLM dependencies without a demonstrated requirement.

Prefer native filesystem capabilities, deterministic computation, and straightforward local infrastructure.

---

## 16. Proposed Implementation Roadmap

The following phases represent intended architectural progression. Refine them after completing codebase discovery.

### Phase 0 — Investigation and preservation

- Audit Dyad Classic.
- Preserve the existing implementation and data.
- Identify reusable components.
- Investigate architectural references.
- Document migration risks.
- Establish architectural decisions for the new implementation.

### Phase 1 — Workspace protocol

- Freeze the v1 document taxonomy, schemas, identities, path rules, and ignore policy.
- Implement Git repository discovery and non-destructive workspace initialization.
- Implement read-only document parsing, discovery, and foundational validation.
- Establish progressive root and directory-local context conventions.
- Preserve source bytes; document writing and guarded lifecycle transitions remain later work.
- Exit when schema fixtures, validation scenarios, conflict-preservation cases, and a clean-clone walkthrough pass.

### Phase 2 — Metadata infrastructure

**Implemented and integrated into `main` on 2026-12-07.** `dyad search`, `dyad index status`, and `dyad index rebuild` use a disposable SQLite index at `$XDG_CACHE_HOME/dyad/new/index/<worktree-path-sha256>/index.sqlite` (or the platform user cache when `XDG_CACHE_HOME` is unset). The index is keyed by the canonical worktree path, stays outside the repository, and is separate from Classic's database.

Each search and status operation reads and hashes the current managed Markdown files and explicitly referenced artifacts. Exact digest matches reuse parsed-document cache entries; changed files are reparsed, changed rows and relationships are updated, and removed or renamed paths are reconciled. FTS5 indexes valid managed documents and explicitly promoted durable UTF-8 text artifacts. Local artifacts and binary files are excluded; an individual text artifact larger than 16 MiB is skipped with an index diagnostic. The current filesystem view remains authoritative, and a failed synchronization reports a stale index instead of returning old search hits as current.

The relationship index covers document parent, task dependency, decision, question, release, supersession, and artifact-reference edges. Missing or corrupt databases are reconstructed from the current workspace; orphaned SQLite sidecars are discarded when the main database is missing. `index rebuild` explicitly discards and reconstructs derived records. This phase does not add filesystem watchers: commands detect changes by scanning and hashing source files, so watcher delivery is not a correctness dependency.

The Phase 2 exit scenarios cover edits, renames, deletions, invalid external edits, per-worktree cache isolation, promoted versus local artifacts, and missing/corrupt index recovery. Phase 2 itself does not include coordination leases; these are covered by the Phase 3 contract below. The TUI is implemented in Phase 4; Classic migration and install replacement remain later phases.

### Phase 3 — Coordination foundation

Implemented and integrated into `main` on 2026-12-07. `internal/coordination` provides dependency-aware readiness, digest-bound task leases, guarded lifecycle transitions, stale-lease recovery, and operation-journal reconciliation. Its SQLite adapter keeps local coordination state under XDG state, while the repository's task documents remain authoritative. Linked worktrees share one local coordinator; separate clones receive independent local identities.

The CLI exposes `ready`, `coord init/status/recover`, and `task claim`, `heartbeat`, `accept-revision`, `release`, `transfer`, `transition`, `cancel`, `verify-criterion`, `set-scopes`, `complete`, `reopen`, and `recover`, plus guarded `decision accept|reject|supersede` and `release cut`. First bootstrap and coordinator recovery ask for confirmation in an interactive terminal. Non-interactive use must pass `--confirm-no-prior-workers`; stale task transfer or recovery uses `--confirm-owner-stopped`. If all local identity evidence is gone, software cannot verify whether a worker remains, so the operator confirmation is required before creating a new empty local claim set.

Guarded writes record the base and intended digests before atomically replacing task Markdown. Restart reconciliation finalizes a write when the intended digest is present, aborts it when the base digest remains, and blocks on any third digest. Heartbeat expiry never releases a task by itself. Completion may go directly from `in_progress` to `done` under DEC-117 when current validation passes, the task lease and digest match, dependencies are done, and every acceptance criterion is satisfied; `awaiting_review` is optional. Reopening a `done` or `cancelled` task requires its reviewed current digest and moves it back to `unassigned` through the same journal.

Real SQLite, separate-process, linked-worktree, clone-identity, conflict, and interrupted-write scenarios cover the coordination contract. Readiness and guarded operations scan current workspace files and do not treat the Phase 2 index as authoritative.

### Phase 4 — Human experience

Implemented and integrated into `main` on 2026-12-07. Run `dyad tui [--path PATH]` to open the new workspace-local terminal interface. Startup shows Glance first, followed by the task Docket. The Docket shows parent/child task relationships and folds branches with Space. The TUI renders task and decision Markdown, supports task and decision navigation, current-workspace search, validation and coordination diagnostics, and guarded ownership and lifecycle actions over the same Phase 1–3 services as the CLI. It also browses release records read-only (`3`: planned releases before cut ones, a planned release with unfinished work or an open critical linked question stamped `BLOCKED` with its blockers listed, and the passive cut/commit/tag facts in its case file) and lists each task's artifact references in the task case file with their visibility word (`DURABLE`/`LOCAL`) and caption. A blocked planned release also surfaces in the Glance ATTENTION rows, where Enter opens its case file; clean planned and cut releases never appear on Glance. Release cutting, artifact promotion, and artifact opening remain outside the TUI.

The interface can initialize a missing workspace without overwriting existing content; bootstrap or recover the local coordinator after explicit acknowledgement; claim, renew, release, review, block, cancel, complete, reopen, or recover a task; and accept an externally edited task revision only after explicit review. Refresh rereads the repository documents and synchronizes the disposable index. A changed task digest is called out against its lease, lifecycle actions wait for digest acceptance, and stale index results are not presented as current. Invalid documents, stale claims, coordinator failures, and index problems include remediation guidance. Reads leave source documents untouched.

Keyboard navigation, task actions, Markdown rendering, `NO_COLOR`, and the compact list/detail route are covered by screen goldens at 60×12, 80×24, and wide sizes, plus the single-agent integration workflow. The per-workspace Glance is in scope; cross-project Global Glance remains deferred. Classic migration is Phase 5 work; install replacement remains later.

### Phase 5 — Context and adoption

- Implement agent onboarding conventions.
- Establish progressive context discovery.
- Implement essential context resolution.
- Provide Dyad Classic export or migration.
- Dogfood the new architecture in real engineering projects.

The fresh-agent path starts with repository instructions and the root `.dyad/CONTEXT.md`. Once an assignment is known, use `dyad context resolve TASK_UUID` with any relevant `--for-path PATH` values, then read the returned task, applicable directory context, and directly linked records. The resolver returns bounded references and provenance; it does not concatenate document bodies or follow every transitive link. Validate the workspace and update the task handoff before stopping.

`dyad setup [PATH]` initializes the project workspace and local coordinator,
then offers agent instructions, the unified `dyad` Agent Skill, and MCP client
configuration for the new `dyad mcp` stdio server. The client catalog matches
Classic: OMP, OpenCode, Claude Code, Codex, Pi, Antigravity (`agy`), Cursor,
GitHub Copilot CLI, and Zed. Project scope is the default. Antigravity (`agy`)
and Zed are supported at user scope only by Dyad's Classic-compatible catalog.
[Antigravity documents a workspace config](https://antigravity.google/docs/mcp/)
too, but Dyad leaves that scope unsupported to preserve Classic's scope
behavior. Unsupported scopes are
labeled; detected supported clients are selected by default, while missing
clients remain listed and selectable. Run `dyad setup mcp [PATH] --agent ID`
to configure selected clients; without `--agent`, it selects detected clients.
First coordinator bootstrap asks for confirmation that no prior worker
remains; non-interactive setup must pass `--confirm-no-prior-workers` (or
`--yes --confirm-no-prior-workers` to accept the setup defaults as well).
`--dry-run` previews target paths and
actions without writing. The new server key is `dyad_workspace`, so Classic's
existing `dyad` server and unrelated entries can coexist. Existing JSON/JSONC
and TOML settings are merged while preserving unrelated entries, formatting,
comments, and file mode where the format allows it. A different existing
`dyad_workspace` entry is a conflict and setup leaves it unchanged. Project
targets reject symlinks and writes use guarded atomic replacement. OpenCode,
Claude Code, and user-scope Copilot CLI registration use their noninteractive
CLI command in an isolated temporary config directory and verify the resulting
entry before Dyad applies its guarded merge; if the CLI is missing, preview
reports the limitation and apply asks the user to install it or skip that
client. `setup update` also configures selected MCP clients using the same
conflict and preservation rules.

For agent files, project scope adds a managed section to `AGENTS.md` and
installs skills under `.agents/skills/`. Explicit user scope installs universal
user skills and configures Codex user `AGENTS.md`, honoring `CODEX_HOME`; it does
not configure instructions for other agent types. Both scopes prepare the
selected project workspace. `--dry-run` previews without writes; `--yes` accepts
detected-client defaults non-interactively. `setup skills`, `setup instructions`,
and `setup update` are focused CLI actions. Setup records content hashes in
`.dyad/setup.json` for project scope or `.agents/dyad/setup.json` under the user
home for user scope. Updates require unchanged managed content and preserve
surrounding user instructions; existing conflicts are reported rather than
overwritten. The setup manifest records which files Dyad created or appended
and the exact instruction separator, so teardown can remove its section while
restoring surrounding user content and preserving pre-existing identical
skills. Focused setup commands do not initialize coordination; use
`dyad coord init` when initializing coordinator state separately from full
project setup.
User-scoped setup requires the user home and Codex home to be on the same
filesystem volume.

`dyad teardown [PATH]` previews and confirms removal of `.dyad/` authoritative
workspace records and the selected worktree's derived search index. Deleting
`.dyad/` destroys tasks, decisions, releases, migration records, and local
attachments. `--dry-run` is write-free; `--yes` authorizes noninteractive apply.
Teardown removes `.dyad/` only when a valid new-Dyad workspace manifest
identifies it. A legacy `.dyad/ledger` Classic raw mirror or an unidentified
`.dyad/` directory blocks all changes and gives guidance to preserve or inspect
that data. Symlinked index path components are refused; tree removal uses a
unique sibling quarantine and verifies the moved tree before deletion.
`--remove-all` also previews and removes setup-owned instructions and skills
whose recorded content still matches, plus exact `dyad_workspace` entries for
supported MCP clients. Edited, legacy-ambiguous, malformed, or custom MCP
entries are reported as conflicts and preserved; project and explicitly
selected shared-user configurations have separate target lists. User setup
metadata is read before removal and removed only after its owned files. The
shared coordination database, claims, registry, and Git identity markers are
retained because they may serve linked worktrees or active workers. Apply
revalidates the reviewed plan before writing; a partial failure reports
completed targets and can be retried idempotently.

Classic migration is exposed as `dyad migrate classic`. It selects the unique Classic project containing the current directory by default; `--project` explicitly selects IDs and `--all` selects all projects. It defaults to a write-free dry run of the XDG Classic ledger, reports every source family and record mapping, and hashes each attachment revision. Unknown source tables remain unsupported until explicitly archived with `--archive-table NAME=REASON`. Apply requires `--apply`, a complete report, valid generated documents, and a conflict-free target. Classic's database and attachment tree remain read-only; attachments are quarantined under ignored `.dyad/local/migrations/`, while the migration report stays reviewable under `.dyad/migrations/`. Under DEC-133, durable tracked artifacts are capped at a fixed 1 MiB in the first preview and Git LFS is not used; attachments over 1 MiB stay local-only in quarantine (referenced at most as `visibility: local` with a sha256) until an operator shrinks them under the limit or stores them in self-managed external storage and links the URL plus sha256 — Dyad itself uploads nothing and holds no storage credentials. Existing migrated workspace files are never overwritten, and matching reruns are no-ops.

Migration previews and applies project agent instructions, skills and MCP configuration. Only recognized, unmodified Classic-generated content is replaced; customized content blocks automatic cutover unless `--force-agent-cutover` is given, which replaces only the marked Dyad instruction section (preserving text outside the markers) and removes modified Classic skills, with an interactive warning confirmation naming the discarded edits; unmarked Classic instructions remain blocked. Shared user skills and MCP registrations are separate optional choices, with `--user-skills` and `--user-mcp` for noninteractive use. User-level MCP changes affect every project using those registrations. Destinations must be Git repository roots. Agent configuration failures after record apply are reported as partial cutovers.

The initial dry run found 231 validation errors across 177 tasks. Under DEC-120, all affected acceptance criteria were repaired in the Classic source with original statuses preserved. The final read-only dry run covered all eight registered projects and 840 task documents: `ready=true`, `complete=true`, zero validation errors, zero conflicts, balanced source-family coverage, and zero unsupported tables. It created no target workspace files. Migration apply has not run for any registered project. Tests cover the fresh-agent handoff, valid apply, interrupted-run resume, matching no-op retry, conflicts, and invalid-task preservation.

### Phase 6 — Public preview

- Publish protocol documentation.
- Publish installation and onboarding instructions.
- Establish a minimal compatibility policy.
- Publish the first new-Dyad major line as prerelease `v1.0.0-preview.1`; reserve stable `v1.0.0` until compatibility is ready (DEC-121–DEC-123).
- Ship the new runtime as `dyad`; preserve Classic source on `classic` and preserve existing Classic executables and XDG data during installation.
- Publish provenance-attested release artifacts with SHA-256 checksums for Linux, macOS, and Windows on amd64 and arm64.
- Defer Homebrew packaging; initial distribution uses GitHub releases and the Go module.

The public install and Classic migration procedures are in [`preview-guide.md`](preview-guide.md) and [`migration-guide.md`](migration-guide.md). Requirement-by-requirement evidence and remaining release checks are tracked in [`release-readiness.md`](release-readiness.md).

The repository release script validates a committed, planned `.dyad/` release
document for the requested tag before tagging. After publication, maintainers
review and update that document manually; guarded release cutting remains
deferred. The script does not access the Classic ledger.

Advanced workflow engines, networked cross-clone claims, sophisticated impact analysis, and additional integrations should remain deferred unless required to validate the initial product. For the supported multi-clone PR model, the existing issue/PR tracker assigns work across clones and CI validates the merged workspace as defined in §11.

---

## 17. Release Acceptance Criteria

The new Dyad is eligible for its first public preview when the following scenarios work reliably.
The current evidence and any remaining gates are tracked in [`release-readiness.md`](release-readiness.md).

### Repository portability

A repository containing its version-controlled `.dyad/` documents can be cloned onto another machine and its durable coordination state discovered.

### Database reconstruction

Deleting the derived metadata database and rebuilding it does not lose durable project knowledge.

### Native agent interaction

An agent can participate in the workspace using ordinary filesystem operations and a small set of Dyad commands.

### Fresh-agent walk test

A fresh agent with no prior conversation history can:

1. Discover the workspace.
2. Identify its assignment.
3. Locate relevant decisions and constraints.
4. Recover existing implementation progress.
5. Resume the assignment.
6. Persist the result.
7. Validate its changes.

### Planner–executor handover

A planner can terminate after persisting its work, and an executor can continue without inheriting the planner's conversation.

### Concurrent coordination

Cooperating agents cannot successfully acquire conflicting ownership of the same task through guarded coordination operations.

### Multi-clone PR collaboration

In a fixture with five independent clones of one workspace, each with at least two linked agent worktrees, every clone has an independent local coordinator while linked worktrees within that clone share its local claims. Claims and XDG state do not travel with branches or PRs. The test records cross-clone assignments in the configured issue/PR tracker using the canonical Dyad task ID.

The repository's required PR status check validates the candidate merge tree, not only the contributor's branch head. Two valid PRs adding different task documents pass independently and after merge. If a later candidate combines documents that duplicate a canonical ID, contain invalid schemas, or introduce unresolved references, dependency cycles, or static lifecycle errors, the required check fails with actionable diagnostics and blocks that candidate from merging. CI succeeds from tracked workspace files without any contributor's index or coordinator database.

When two PRs change the same document, the check does not choose a winner or overwrite content. A human resolves the Git conflict, then validation passes only if the resolved candidate workspace is valid. The status check makes no claim about duplicate assignments; the external tracker remains the cross-clone assignment authority.

### External editing

Changes made outside Dyad are discovered, indexed, and validated appropriately.

### Human usability

The creator can replace their regular Dyad Classic workflow with the new Dyad without material regression in essential coordination capabilities.

### Migration safety

Existing Dyad Classic project knowledge can be preserved or exported without destroying the original data.

---

## 18. Initial Assignment

Do not immediately begin an uncontrolled implementation or destructive rewrite.

First, conduct Phase 0.

Produce:

1. An architectural assessment of Dyad Classic.
2. An investigation of the applicable ICM and MCPFS principles.
3. A preservation strategy for Dyad Classic.
4. A proposed architecture for the new Dyad.
5. A proposed workspace and document protocol.
6. A filesystem–SQLite authority and consistency model.
7. A concurrency and Git worktree strategy.
8. A migration strategy.
9. A phased implementation backlog with acceptance criteria.
10. A list of unresolved architectural decisions requiring human input.

Classify existing functionality as:

- Retain.
- Adapt.
- Replace.
- Remove.
- Defer.

Reuse existing implementation components wherever appropriate.

Avoid prematurely selecting libraries, dependencies, or implementation patterns before understanding the existing codebase and its constraints.

Record consequential architectural decisions explicitly.

The rewrite must be deliberate, bounded, and directed toward a public release rather than another indefinite development cycle.

---

## Closing Philosophy

Dyad Classic coordinates agents through an application-centric system.

The new Dyad coordinates engineering work through structured, persistent, repository-native context.

Agents are interchangeable.

Models are interchangeable.

Interfaces are interchangeable.

Project knowledge must endure.

**The filesystem owns the knowledge. SQLite accelerates discovery and coordinates runtime operations. Dyad provides structure, validation, and a coherent human experience.**

**Dyad — Coordinate work, not agents.**
