# DYAD — The Grand Rewrite

> **Approved target product specification.** The Phase 0 architecture review approved this contract and authorized Phase 1 on 2026-12-06. `main` is the new-Dyad development line; `classic` preserves the pre-rewrite implementation and history. The Phase 1 implementation and this Phase 2 implementation are in the `experimental/dyad` checkout for review; they have not yet replaced the legacy `dyad` binary. See `docs/phase0-assessment.md` for review evidence and `docs/architecture-new-dyad.md` for the accepted target architecture.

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

A critical distinction must be maintained between open and guarded operations.

Open operations allow agents and humans to directly edit Markdown documents.

Guarded operations use Dyad's coordination mechanisms when transactional guarantees are required.

Direct filesystem modifications can bypass guarded operations. Dyad must detect inconsistencies where possible and report them transparently.

Do not claim stronger consistency guarantees than the implementation can actually provide.

---

## 11. Git and Worktree Awareness

Parallel coding agents frequently operate through Git branches and worktrees.

The architecture must explicitly account for:

- Repository identity.
- Worktree identity.
- Branch-specific document state.
- Shared operational coordination.
- Document conflicts during merges.
- Task identity across branches.
- Divergent task and decision histories.
- Branch switching and index invalidation.

Do not assume that multiple worktrees automatically share identical `.dyad/` contents.

Investigate whether shared operational metadata should be scoped to the underlying repository, worktree, or both.

Document the resulting semantics.

Git should provide version history and collaboration for durable documents, but Git must not be misrepresented as a real-time distributed coordination mechanism.

Distributed, cross-machine task ownership may be deferred beyond the initial release.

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

The TUI, CLI, and optional MCP interface should operate over the same underlying domain logic.

Do not implement separate coordination semantics for each interface.

The TUI must not become an independent source of truth.

---

## 14. Dyad Classic Migration

Although Dyad has not been publicly released, existing personal projects and historical coordination data remain valuable.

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

**Implemented 2026-12-06 in `experimental/dyad`; not yet integrated into `main`.** `dyad-preview search`, `dyad-preview index status`, and `dyad-preview index rebuild` use a disposable SQLite index at `$XDG_CACHE_HOME/dyad/new/index/<worktree-path-sha256>/index.sqlite` (or the platform user cache when `XDG_CACHE_HOME` is unset). The index is keyed by the canonical worktree path, stays outside the repository, and is separate from Classic's database.

Each search and status operation reads and hashes the current managed Markdown files and explicitly referenced artifacts. Exact digest matches reuse parsed-document cache entries; changed files are reparsed, changed rows and relationships are updated, and removed or renamed paths are reconciled. FTS5 indexes valid managed documents and explicitly promoted durable UTF-8 text artifacts. Local artifacts and binary files are excluded; an individual text artifact larger than 16 MiB is skipped with an index diagnostic. The current filesystem view remains authoritative, and a failed synchronization reports a stale index instead of returning old search hits as current.

The relationship index covers document parent, task dependency, decision, question, release, supersession, and artifact-reference edges. Missing or corrupt databases are reconstructed from the current workspace; orphaned SQLite sidecars are discarded when the main database is missing. `index rebuild` explicitly discards and reconstructs derived records. This phase does not add filesystem watchers: commands detect changes by scanning and hashing source files, so watcher delivery is not a correctness dependency.

The Phase 2 exit scenarios cover edits, renames, deletions, invalid external edits, per-worktree cache isolation, promoted versus local artifacts, and missing/corrupt index recovery. Coordination leases, TUI, Classic migration, and install replacement remain later phases.

### Phase 3 — Coordination foundation

- Establish task lifecycle semantics.
- Implement guarded ownership operations.
- Implement dependency-aware readiness.
- Establish concurrency and worktree semantics.
- Implement conflict detection.

### Phase 4 — Human experience

- Adapt or rebuild the TUI as justified.
- Implement document rendering and navigation.
- Implement task management.
- Surface validation and coordination diagnostics.
- Ensure external edits are reflected correctly.

### Phase 5 — Context and adoption

- Implement agent onboarding conventions.
- Establish progressive context discovery.
- Implement essential context resolution.
- Provide Dyad Classic export or migration.
- Dogfood the new architecture in real engineering projects.

### Phase 6 — Public preview

- Publish protocol documentation.
- Publish installation and onboarding instructions.
- Establish a minimal compatibility policy.
- Prepare the first public release as `0.1.0`.

Advanced workflow engines, distributed coordination, sophisticated impact analysis, and additional integrations should remain deferred unless required to validate the initial product.

---

## 17. Release Acceptance Criteria

The new Dyad is eligible for its first public preview when the following scenarios work reliably.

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
