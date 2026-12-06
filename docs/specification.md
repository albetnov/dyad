# Dyad Classic — Technical Specification

This is the retained product specification for the pre-rewrite Dyad Classic
implementation (DEC-99), preserved for reference on the `classic` branch.
[architecture.md](architecture.md) describes that code, and
[DESIGN.md](../DESIGN.md) defines its TUI grammar. The product specification
for new Dyad on `main` is [new-dyad.md](new-dyad.md), with its accepted
architecture in [architecture-new-dyad.md](architecture-new-dyad.md).
[phase0-assessment.md](phase0-assessment.md) records the investigation and
review decisions.

## 1. Overview & Name Philosophy

**Dyad** (`/ˈdaɪ.æd/` • *DYE-add*) is a local-first coordination ledger for developers and AI coding agents. It preserves shared work state, architectural decisions, open questions, and execution context across independent sessions, with CLI, TUI, and MCP access to the same project ledger.

### 💡 Why "Dyad"?

Derived from the Greek word for a pair, **Dyad** represents developers and coding agents working with shared, durable project context.

Dyad gives developers and coding agents durable shared context without requiring a hosted service or cluttering the repository with its primary state.

---

## 2. Core Architecture & Tech Stack

* **Implementation Language:** **Go**
  * Sub-second compilation and near-instant CLI/TUI startup times (~5ms).
  * Go channels & goroutines for thread-safe coordination between the TUI render loop and the background MCP stdio server.
* **Terminal User Interface (TUI):** Built with Charm’s **`bubbletea`**, **`lipgloss`**, and **`bubbles`** ecosystem for Elm-architecture terminal state management.
* **Database & Search:** Single-file embedded **SQLite** with native **FTS5 (Full-Text Search)** for cross-project context queries.
* **Protocol Interface:** Stdio-based **Model Context Protocol (MCP)** server providing structured tool calls and context resource prompts to AI models (Claude Code, Cursor, Windsurf, custom agents).
* **Build identity:** `internal/version` resolves the release version, commit, and build date, preferring values stamped at link time (`-X internal/version.Version=…`) and falling back to the module build info the Go toolchain embeds. `dyad version` prints `dyad 0.2.0 (commit abc1234, 2026-11-02)` and `dyad version --json` prints the same fields for scripts; `dyad --version` prints the human line. The MCP server reports the plain version in its implementation info. `scripts/install_local.sh` stamps the version from `git describe --tags --always --dirty` (leading `v` stripped), the short commit, and the UTC build time.
* **Licensing:** **AGPL-3.0** (GNU Affero General Public License v3) to guarantee strong copyleft reciprocity and protect community efforts against closed cloud re-sells.

---

## 3. Storage Model & Derived Raw Mirror

Dyad strictly adheres to XDG Base Directory specifications and uses a **centralized storage model**. It writes zero database files into your code repositories, preventing `.gitignore` churn and database lock contention. An optional `dyad sync` mirror is the only repository-local ledger state; it is derived from XDG, never read back, and never committed by Dyad.

```text
~/.config/dyad/ (or $XDG_CONFIG_HOME/dyad/)
├── config.toml           # Keybindings, theme preferences, MCP settings
├── dyad.db               # Central SQLite DB (Multi-project tasks, ADRs, FTS5 index)
├── attachments/          # Central attachment directory
│   ├── proj_101/
│   └── proj_102/
└── exports/              # Default destination for .dyadpack snapshots
```

### Auto-Resolving Repository Context

Running `dyad` or starting an MCP agent with `dyad mcp` checks the current working directory (`$PWD`) against the `root_path` column in the central `projects` table:

* If `$PWD` matches a registered project, context is scoped automatically.
* Registering a new repository is a single command: `dyad register`.
* The `projects` row also stores a Markdown `description` — the Glance cover. The TUI re-reads it on every load, so an edit made in the shell or through the CLI survives refreshes.
* An attachment belongs to a task (`attachments.task_id`) or to the project (`task_id` NULL). Project-owned files still live only under the XDG attachment directory and travel with the project in snapshots.

### Opt-in Raw Ledger Mirror

`dyad sync [PATH]` enables automatic export for the current project. The mirror path defaults to `.dyad/ledger` under the project root. Settings are keyed by project ID and store the absolute mirror path.

After every successful ledger mutation from the CLI, MCP server, or TUI, Dyad writes the raw directory. A successful `dyad import` also synchronizes, because it bypasses feature services. `dyad sync --off` deletes the settings record and leaves the mirror untouched. Dyad never runs Git: the user commits the mirror if they want it in history.

```text
<repository>/.dyad/ledger/
├── dyad-ledger.json              # format, version, project name/description
├── releases/REL-1.json
├── decisions/DEC-1.json
├── tasks/TSK-1.json
├── questions/Q-1.json
└── attachments/
    ├── ATT-1.json                # metadata, including relative File
    └── ATT-1-spec.md             # materialized payload
```

The export is deterministic: timestamps come from records, not the export run, and unchanged files are left alone so repeated exports do not rewrite them. The layout carries no `exported_at`. A payload whose size already equals the revision's logical size is skipped because attachment revisions are immutable per ID. A missing destination is created; a non-empty directory is accepted only when `dyad-ledger.json` has format `dyad-ledger` and version `1`; otherwise the export refuses with a conflict and leaves the directory untouched. Managed subdirectories are created as real directories, never followed through symlinks, and non-record entries inside them are pruned. The raw directory is never imported.

An export failure is reported on Dyad's stderr and never fails the ledger mutation; the next write or an explicit `dyad sync` retries. The mirror is a review surface, not a synchronization protocol: a clone with a different project ID enables it separately, and committing the mirror is the user's choice.

### Removing Dyad

`dyad --uninstall` removes the running Dyad binary and optionally the entire
config directory (`~/.config/dyad/` or `$XDG_CONFIG_HOME/dyad/`), including the
database, attachments, and configuration. It prompts separately to remove the
binary and to clear config data. Declining binary removal cancels the uninstall.
`dyad --uninstall --clear` still asks about the binary but skips the
config-clearing prompt. Uninstall is destructive and has no undo.

---

## 4. Comprehensive Feature Specifications

### 4.1 Hierarchical Task Engine & Workspace Scoping

* **Tree Structure:** Supports arbitrary depth (`Project` $\rightarrow$ `Feature` $\rightarrow$ `Task` $\rightarrow$ `Subtask`).
* **Path Scopes:** Array of file path patterns or glob scopes attached to tasks (e.g., `["src/auth/*", "tests/auth_test.go"]`). Scopes are relative to the project root, normalized to forward slashes, deduplicated, and must not escape the project with `..` or absolute paths.
* **Acceptance Criteria:** Ordered structured rules with `text` and `satisfied` fields. They replace free-form acceptance notes as the machine-readable source of truth while the description remains available for detailed specs.
* **Release Association:** A task may carry one optional `release_id`. Tasks assigned to a release form the milestone's work set; the release must belong to the same project.
* **Identifiers:** Tasks, decisions, questions, and releases are numbered per project. `TSK-n`, `DEC-n`, `Q-n`, and `REL-n` are project-local references, so `TSK-1` exists independently in every project and resolves against the project a command or MCP session is bound to. A new project starts at `1`; each new record takes `MAX(number)+1` inside the write transaction that inserts it, and the number is unique per project. Numbers already published are immutable: the migration keeps every existing record's identifier, because ADRs, bundles, and transcripts cite it, and deleting a record never renumbers the survivors. The autoincrement key stays internal and never appears in output. Attachments keep a globally unique `ATT-n` because `dyad://attachment/ATT-n` is the stable cross-project handle (DEC-39, DEC-45).

### 4.2 Agent Execution States & Concurrency Control

To coordinate multiple agents and human developers working simultaneously:

* `unassigned`: Open for human or agent pickup.
* `in_progress`: Active work. The claimant identity is recorded as advisory metadata; it does not lock the task or block updates.
* `awaiting_review`: Implementation complete; awaiting human sign-off.
* `blocked`: Execution halted due to ambiguous specs or unresolved open questions.
* `done` / `cancelled`: Final states. A completed task returns to active work only through `reopen_task`.

### 4.3 Immutable Decision Logs (Embedded ADR Engine)

Captures trade-offs and technical decisions to prevent "architectural drift" when LLMs refresh context windows.

* **Fields:** Title, background context, evaluated options, chosen decision, expected consequences.
* **Lifecycle:** `proposed` $\rightarrow$ `accepted` | `superseded` | `rejected`.
* **Explicit Context:** A task may reference accepted decisions in its project. Its execution bundle includes those references and their effective accepted successors; Dyad does not infer decision relevance from path scopes (DEC-98).

### 4.4 Partial Execution Tracking

When an agent delivers partial progress (e.g., shipping 60% of a feature due to missing scope or technical constraints):

* The agent updates `completion_ratio` ($0.1$ to $0.9$) without marking the task `done`.
* **Remaining work:** Supply a status summary of what remains when recording a ratio without a decision. An accepted `partial_reason_decision_id` may optionally link a consequential architectural decision (DEC-96).

### 4.5 Contextual Open Questions & Deferred Triggers

Parks ambiguous questions directly on code boundaries:

* **Anchors:** Linked spatially to `path_scopes` or `task_id`, and temporally to a `release_id`. P1.10 implements the release anchor; arbitrary deferred-trigger rules remain future work.
* **Promotion Pipeline:** Resolving an open question (`resolve_open_question`) automatically converts it into a permanent, accepted Architectural Decision Record (ADR).
* **Bundle injection:** Task and release anchors take precedence. An unanchored question with path scopes matches intersecting task scopes; an unanchored question with no scopes is project-wide (DEC-97).

### 4.6 Attachments & Hybrid Search Engine

* Stores specs (`.md`), schemas (`.json`), and images (`.png`) in `~/.config/dyad/attachments/`.
* **Owner:** A file belongs to one task (`task_id` set) or to the project itself (`task_id` NULL). Project-owned files are added with `dyad project attach PATH`, `attach_file` without `task_id`, or the Glance `ADD FILE` modal. Task attachment upload stays on CLI/MCP.
* **Text Specs:** Full-text indexed directly into SQLite FTS5.
* **Visual Mockups:** Captions supplied at upload are indexed in FTS5 for keyword discovery. Automatic multimodal captioning remains deferred; P1.9 stores the supplied caption as metadata.
* **Content reads:** `dyad://attachment/ATT-n` is the stable handle and it **resolves**. The MCP resource template `dyad://attachment/{id}` returns `text` for text media and base64 `blob` for binary media, and the `get_attachment` tool returns the same bytes with `offset`/`limit` paging, `truncated`, and `next_offset`. A Markdown attachment returns a section table of contents by default instead of its bytes: each section carries a stable id, heading title, level, start line, and end line, where a section spans its heading through the line before the next heading of the same or higher level, so subsections are included. The section index is parsed lazily, cached per immutable revision, and evicted on hard delete; ATX headings outside fenced code blocks are indexed, and duplicate titles take `-1`, `-2` id suffixes. `read_in_ranges` accepts an ordered list of ranges: any text media supports 1-based inclusive `start_line`/`end_line`, and Markdown also accepts `section` as a section id or case-insensitive heading title. Each range and the combined payload are capped at 8 MiB, and ranges cannot be combined with `offset`/`limit`; non-text media reject ranges. Reads resolve through the feature service, which refuses any stored path outside the attachment root (symlinks included), rejects non-regular files, and caps a single payload at 8 MiB. Text pages end on a UTF-8 boundary so a reader can concatenate them safely. Raster images return MCP image content, so vision models see the asset instead of its caption. The host path is a local convenience, not part of the agent contract: MCP views omit it, and `dyad attachment path ATT-n` prints it only for a human on the same machine.
* **TUI reader:** `Enter` on a text or Markdown attachment opens a read-only reader in the inspector, named `ATT-n filename` in the card edge. Markdown renders through glamour with a section table of contents: a rail beside the body at 60+ content cells, or a `t`-toggled full-width contents mode below that. The body renders the whole document in order, with each heading owning its own paragraph; `h`/`l` move the section, `j`/`k` scroll, and the ToC selection follows the section at the top. Plain text and code wrap with a five-cell muted line-number gutter. Previews read 256 KiB, label the edge `PARTIAL` when truncated, and end with a muted full-size note. Raster images preview inline when the terminal implements the Kitty graphics Unicode placeholder form (Kitty or Ghostty): `Enter` opens an image reader with the image centered in the card, `IMAGE WxH` in the right edge, and a muted `FORMAT · size` line below; PNG passes through while JPEG, GIF first frame, and WebP normalize to PNG within the caps in P3.10 (DEC-65). SVG and other non-raster files do not preview: `Enter` or `o` opens the containing folder in the system file manager, and the opener resolves a current text delta through `attachment.Service.FinalPath` so it receives the materialized `.final` path rather than the `.delta` payload; a full revision uses its stored copy. `Esc` returns from the reader to the list before closing the drawer (DEC-60, DEC-65).
* **Revisions:** Attachments are versioned, not duplicated. `update_attachment` stores a new revision and marks the target superseded in one transaction; `supersede_attachment` links two existing records so a chain can be repaired without new bytes. `attachments.superseded_by_id` holds the link, `get_attachment`, `Read`, and the URI template still serve any revision, and `list`, bundles, and search return current revisions only unless the caller asks for history. A revision is a full copy by default and a gzip-compressed line delta when the previous and new media are text, the patch is under 70% of the new content, and the chain holds fewer than eight deltas. A delta is applied and byte-compared before it is stored and falls back to a full copy on any mismatch; `Read` reconstructs the chain in memory, rejects a length that disagrees with the recorded size, and bounds reconstruction depth. The first read of a current delta revision caches the resolved bytes next to its payload as `<payload>.final`; a cache write re-checks the revision and prunes every other final in the chain, and superseding or deleting the revision drops its cache, so a chain keeps at most one derived full copy. Exports materialize every revision to full bytes and carry `superseded_by`; imports write full rows and restore the links. Deletion is a separate, explicit operation (DEC-54).
* **Editing:** `download_attachment` materializes any revision to `<dir>/ATT-n-<filename>` inside one temporary directory per server session and returns its path without content; `dyad attachment checkout ATT-n [--out DIR]` does the same for humans. The client edits the file with its own tools and calls `update_attachment` with that path, so the model never re-emits unchanged text. The revision keeps the attachment's filename and media type, so the upload path is a byte source only, and `CreateRevision` refuses to supersede a revision that already has a successor, so an upload against a stale base is a conflict rather than an orphaned revision.
* **Deletion:** Hard delete is explicit and permanent (DEC-54). A non-text revision is a full copy, so it is deleted individually and the chain is relinked: the predecessor points at the successor, and deleting the current revision clears its predecessor's successor so that revision becomes current. A text revision is stored as a delta over its base, so deleting any text revision removes the entire revision chain. Rows are deleted in one transaction, payload files are removed through the attachment root afterwards, FTS triggers drop the search rows, and the ID stops resolving. `dyad attachment delete ATT-n --yes` and MCP `delete_attachment` are the surfaces; the TUI stays read-only.
* **Explicit add only:** The shell adds project-owned files and inspects their metadata. Deleting, renaming, editing captions, and opening the stored file stay outside the shell.

### 4.7 Passive Release Management & Git Metadata

* Milestone layer grouping tasks and questions under release phases (`v1.0.0-beta`). Releases move from `planned` to `cut`.
* Captures passive Git context (`git_commit` SHA, `git_tag`, `git_remote_url`) from caller-supplied values. Dyad never executes Git commands for release metadata.
* **Release Guardrails:** A cut is rejected while any open question with `critical` priority is tagged to the release or anchored to a task assigned to the release. `force` overrides the guardrail and records the forced cut so the override remains auditable. `get_release` reports the current blockers.
* Release declaration and metadata editing are CLI and MCP operations. The TUI `RELEASES` page browses the register, shows the work set, blockers, and passive Git values, and cuts or arms a forced cut with `Enter`; moving the selection disarms. `Esc` returns to the page the register was opened from.

### 4.8 Agent Skills

`dyad setup` installs two model-invoked Agent Skills for every selected agent. `dyad-planning` records meaningful tasks without a prescribed hierarchy (DEC-95). `dyad-migration` ports an existing Markdown plan into the ledger: it inventories specs, task documents, flow documents, and decision logs; attaches every source as a project-owned text attachment; and creates tasks, consequential architectural ADRs, open questions, and releases from the source. Task descriptions, ADR contexts, and question contexts cite the `ATT-n` attachment. Non-Claude agents use the universal `.agents/skills` layout at user or project scope. Claude Code also gets `.claude/skills`, because it documents no `.agents` alias. The wizard offers every skill preselected and installs only the skills left ticked; `--skills` names a subset for non-interactive runs and `--no-skills` skips the step. Setup writes one file per selected skill per layout, reports each file, and replaces stale content; an identical file reports `already_configured`. Each playbook ships as `skills/<name>/SKILL.md` in the Dyad repository and is embedded into the binary by a root `skills` package, so the Markdown files are the only source: a checkout exposes them to any skills-aware CLI, and `dyad setup` writes exactly those bytes. The migration skill leaves source files in place and reports their paths; removing them is a separate, explicit user action.

---

## 5. Context Portability (`export` & `import`)

Dyad allows developers to bundle and share project context across machines, Git branches, PRs, or release cuts without cloud hosting.

### 5.1 Snapshot Format (`.dyadpack`)

A compressed archive containing `snapshot.json` and attached binary assets. All local file paths are normalized relative to the project root during export and re-anchored upon import.

`snapshot.json` carries the project's Markdown `description` and each attachment's optional `task_id`. A missing `task_id` marks a project-owned file; import re-anchors it to the target project. `upsert` applies a non-empty imported description, `overwrite` replaces it (including an empty one), and `skip` leaves the local description untouched.

Record IDs in a snapshot are project-local numbers (`TSK-1`, `DEC-1`, `Q-1`, `REL-1`). Import preserves each number: when the target project already owns it, `upsert` updates that record, `skip` leaves it untouched, and `overwrite` replaces the project graph first. Internal storage keys are always allocated locally, so a snapshot never imports another database's keys.

```text
dyad-snapshot-maneku-20261030.dyadpack
├── snapshot.json       # Normalized graph: project cover, tasks, ADRs, questions, files
└── attachments/        # Task-owned and project-owned local assets
```

### 5.2 CLI Commands

* `dyad export`: Exports project state to `.dyadpack`, sanitized `.json`, or a deterministic raw ledger directory with `--raw <dir>`. `--raw` requires an explicit destination and cannot be combined with `--json`.
* `dyad import <file>`: Imports snapshot into `~/.config/dyad/dyad.db` with conflict resolution strategies (`upsert`, `overwrite`, or `skip`).
* `dyad sync [PATH]`: Enables automatic raw-ledger export for the current project with an optional mirror path. `--off` disables automatic export without deleting the mirror. Dyad never runs Git.

---

## 6. Model Context Protocol (MCP) Interface

Dyad runs an embedded stdio MCP server (`dyad mcp`) that exposes behavioral tools, resources, and prompt templates to AI models.

### 6.0 Resources

* `dyad://attachment/{id}` is a resource template. Reading one returns `text` for text media and base64 `blob` for binary media, with the stored media type as `mimeType`. The same URI appears in execution bundles, the CLI, the TUI, and exports.
* Attachments present when the server starts are also advertised as static resources, so `resources/list` discovers their IDs, filenames, captions, media types, and sizes. Files stored by this server afterwards are added to that list and announced with `notifications/resources/list_changed`; a revision's predecessor is removed from the list when the revision is stored or linked, but its URI keeps resolving.
* The template is the authoritative read path; the static list is discovery. A file added by another process while the server runs still resolves through its URI but appears in `resources/list` only after a restart (Q-4).

### 6.1 Tool Contracts

| Tool Name | Parameters | Description / Protocol Behavior |
| :--- | :--- | :--- |
| `create_task` | `title`, optional `description`, `parent_id`, `release_id`, `path_scopes`, `acceptance_criteria` | **Create Task:** Creates an unassigned task in the resolved project. Parent tasks and releases must belong to the same project. |
| `list_tasks` | optional `status`, `statuses`, `release_id` (`REL-n` or `unreleased`), `owner` (`unclaimed`, `claimed`, `mine`, `stale`), `agent_id`, `criteria` (`unmet`, `met`, `partial`), `limit` (default 10, max 100), `cursor`, `detail` | **Discover Tasks:** Returns a bounded page; non-`done` tasks sort before `done` tasks, newest first within each group. Use `statuses` for active work (`unassigned`, `in_progress`, `awaiting_review`, `blocked`), `status` for one state, and `status=done` for completed tasks. A nil facet is unconstrained. `owner=mine` compares the recorded claim label with `agent_id`, defaulting to the MCP client name exactly as `start_task` does; an empty identity never matches. |
| `get_task_execution_bundle` | `task_id` | **Context Ingestion:** Returns task metadata, parent, children, explicitly referenced decisions and their effective successors, relevant open questions, and attachments as structured JSON by default; offers Markdown with `format=markdown`. |
| `start_task` | `task_id`, `request_id`, optional `agent_id`, `harness`, `model`, `takeover` | **Start Task:** Claims an existing task and returns its execution context. Claims are advisory. A competing claim requires explicit takeover (DEC-93). |
| `reopen_task` | `task_id`, `reason`, `request_id`, optional `new_acceptance_criteria`, `start`, `agent_id`, `harness`, `model` | **Resume Completed Work:** Reopens a done task and resets existing criteria to unverified; appends new criteria as unverified. A task with children gets a corrective child. `start=true` claims the actionable task and returns its execution context atomically. |
| `update_task` | `task_id`, optional `title`, `description`, `parent_id`, `clear_parent`, `release_id`, `clear_release`, `path_scopes`, `acceptance_criteria` | **Update Metadata:** Updates title, description, parent, or release without changing lifecycle status, claim metadata, or the last status summary. Parent changes reject cycles and cross-project parents; release changes require a release in the same project. |
| `update_task_status` | `task_id`, `status`, `completion_ratio`, `partial_reason_decision_id`, `summary` | **Update State:** Updates a non-terminal task's progress. Any caller may update; claimed identity is not an authorization gate. A partial `completion_ratio` ($0.1$ to $0.9$) without a decision requires a remaining-work summary. An optional decision must be accepted and belong to the project. Terminal statuses clear partial tracking (DEC-96). Moving a done task back to active is rejected with guidance to use `reopen_task`; use `complete_task` for completion. |
| `delete_task` | `task_id` | **Delete Task:** Hard-deletes a task. Tasks with child tasks are rejected until the children are reparented or deleted. Any lifecycle status may be deleted. |
| `raise_open_question` | `question`, optional `context`, `task_id`, `release_id`, `path_scopes`, `priority` | **Flag Ambiguity:** Records an open question anchored to a task, release, path scopes, or a combination. Priority is `low`, `medium`, `high`, or `critical`. Release anchors must belong to the same project. |
| `list_questions` | optional `status` (`open`, `resolved`), `release_id`, `limit` (default 10, max 100), `cursor`, `detail` | **Discover Questions:** Returns a bounded page and sorts open questions first, critical to low priority, then newest first within each priority. Summaries include priority. Use `status=open` to focus on unresolved questions. |
| `get_question` | `question_id` | **Read Question:** Returns one question with anchors, context, priority, and resolution link. |
| `resolve_open_question` | `question_id`, `decision`, optional `consequences` | **Resolve Question:** Creates and accepts an ADR from the question text, context, and path scopes, then links the question to that decision. |
| `record_decision` | `title`, `context`, `options_considered`, `decision`, `consequences`, `path_scopes`, `request_id`, optional `status`, `supersedes_id` | **Log ADR:** Creates an Architectural Decision Record in the resolved project. Decision content is immutable after creation. |
| `list_decisions` | optional `status` (`proposed`, `accepted`, `rejected`, `superseded`), `limit` (default 10, max 100), `cursor`, `detail` | **Discover ADRs:** Returns a bounded page ordered accepted, proposed, rejected, then superseded; newest first within each status. Use `status=accepted` for current guidance, `status=proposed` for pending ADR review, and `status=superseded` only when tracing decision history. |
| `get_decision` | `decision_id` | **Read ADR:** Returns one decision record with its context, options, decision, consequences, path scopes, and supersession links. |
| `update_decision_status` | `decision_id`, `status` | **Decide:** Accepts or rejects a proposed decision. Superseded is reached only through `supersede_decision`. |
| `supersede_decision` | `decision_id`, `superseded_by` | **Supersede ADR:** Marks an accepted decision as superseded by another accepted decision and records both links. |
| `search` | `query`, optional `kind`, `project_id`, `limit` | **Cross-Project Search:** Searches tasks, decisions, questions, and attachments across all registered projects with FTS5. Omitting `project_id` searches everything; `kind` filters one record family; results carry the project name and a bracketed snippet. Project descriptions are not indexed. |
| `get_project` | none | **Read Profile:** Returns the resolved project's ID, name, Markdown description, root path, and registration timestamp. |
| `update_project` | `description` | **Edit Cover:** Replaces the project's Markdown description. An empty string clears it; the shell updates on the next refresh. |
| `attach_file` | optional `task_id`, `path`, optional `caption` | **Store Attachment:** Copies a local file into the central attachment directory and indexes text content or the supplied caption. With `task_id`, links it to that task; without it, stores it for the project itself. |
| `list_attachments` | optional `task_id`, `include_superseded`, `limit` (default 10, max 100), `cursor`, `detail` | **Discover Attachments:** Lists current attachments in the resolved project, optionally limited to one task. `include_superseded` adds older revisions and should be used only to inspect revision history. Returns a bounded page. Compact summaries include the filename, caption when present, detected media type, logical byte size, and applicable `task_id` and `superseded_by` fields; `detail=full` returns complete records. |
| `get_attachment` | `attachment_id` (`ATT-n` or `dyad://attachment/ATT-n`), optional `offset`, `limit`, `read_in_ranges[]` | **Read Attachment:** Returns one stored file, current or superseded. Markdown returns a section table of contents by default: `id`, `title`, `level`, `start_line`, and `end_line`, with subsections inside the parent span. `read_in_ranges` takes ordered `{section}` or `{start_line,end_line}` entries: any text media accepts 1-based inclusive lines, Markdown also resolves a section id or heading title, and the result carries each range's content and resolved span. Each range and the combined payload are capped at 8 MiB, ranges cannot be combined with `offset`/`limit`, and non-text media reject ranges. Text media otherwise returns UTF-8 `content`; binary media returns base64 `data`; raster images return MCP image content. `offset`/`limit` page the bytes, `truncated` and `next_offset` continue a read, and the default limit is 64 KiB. Missing files and IDs outside the project surface as tool errors. |
| `download_attachment` | `attachment_id` (`ATT-n` or `dyad://attachment/ATT-n`) | **Materialize Attachment:** Writes one revision, current or superseded, to `<dir>/ATT-n-<filename>` in the session's temporary directory and returns its path, filename, media type, and size with no content. The client edits the file with its own tools and passes the path to `update_attachment`; the directory is removed when the server stops. |
| `update_attachment` | `attachment_id`, `path`, optional `caption` | **Revise Attachment:** Copies a local file into the store as a new revision and marks the target superseded in one transaction. The target must belong to the server's current project; another project's ID returns `not_found`. The revision keeps the attachment's filename and media type; the path is only a byte source. Text revisions use delta storage when it is smaller than a full copy; the caption is kept when omitted. A target that already has a successor conflicts. |
| `supersede_attachment` | `attachment_id`, `superseded_by` | **Link Revisions:** Marks an attachment as replaced by a newer revision without storing new bytes. Both records must belong to the server's current project; an ID outside it returns `not_found`. The successor must be newer. |
| `delete_attachment` | `attachment_id` | **Delete Attachment:** Permanently removes a non-text revision and relinks the chain, or the entire revision chain of a text attachment. The target must belong to the server's current project; another project's ID returns `not_found`. Returns `deleted` in ascending order and, for a non-text delete, the revision that is now `current`. The bytes are removed and the ID stops resolving. |
| `declare_release` | `name`, `version_tag`, optional `git_commit`, `git_tag`, `git_remote_url` | **Declare Milestone:** Creates a `planned` release in the resolved project. Git metadata is passive caller input; Dyad never runs Git for it. Name and version tag are required; version tags are unique per project. |
| `list_releases` | optional `status` (`planned`, `cut`), `limit` (default 10, max 100), `cursor`, `detail` | **Discover Releases:** Returns a bounded page and sorts planned releases first. Use `status=planned` for upcoming milestones. |
| `get_release` | `release_id` | **Read Release:** Returns one release with its Git metadata, status, cut timestamp, and current open critical question blockers. |
| `cut_release` | `release_id`, optional `git_commit`, `git_tag`, `git_remote_url`, `force` | **Cut Release:** Moves a planned release to `cut` and captures or refreshes Git metadata. Rejects the cut while open critical questions are tagged to the release or anchored to its tasks. `force` overrides and records the forced cut. |

---

## 7. TUI Blueprint & Navigation Rules

The shell is a routed, keyboard-first dashboard. Bare `dyad` opens **Glance**;
the Docket is the working surface; Releases is the project register. Every
pointer action has a keyboard equivalent, and the 60x12 frame is the floor.

`dyad global` opens the cross-project **Global Cover** from any directory and
does not change the working directory. Its aggregate state band and alphabetical
project roster include every registered project, including projects with zero
open work. Each project row shows task counts for `OPEN`, `ACTIVE`, `HELD`, and
`DONE`; the selected-project detail pane shows its root, description, and counts.
Moving the selection updates the detail pane; `Enter` is a separate action that
opens the selected project's existing Glance by project ID. On an empty ledger,
`c` registers the current directory and `p` opens an explicit path field;
`Enter` registers that path. Registration returns to the project roster and
does not open the project automatically. `j`/`k`, arrows, and mouse selection
have equivalent selection behavior, including on the compact layout.

### Pages and routing

| Key | Page or action |
| :--- | :--- |
| `1` | Glance (initial page) |
| `2` | Docket (task tree and case file) |
| `3` | Releases (register and milestone detail) |
| `Esc` | Close a modal/drawer; on Glance return to the Docket; on Releases return to the origin page |
| `Tab` / `Shift+Tab` | Next/previous queue on Glance; pane on the Docket; list/detail on Releases |
| `j` / `k` | Move the focused queue, card, or list |
| `g` / `G` | First/last row or the ends of the release detail |
| `Enter` | Open the selected record, apply a form, or cut/arm a release |
| `/`, `Ctrl+F` | Local tree filter; cross-project FIND |
| `Ctrl+P`, `Ctrl+S` | Markdown preview and save inside the task/profile modals |
| `r` | Refresh the current page's data |
| `q` | Quit |

Commands live under the `Space` key index. The next key chooses a group; a
leaf runs immediately:

| Chord | Action |
| :--- | :--- |
| `Space t n` | New task |
| `Space t e` | Edit task |
| `Space t s` | Status transition |
| `Space t c` | Claim |
| `Space t u` | Unclaim |
| `Space t d` | Delete (second `Enter` confirms) |
| `Space f t` | Task attachments |
| `Space f p` | Project files |
| `Space f a` | Add project file |
| `Space d` | Decisions drawer |
| `Space q` | Questions drawer |
| `Space r` | Releases register |
| `Space p` | Describe the project cover |
| `Space v f` | Filter facets |
| `Space v c` | Clear filters |

In the `ATTACHMENTS` drawer, `Enter` opens a text or Markdown reader and opens
non-text files in the system file manager; `o` reveals any selected file in
the system file manager. The reader adds `t` for the Markdown table of
contents, `h`/`l` for the previous or next section, `j`/`k` for scrolling,
`g`/`G` for the ends, and `PgUp`/`PgDn` for pages. `Esc` returns from the
reader to the list before a second `Esc` closes the drawer.

`?` opens the full key reference. The index is contextual: Glance offers new
task, files, releases, and project describe; Releases offers cut and describe;
a drawer offers its switches. Matching is exact while the index owns the
keyboard; an unmatched key cancels it without running anything. The leader is
inert in text fields, search, FIND, filter facets, and forms.

Page switches close drawers, FIND, and the local search line, and preserve the
town's tree selection, the release selection, and the local tree query. `3`
from a task preselects that task's release when it has one.

### Glance

The initial page answers what needs attention before what exists.

* **Cover (`GLANCE`):** the project's rendered Markdown description and the
  `OPEN`, `ACTIVE`, `HELD`, `DONE` band. `Space p` edits the cover.
* **Activity (`ACTIVITY`):** one series of records created per local day over
  today plus the previous thirteen days, across tasks, questions, releases, and
  attachments. The chart uses only real `CreatedAt` values: no velocity,
  burn-down, or reconstructed completion time. The right edge carries
  `14D +N`; the caption carries the total, peak, and family breakdown. A zero
  window reads `nothing new in 14 days`.
* **Queues:** `TASKS` (non-terminal tasks by last movement), `QUESTIONS` (open
  asks by priority then recency), `RELEASES` (newest declared), and `FILES`
  (newest upload). Five rows are visible; every queue holds its full ranked
  list and scrolls. One queue carries the keyboard and the only selected row.
  `Enter` routes a task to the Docket, an ask to the `QUESTIONS` drawer at that
  ask, a release to the Releases register at that milestone, a task file to the
  `ATTACHMENTS` drawer, and a project file to the same drawer as a centered
  card over the page.
* **Responsive decks:** at 100+ columns and 28+ rows the cover and activity sit
  over a 2x2 queue grid; at 80-99 columns or 20-27 rows the queues collapse
  into one `LEDGER` card with a tab strip; below 80 columns the cover with a
  one-row sparkline sits over `LEDGER`; below 20 rows only the strip and rows
  remain, with the intake total in the edge (`14D +12`). The queues never
  scroll sideways and no queue is hidden behind a menu.
* **Empty and degraded states:** the cover teaches `no description yet · e`;
  empty queues name their first action; catalog failures stay in the affected
  card while the page remains navigable.

### Docket

The Docket remains the task tree and case file. It keeps the shipped behaviour:
outlined task tiles with claims and the idle meter, the rendered description,
path scopes, acceptance criteria, decisions, attachments, and open questions in
the inspector; the centred task modal with parent and scope sheets, status
picker, delete card, record drawers, local search, FIND, claim and unclaim. The
idle meter remains the signature: only open claims draw a bar, length is time
since the claim last moved, teal in motion and coral when held, on a fixed
labeled scale.

### Releases

`3` opens the register. Planned milestones sort before cut ones. The register
shows ID, name (and version when there is room), and a `PLANNED`, `BLOCKED`, or
`CUT` stamp; the detail card is named `REL-n  name` and leads with `STATUS` and
version, the cut line, blockers, the task work set, and passive `COMMIT`,
`TAG`, `REMOTE`, and `CUT` values.

`Enter` cuts a clean planned release. When open critical questions block it,
the first `Enter` arms a forced cut and the second records it; moving the
selection disarms. Cut releases keep the page but drop the cut hint. Below 80
columns one card is shown and `Tab` toggles list and detail. Release declaration
and metadata editing stay on CLI/MCP.

### Project profile and files

`Space p` opens `DESCRIBE` over the dimmed page. `DESC` is a Markdown field box;
`Ctrl+P` previews the rendered document in the same card, and `Ctrl+P` returns
to the draft with the caret intact. `Ctrl+S` saves from either mode and `Esc`
cancels. Errors stay in the card.

`Space f a` opens `ADD FILE` with a `PATH` field, a `MATCHES`
sheet, and an optional `CAPTION`. Completion reads one directory at a time;
typing queries the current directory, `Tab`/`Enter` completes (directories
append `/`, files fill the path and move focus to the caption), `Esc` closes the
sheet then the card, and `Ctrl+S` saves. Default ignores and the nested
`.gitignore` chain filter suggestions, but a typed path always resolves; ignored
and dot entries appear when the typed segment names them. Symlinked directories
are not descended. Relative paths are resolved against the project root before
the attachment service copies the file. A successful upload closes the card and
selects the new row in `FILES`.

`Enter` on a project-owned file opens the `ATTACHMENTS` drawer as a centered
card over Glance, listing the project-owned files with the chosen row selected.
The card carries the same list, detail, reader, and system-open grammar as the
task drawer: `TYPE`, `SIZE`, `PREVIEW`, `OPEN`, `CAPTION`, `URI`, and `PATH`;
`Enter` opens the text, Markdown, or raster reader; `o` opens the stored file in
the system file manager; `Esc` returns from the reader and then closes the card.
Task-owned files continue to open the task's attachment drawer. Deleting,
renaming, editing captions, and uploading remain outside this card; project
upload stays in `ADD FILE`.

### Visual and accessibility rules

* One painted band (the header). Card bodies and unselected rows stay
  transparent; selected rows use the selection fill; focused cards are
  double-ruled with an amber name.
* State is a stamp with words. The active tab is bold, underlined, and amber;
  inactive tabs are muted. The tally is the only chart: one series, a block
  ramp, no series colours, gridlines, tooltips, or animation.
* `NO_COLOR` keeps every distinction through text, symbols, weight, underline,
  reverse video, and the double frame. Counts use tabular IDs and fixed label
  columns. The 60x12 frame remains truthful and usable.
* Mouse is an accelerator: clicks focus and select, clicking the selected row
  opens it, and the wheel moves the focused queue or scrolls a detail. Every
  pointer action has a keyboard equivalent.

### Claim Identity Display

`claimed_by` and its harness/model/session fields are self-reported audit
metadata. The TUI must present them as hints, not facts, for example:

```text
Claimed by: claude (Claude Code)  [self-reported]
```

Models and distilled variants may identify themselves incorrectly. The UI must
not imply that the claimant string is an authenticated identity.

## 8. Implementation Phasing

The phase entries below record implementation history. Later entries and the
current contracts above supersede earlier descriptions where behavior changed;
the phase labels are historical and do not prescribe how agents plan work.

### P0 — Self-Hosting Ledger

Status: complete as of 2026-10-30.

Goal: Dyad can register a repository and track its own P0 work through a
headless CLI and MCP loop.

Included:

* project registration and cwd-based resolution
* flat task lifecycle with nullable `parent_id`
* advisory claim metadata
* CLI `add`, `list`, `claim`, and `update`
* MCP `list_tasks`, `start_task`, and `update_task_status`
* central SQLite storage in XDG paths

Deferred to P1+:

* structured acceptance criteria and path scopes (§4.1)
* task tree rendering and hierarchy navigation (§4.1, §7)
* ADRs and open questions (§4.3, §4.5)
* partial execution and completion ratios (§4.4)
* attachments, captions, and FTS5 (§4.6)
* releases, Git metadata, and export/import (§4.7, §5)
* full MCP tool contract (§6)
* Bubble Tea/Lipgloss TUI (§7)

### P0.1 — Complete task management surface

Status: implemented 2026-10-30.

Added:

* CLI `task add` alias `create`, `task edit`, and leaf-only `task delete`.
* MCP `create_task`, `update_task`, and `delete_task`.
* CLI bulk forms and the then-current MCP batch tools with per-item results and
  partial success. MCP later removed its batch task tools; see P3.19.
* Metadata updates never change lifecycle status, claim metadata, or the last
  status summary. Delete rejects tasks with children.
* `dyad --uninstall` removes the running binary and optionally the entire XDG
  config directory. It confirms binary removal and config clearing separately;
  `--clear` skips only the config prompt.

### P1.1 — Structured task context

Status: implemented 2026-10-30.

Added:

* Tasks persist `path_scopes` and ordered acceptance criteria with `text` and
  `satisfied` fields.
* Path scopes are relative, forward-slash normalized, deduplicated, and reject
  absolute paths, home-relative paths, and `..` traversal. Glob matching against
  repository files is deferred to execution-bundle and ADR work.
* CLI `task add/edit` accepts repeatable `--path-scope` and `--acceptance`
  flags, plus `--clear-path-scopes` and `--clear-acceptance`.
* MCP create/update tools and legacy bulk task tools accept `path_scopes` and
  `acceptance_criteria`; task views always include both arrays.
* Structured context is stored in additive `task_path_scopes` and
  `task_acceptance_criteria` tables. Task create, update, and delete keep those
  rows consistent.
* Existing tasks without structured context render empty arrays.

### P1.2 — Task execution bundle

Status: implemented 2026-10-30.

Added:

* CLI `dyad task bundle TSK-n` and MCP `get_task_execution_bundle` return the
  requested task, its parent when present, and direct children ordered by task
  ID.
* Bundles include the full task view: description, path scopes, acceptance
  criteria, status, timestamps, and advisory claim metadata.
* Both adapters expose the same structured bundle. Each bundle also carries a
  deterministic Markdown rendering for direct prompt use.
* MCP returns the Markdown as text content alongside structured JSON.
* ADRs, open questions, and attachments remain deferred to later P1 milestones;
  the bundle contract is additive so those sections can be added without
  breaking existing fields.

### P1.3 — Architectural decision records

Status: implemented 2026-10-30.

Added:

* Decision records with title, background context, ordered options considered,
  chosen decision, expected consequences, path scopes, and timestamps.
* Lifecycle: `proposed` -> `accepted` or `rejected`; `accepted` -> `superseded`.
  Accepted decision content is immutable. Supersession links both the old and
  replacement records in one transaction.
* Decisions remain project-wide records. Tasks may explicitly reference accepted
  decisions; path scopes do not infer decision relevance (DEC-98).
* CLI `decision add`, `list`, `show`, `accept`, `reject`, and
  `supersede --by DEC-n`.
* MCP `record_decision`, `list_decisions`, `get_decision`,
  `update_decision_status`, and `supersede_decision`.
* SQLite `decisions` and `decision_path_scopes` tables with additive migration.

### P1.4 — Contextual open questions

Status: implemented 2026-10-30.

Added:

* Questions with text, background context, priority (`low`, `medium`, `high`,
  `critical`), status (`open`, `resolved`), task anchor, and path scopes.
* Task anchors must exist, belong to the same project, and are validated at
  creation time.
* Resolving a question creates and accepts an ADR using the question text as
  the title, the question context, supplied decision and consequences, and the
  question path scopes. The question then records the resolution decision ID
  and resolution timestamp.
* Open questions can be anchored to a task or release, or scoped to paths.
  Bundle matching uses task or release anchors first; otherwise it matches
  intersecting path scopes. Only unanchored questions without path scopes are
  project-wide (DEC-97).
* CLI `question add`, `list`, `show`, and `resolve`.
* MCP `raise_open_question`, `list_questions`, `get_question`, and
  `resolve_open_question`.
* SQLite `questions` and `question_path_scopes` tables with additive migration.

### P1.5 — Bundle context injection

Status: implemented 2026-10-31.

Added:

* Decisions are project-wide ADRs and remain in the project decision log. Task
  bundles include only explicitly referenced decisions, not inferred matches.
  Each reference preserves its original DEC-n and resolves the current accepted
  decision through the supersession chain (DEC-98).
* Bundles include open questions anchored to the task or its release; those
  anchors take precedence over path scopes. Unanchored scoped questions match
  intersecting task scopes, including glob intersections; unanchored unscoped
  questions are project-wide (DEC-97). Literal parent paths include descendants.
  Priority is displayed but does not filter inclusion.
* Bundles add a `questions` array. Markdown adds an `## Open questions` section
  that renders question text, priority, task or release anchor, and context.

### P1.6 — Partial execution tracking

Status: implemented 2026-10-31.

Added:

* Tasks carry `completion_ratio` between $0.1$ and $0.9$ and a
  `partial_reason_decision_id`. Both are optional; a ratio outside the range,
  including a complete `1.0`, is rejected as invalid input.
* A partial ratio without a decision requires a remaining-work summary in the
  same request. An optional reason decision must exist, belong to the task's
  project, and be `accepted` (DEC-96).
* A reason decision without a ratio is rejected. Status updates that omit the
  ratio keep the existing tracking, and transitions to `done` or `cancelled`
  clear it.
* CLI `dyad task update --completion-ratio` and `--partial-reason`.
* MCP `update_task_status` accepts `completion_ratio` and
  `partial_reason_decision_id`; task views expose both fields.
* Execution bundle Markdown renders `Completion ratio` and `Partial reason`
  lines when tracking is present.
* SQLite `tasks.completion_ratio` and `tasks.partial_reason_decision_id`
  columns through additive AutoMigrate.

### P1.7 — Read-only TUI shell

Status: implemented 2026-10-31.

Added:

* `dyad tui` opens a full-screen Bubble Tea v2 / Lipgloss v2 dashboard for the
  project resolved from `$PWD` over a single database connection. Non-terminal
  stdout is rejected with `dyad tui requires a terminal`.
* Read-only: the tree carries task IDs and titles only; the inspector shows the
  selected task's canonical status, completion tracking with its partial reason,
  claim metadata, path scopes, acceptance criteria, and the accepted decisions
  and open questions already matched by `bundle.Build`. The shell exposes no
  mutation command.
* Claim identity renders as a hint, never as an authenticated fact:
  `Claim: agent-a (omp, deepseek-v4.1-flash) [self-reported]`. The session ID is
  never displayed.
* Layout: a tree card and an inspector card side by side at 80 columns or more,
  separated by a one-column gutter; one card toggled with `Tab` below that; below
  60x12 the shell shows a centred `terminal too small: need 60x12` with the
  current size instead of a broken frame.
* Selection is a filled row with a `▌` tab in the focused card and an underline
  in the other, so `NO_COLOR` keeps meaning.
* A reload shows a Braille spinner in the header and inspector scrolling eases
  toward its target; ticks stop when idle. `DYAD_NO_MOTION=1` disables both and
  `DYAD_NO_MOUSE=1` disables mouse capture.
* Keys, mouse targets, and environment switches are documented once in
  `README.md` §4. Golden frames pin the 80x24, 60-column, and too-small layouts;
  `Update` is tested as a pure state transition.
* Visual system: the docket desk. Every panel is a card with its name set into
  the top edge: the card that owns the keyboard is double-ruled in docket amber,
  the others are rounded and muted. Card bodies never paint their background;
  the one-row header bar is the only full-width band, and insets, stamps,
  selected rows, field wells, and meter tracks paint only their own cells. Two
  data colours do real jobs: motion teal for work in motion and held coral for
  work waiting on the human, with docket amber for focus and attention. State
  is a filled chip that always reads as words (`IN PROGRESS`, `REVIEW`,
  `BLOCKED`, `PARTIAL 60%`, `PROPOSED`). The palette swaps for light terminals
  and drops to attributes, text, stamps, and the double frame under `NO_COLOR`.
* The tree card's right edge carries the idle meter from 88 columns (eight
  cells) and 100 columns (ten cells): a shared scale whose span labels the card's
  top edge (`IDLE 0 · 20m`), each claim window drawn from `claimed_at` to the
  last movement and extended to now while in progress, as a left-aligned bar of
  `━` glyphs on an inset track whose length is the window. One separator cell
  and a faint `│` stand between the titles and the meter. The duration scale
  floors at fifteen minutes and every bar keeps two cells, so fresh claims still
  read. Below 88 columns the meter collapses before titles lose room.
* The inspector is a case-file card named in its top edge after the selected
  record (`TSK-2  OAuth middleware`): a status stamp row with `PARTIAL` when
  delivery is partial, one blank row, `CLAIM` with an indented
  `[SELF-REPORTED]`, `WINDOW` (`claimed 42m ago · moved 6m ago`), `PARENT` when
  present, one hairline, and unnumbered uppercase sections.
* The header bar reports ledger freshness, tasks in flight, tasks held, and the
  record count as stamps that drop from the end when the line is narrow; a
  reload shows a spinner in the bar instead, and a load failure a coral stamp.
* Narrow trees reserve a state column (`open`, `active`, `review`, `blocked`,
  `done`, `cancelled`), so state never hides behind the pane toggle. Blocked
  work marks `!` and review marks `?`. The focused card's selection is a filled
  row starting at its `▌` tab; the unfocused card's selection is underlined.

### P1.8 — TUI task and context editing

Status: implemented 2026-10-31. Supersedes the read-only command surface of
P1.7. Revised 2026-11-01: task create/edit moved from the inspector to a
centred modal with boxed textbox, select, and textarea fields.

Added:

* `Space t n` and `Space t e` open the task form as a modal card centred over the live deck,
  which fades behind it. The card is `width-4` below 80 columns and `width-12`
  at 80 and over, clamped to `50..84`; its height settles to what its fields
  need, leaving deck rows above and below where the terminal allows. The header
  and footer stay put. Fields are boxed in the order title, parent, path scopes,
  acceptance criteria, and description:
  `TITLE` is a single-line textbox whose right edge carries `REQUIRED`;
  `PARENT` and `SCOPES` are select boxes with a right-aligned `▾` that turns
  `▴` while open; `CRITERIA` and `DESC` are textareas, with one criterion per
  line (`[x] text`, `[ ] text`; semicolons are still accepted from a paste).
  The criteria field is checklist-aware: the first typed character seeds
  `[ ] `, `Enter` starts the next unchecked item, `Ctrl+T` toggles the item
  under the caret, `Backspace` on a lone item removes it, and empty items are
  dropped on save.
  The focused box is double-ruled with an inset value well and one reverse-video
  caret; unfocused boxes are rounded and truncate with `...`. `Tab` and
  `Shift+Tab` move between fields, and the card scrolls to keep the focused box
  in view while its top edge reports `position/total`. `Enter` saves from a
  textbox or select; in a textarea it adds a line (the next unchecked item in
  `CRITERIA`) and `Ctrl+S` (or `Ctrl+Enter`) saves. `Esc` cancels, and
  validation errors stay in the form as `! message`.
* `PARENT` is a searchable single-select instead of free text. `Space` opens
  it; typing opens it with the typed filter. Options are the project's tasks as
  `ID  title`, matched by ID or title, excluding the task being edited and its
  descendants so the picker cannot propose a cycle. A `no parent` row clears
  the field and stays pinned first only while the filter is empty. The sheet
  uses the same geometry as `SCOPES`: a nested card named `PARENT`, an inset
  filter row, at most five option rows, a filled highlighted row with the `▌`
  tab, and a `position/total` report in its edge. `↑`/`↓` move, `Enter` selects
  and closes, and `Esc` closes without changing the field. The sheet may use the
  modal's content height, so five options stay visible at the 60x12 floor while
  the modal scrolls behind it; a flat inset is the defensive fallback below four
  content rows. The chosen value renders in the field as `ID  title`; an empty
  value reads as muted `none`.
* `SCOPES` is a searchable multi-select instead of free text. `Space` opens it;
  typing opens it with the typed filter. The options are unique path scopes
  already used by the project's tasks, decisions, and questions, plus the
  current selection; task rows are never listed. The picker opens as a nested
  sheet named `SCOPES` inside the modal: an inset filter row and at most five
  option rows, reporting `position/total` in the sheet's edge when it scrolls.
  The highlighted row is filled and carries the sheet's `▌` tab, which reads as
  reverse video under `NO_COLOR`. The sheet may use the modal's content height,
  so five option rows and the filter's `position/total`, `loading`, or
  `! catalog` report stay visible at the 60x12 floor while the modal scrolls
  behind them; a flat inset is the defensive fallback below four content rows
  and is fill-only. Typing filters the list;
  `↑`/`↓` move, `Enter` toggles the highlighted scope or adds the typed value
  when it is not an exact known scope, and `Esc` returns to the form. Selected
  scopes use `[x]`, unselected `[ ]`, and the cursor row is reverse video.
  Decision and question scopes arrive from the catalog in a `tea.Cmd`; task
  scopes are available immediately. While that load is in flight the filter
  line shows `loading`; if it fails it shows `! catalog` and the picker keeps
  working from task scopes and typed values.
* `Space t s` opens a status picker restricted to the transitions the domain allows,
  with an optional summary. Terminal targets (`done`, `cancelled`) require a
  second `Enter` after an in-place warning, so an accidental keypress cannot end
  a task. Partial tracking is preserved for non-terminal statuses and cleared by
  terminal statuses, matching `task.UpdateStatus`.
* `Space t c` records the configured self-reported claim identity on the selected task; `Space t u` forcibly unclaims.
  The dashboard takes `$USER` as the label and `dyad tui` as the harness; the
  claim card keeps the `[SELF-REPORTED]` marker. Competing claims and
  terminal-task conflicts use the same service rules as the CLI and MCP.
* `Space d` and `Space q` toggle the decisions and questions drawers. Each drawer shows a
  record list above a hairline and the selected record's full context below it;
  `j`/`k` move the selection, `g`/`G` jump to the ends, `PgUp`/`PgDn` scroll the
  detail independently, and `Esc` closes the drawer. Questions default to open,
  ordered by critical-to-low priority and newest first within a priority.
  Decisions default to all statuses, ordered proposed, accepted, rejected, then
  superseded, newest first within each status. `f` opens status filters and `s`
  opens sort choices in either drawer; `j`/`k` choose, `Enter` applies, and
  `Esc` returns to the list. Questions can filter open, resolved, or all and sort
  by priority, newest, or oldest. Decisions can filter each status or all and
  sort by lifecycle, newest, or oldest. Drawers are browse-only in this phase.
  Drawer records come from the project services, not the execution bundle, so
  proposed and resolved records remain available.
* A parent whose status is `done` starts folded, so a finished phase does not
  crowd open work. `h`/`l`, `Enter`, and the disclosure marker expand it, and
  that explicit expansion is remembered for the session until the parent is
  folded again. Every other status, including `cancelled`, starts expanded;
  search keeps expanding every matching branch regardless.
* Each task tile adds a folio row between the claim row and the bottom edge:
  acceptance progress (`ACCEPT 2/4`), `PARTIAL 60%` in amber, the release
  (`REL-2`), and the scope count, with `MOVED 4h` right-aligned from
  `UpdatedAt`. Fields the record does not carry are absent; fields that do not
  fit drop whole from the right. At the 60x12 floor the row yields so two
  tiles still fit. The visible stack fills the card: when the list continues
  past the window, the rows the tiles leave over are dealt evenly into the
  separators so the final tile sits on the card's bottom edge; a list that ends
  inside the window keeps at most one row per separator and leaves the rest
  empty.
* `Space v f` replaces the tiles with the `FILTER` card: `STATUS`, `OWNER`, `RELEASE`,
  and `CRITERIA`, each opening a checkbox sheet with live counts. Values are OR
  within a facet and AND across facets and the text query; counts follow the
  other facets and the query. `Enter`/`l` opens a facet, `space` toggles,
  `x` clears, `h`/`Esc` returns to the facet list, and `Esc` closes. With
  filters applied and the card closed, one plain row above the tiles names the
  active values and the `matched/total` count; `Esc` on the tree clears them.
  Matching tasks keep their ancestors, and every branch expands while filters
  are active.
* `/` gives the tree a live search line matching task IDs and titles. Matching
  tasks keep their ancestors visible and the tree expands while a filter is
  active. `Enter` applies the filter, `Esc` clears it, and `q` types instead of
  quitting while the line owns the keyboard. Search is project-local; global
  FTS5 search arrives with P1.9a.
* Every mutation runs in a `tea.Cmd` through the TUI's `Editor` port, which the
  composition root implements with the feature services. A successful write
  reloads the ledger and keeps or selects the affected task; a failed write
  stays in the open form or surfaces on the inspector as `! message`.
* `Space` replaces the footer hint row with the contextual key index:
  `KEYS` or the open group, then `key label` pairs separated by ` · `, with
  `esc close` right-aligned. Group keys descend (`t`, `f`, `v`); leaf keys run
  immediately (`d`, `q`, `r`, `p`). `h`/left goes back, `Esc` closes, and
  `Space` or `?` opens the full reference. Actions that do not fit drop from
  the end; `esc close` never does. `?` lists every key by activity in a centred
  card, one to three columns, and scrolls with `j`/`k` and `PgUp`/`PgDn`. The
  index row, the full reference, and the normal footer hints read from one
  binding registry.
* Footer hints follow the active surface (tree, inspector, task modal, status
  picker, drawer, search) and drop from the end to fit the width; while the
  key index is open the pending row replaces them.
  The tree shows `space keys`, `? all keys`, `/ search`, `tab pane`, and
  `q quit`; the inspector swaps in `j/k scroll`; Glance uses `enter open` and
  `tab queue`; Releases adds `enter cut` and `esc back`; question and decision
  drawers show `space keys`, `f filter`, `s sort`,
  `j/k move`, and `esc close`; their pickers show `j/k move`, `enter apply`,
  `esc back`. Attachment drawers show `space keys`, `j/k move`, `g/G ends`,
  `pgup/dn detail`, and `esc close`.
  The task modal lists `tab field`, `shift+tab back`, `enter save`, and
  `esc cancel`, swaps `enter save` for `enter newline` and `ctrl+s save` in a
  textarea, adds `ctrl+t check` to the criteria checklist, and lists
  `space pick` while a select is focused.
* Golden frames pin the new-task, criteria-textarea, parent-picker, edit,
  status-picker, decision-drawer, question-drawer, and search surfaces at 60,
  80, 90, and 120 columns alongside the P1.7 frames, in colour and monochrome.
  `Update` remains a pure transition under test, and a teatest lifecycle drives
  create, status, claim, drawers, search, and quit through the real Bubble Tea
  program.

### P1.9 — Attachments and cross-project full-text search

Status: implemented 2026-11-01.

Added:

* Attachments are copied into the central
  `~/.config/dyad/attachments/proj_<id>/` directory. The database stores the
  original filename, absolute stored path, media type, size, caption, linked
  task, and project. Stored names are `random-original-name` so the directory
  stays inspectable.
* Text-like files (Markdown, plain text, JSON, YAML, TOML, source, SQL, and
  similar) contribute their first 1 MiB to the full-text index. Visual assets
  contribute their supplied caption. Unknown extensions are stored without
  indexed text.
* Upload validates that the task exists in the requested project and rejects
  directories. A failed metadata write removes the copied file.
* SQLite keeps one FTS5 `search_index` table shared by tasks, decisions,
  questions, and attachments. Triggers on all four tables keep it current for
  every write path; the table is seeded once when migrating a ledger written
  before search existed. Search splits input into letter, number, and mark
  terms, deduplicates them case-insensitively, and searches the first 16 as
  quoted prefixes joined by OR. Punctuation separates terms and FTS operators
  are ordinary text, not query syntax. BM25 ranks matches with extra title
  weight and deterministic ties. Empty input is invalid; input containing no
  searchable terms returns no results.
* `dyad search QUERY... [--kind task|decision|question|attachment] [--project
  PROJ-n] [--limit n] [--json]` searches every registered project by default
  and returns the project name, kind, record ID, title, and a bracketed
  snippet. MCP search also includes current status for tasks, decisions, and
  questions. `dyad attachment add TSK-n PATH [--caption text]`, `list [TSK-n]`,
  and `show ATT-n` manage stored files.
* MCP adds `search`, `attach_file`, and `list_attachments`. The execution
  bundle carries an `attachments` array and a Markdown `## Attachments`
  section with each `dyad://attachment/ATT-n` URI, media type, and caption.
  `get_task_execution_bundle` includes them.
* The TUI inspector renders an `ATTACHMENTS` section for the selected task
  with ID, filename, media type, and caption. The shell's `/` search stays
  project-local; P1.9a adds the in-shell finder and attachment drawer.
* Tests cover attachment copying and failure cleanup, text and caption
  indexing, repository round-trips, trigger reindexing, kind and project
  filters, snippets and limits, CLI output, MCP tools, bundle rendering, the
  inspector section, and an end-to-end CLI flow across two projects.

Deferred:

* Automatic multimodal caption generation. Captions are caller-supplied.
* Attachment deletion. Export/import now carries task-owned and
  project-owned files.

### P1.9a — TUI finder and attachment drawer

Status: implemented 2026-11-01.

Added:

* `Ctrl+F` opens a `FIND` card in the inspector with an inset query strip, a
  ranked FTS5 result list, and the selected result's detail. Results read as a
  family chip (`TASK`, `ADR`, `ASK`, `FILE`), project name, record ID, and
  title; the detail shows `PROJECT`, `MATCH`, `TITLE`, and `KIND`. The card
  edge reports the live result count, `searching`, or a failure.
* Search runs on every query change with a generation counter, so a slower
  answer from an older query never replaces the current one. Empty query,
  loading, error, and no-match states each carry their own copy.
* `Enter` opens a task result in the current project, selecting it in the tree
  and loading its bundle. A task from another project states the owning project
  and stays put; decisions, questions, and files stay inspectable but
  read-only. There is no implicit project switch.
* `/` remains the project-local tree filter, so the two search scales stay
  distinct.
* `Space f t` opens an `ATTACHMENTS` drawer for the selected task. Rows carry a
  `TEXT`, `DATA`, `IMAGE`, or `FILE` chip, the attachment ID, and the filename;
  the detail shows `TYPE`, `SIZE`, `PREVIEW`, `OPEN`, `CAPTION`, `URI`, and
  `PATH`. The drawer refreshes from the task bundle and an empty list names the task and prints
  `dyad attachment add TSK-n PATH`.
* Keys, footer states, mouse wheel behavior, and the inspector card layout
  cover the finder and the attachment drawer at the 60x12 floor and in
  `NO_COLOR`. Finder results use quiet family chips; selection uses the
  existing fill, tab, and underline vocabulary.
* Goldens pin the finder at 120x30, 80x24, 60x24, and 60x12, its empty and
  no-match states, and the attachment drawer at 120x30, 80x24, and 60x12 with
  an empty state, in colour and monochrome where the palette carries meaning.
  `Update` tests cover live queries, stale-result rejection, current-project
  navigation, read-only results, drawer refresh, and empty teaching copy.

Deferred:

* Uploading or deleting task attachments from the shell. Project-owned file
  upload landed in P1.11; task upload and attachment deletion remain deliberate
  CLI/MCP actions.
* Opening a task from another registered project without changing the shell's
  project context.

### P1.10 — Releases and Git metadata

Status: implemented 2026-11-01.

Added:

* Release milestones with a project, name, unique version tag, passive
  `git_commit`, `git_tag`, and `git_remote_url`, and a `planned` -> `cut`
  lifecycle.
* Tasks carry one optional `release_id`; questions carry one optional
  `release_id`. Both associations validate the release exists in the same
  project. `list_tasks` and `list_questions` accept a release filter.
* Release execution bundles include the task's release ID, and a question
  anchored to that release joins the task's open-question matches. A
  release-only question without a task or path anchor is not injected
  project-wide.
* `cut_release` refuses while any open critical question is tagged to the
  release or anchored to a task assigned to it. The error names the blocking
  question IDs. `force` overrides and records `forced` plus the cut timestamp;
  `get_release` reports current blockers whether the release is planned or cut.
* Git metadata is caller input. Dyad never executes Git commands; the CLI and
  MCP supply the same fields, and the TUI cuts with the stored values.
* CLI `dyad release declare|list|show|cut`, plus `--release` on task
  add/edit/list and question add/list.
* MCP `declare_release`, `list_releases`, `get_release`, and `cut_release`,
  plus `release_id`/`clear_release` on task tools and `release_id` on question
  tools.
* SQLite `releases` table, `tasks.release_id`, and `questions.release_id`
  through additive AutoMigrate, with the guardrail query joining questions to
  release-assigned tasks.
* Tests cover declaration, guarded cuts, forced overrides, Git metadata,
  repository round-trips, task and question association, release filtering,
  CLI output, MCP tools, bundle injection, and the critical-question query.

Deferred:

* Release declaration and metadata editing in the shell. The P1.11 page cuts
  and arms existing milestones; declaration remains CLI/MCP.
* Release grouping for ADRs independent of tasks. Decisions reach a release
  through the tasks they govern in this phase.
* Arbitrary deferred-trigger question rules other than release anchors.

### P1.11 — Glance and project profile

Status: implemented 2026-11-01.

Added:

* Routed pages: `Glance` is the initial page; `2` opens the Docket and `1`
  returns; `3` opens the Releases page and `Esc` returns to its origin. Page
  switches close overlays and preserve the tree selection, release selection,
  and local tree query. Entering Glance refreshes the ledger.
* `internal/glance` derives the open-task, open-question, release, and file
  rankings, the fourteen-day local intake window with per-family counts and
  peak, and the `OPEN`/`ACTIVE`/`HELD`/`DONE` band from real timestamps.
* The Glance deck: a cover with rendered Markdown and the status band, an
  activity tally, and four ranked queue cards at wide sizes; one `LEDGER` card
  with a tab strip at compact and narrow sizes; only the tab strip at the
  floor. The queues show five rows and scroll the full list. Every row opens
  its record in the owning surface.
* Project profile: the `projects` table gains a Markdown `description`; the
  shell edits it in a modal with a rendered preview. Project-owned attachments
  use a nullable `attachments.task_id`; the shell adds project files through a
  path-completion picker and opens a read-only file detail. Task attachment
  upload stays on CLI/MCP, and project file deletion/renaming/caption editing
  and in-shell file opening are deferred. Project descriptions are not indexed
  in FTS.
* `internal/pathcomplete` completes one directory at a time from the project
  root, with a curated default ignore set and the nested `.gitignore` chain
  (last match wins, negation supported). Typed paths always resolve; ignored
  and dot entries appear only when explicitly named; symlinked directories are
  not descended; directory listings are cached by mtime and requests are
  cancellable. No repository-wide index or new dependency.
* CLI `dyad project show|describe|attach`; MCP `get_project`, `update_project`,
  and optional `attach_file.task_id`; attachment views omit `task_id` for
  project-owned files. Export/import carries the project description and
  project-owned files. The attachments table migrates `task_id` to nullable
  with an explicit SQLite rebuild that preserves rows, indexes, and search
  triggers.
* The release drawer is replaced by the Releases page; the task page keeps the
  `REL-n` reference and the global `3` shortcut without a drawer hint.
* Goldens cover Glance and its tabbed/floor variants at 120x30, 100x28, 80x24,
  60x24, and 60x12 in colour, light, and monochrome, plus empty, loading, error,
  profile, preview, add-file, path-sheet, and file-detail states. Tests cover
  page routing and state preservation, queue actions, double-click opening,
  profile saves and previews, path completion and its ignore precedence,
  migration of a legacy NOT NULL attachment table, export/import round-trips,
  the release page's planned/blocked/armed/cut states, and the CLI/MCP surfaces.
  A teatest flow drives Glance, Docket, Releases, and the profile modal through
  the real Bubble Tea program.

Deferred:

* Indexing project descriptions in cross-project FTS (DEC-28).
* Uploading or deleting task attachments in the shell (DEC-29).
* Deleting, renaming, caption-editing, or opening project files from the shell
  (DEC-30).
* Declaring or editing releases in the shell. The page cuts and arms existing
  milestones only.

### P1.12 — Setup wizard

Status: implemented 2026-11-01.

`dyad` used to fail with `resolve project: not found` in an unregistered
repository. Setup is now a first-class command, and the same wizard runs before
the dashboard when a repository is not registered.

Added:

* `dyad setup` registers the repository, configures Dyad's MCP server in the
  agent CLIs it detects, installs the `dyad-planning` skill for those agents,
  and appends one Dyad section to `AGENTS.md`. Flags: `--yes`/`-y` takes the
  defaults without prompting, `--json` prints the report (progress and prompts
  then move to stderr), `--no-mcp`, `--no-skills`, and `--no-agents-md` skip
  those steps, and `--scope user|project` forces the MCP scope. Interactive
  steps require a terminal; without one the command fails with a hint to use
  `--yes`.
* Focused additive commands: `dyad setup mcp`, `dyad setup skills`, and
  `dyad setup agents-md` run only the named action. They reuse the action's
  scope, agent-selection, confirmation, reporting, and error behavior without
  registering the repository or running other setup steps. MCP and skills
  actions accept `--scope user|project`; skills also accepts `--skills` to
  select a subset. All three accept `--yes` and `--json`. The skills action
  selects its own scope, agents, and skills independently of MCP setup.
* `dyad setup update` refreshes Dyad MCP entries and shipped skills for
  supported, detected agents at the configured scope, without prompts. It
  replaces the marked Dyad section in `AGENTS.md` when present, preserving
  surrounding content. `--scope user|project` overrides the configured scope.
* Bare `dyad` and `dyad tui` run the wizard in an unregistered repository before
  opening the dashboard. Only an exact root-path match counts as registered, so
  a nested Git root inside a registered parent can register itself.
* MCP scope. `user` scope writes configuration every project of the agent can
  use; `project` scope writes repository-local configuration. Each run asks for
  the scope unless `--scope` or `config.toml` supplies one.
* Agents, in wizard priority order: `omp` (`.omp/agent/mcp.json`, project
  `.omp/mcp.json`, `$schema` on new files), `opencode` (its own CLI, probing
  `opencode.json`/`opencode.jsonc`), `claude` (its own CLI, probing
  `~/.claude.json` or `.mcp.json`), `codex` (`config.toml` `[mcp_servers.dyad]`,
  project `.codex/config.toml`), `pi` (`.pi/agent/mcp.json`, project
  `.pi/mcp.json`), `agy` (`.gemini/config/mcp_config.json`, user scope only),
  `cursor` (`.cursor/mcp.json`), `copilot` (its own CLI, project
  `.github/mcp.json` with `type = "local"`), and `zed`
  (`zed/settings.json` `context_servers`, user scope only). One `Agents to
  configure` multi-select lists every agent the scope supports: detected agents
  are preselected, a CLI missing from `PATH` stays listed and selectable with a
  `(not found)` label, and the field description states both rules. Deselecting
  every agent records `no agents selected for MCP configuration` and writes
  nothing; there is no separate configure or show-missing confirm.
* The MCP server command recorded in every agent file is the `dyad` on `PATH`,
  falling back to the running executable, so configuration stays valid after the
  binary moves.
* The `dyad-planning` and `dyad-migration` skills are installed for every
  selected agent at the chosen scope, on by default. The wizard offers both
  preselected and installs only the skills left ticked; `--skills` names a
  subset for non-interactive runs and is mutually exclusive with `--no-skills`,
  which skips the step. Deselecting every skill records `no agent skills
  selected` and writes nothing. The planning skill is a model-invoked Agent
  Skills playbook for meaningful tasks with outcome-based acceptance criteria.
  Additional tasks are created for independent ownership, persistent visibility,
  or a separate completion contract; parent relationships and title numbering
  are optional (DEC-95). Implementation steps may remain in the agent's plan. The
  migration skill inventories existing Markdown, attaches each source to the
  project, and ports decisions, releases, tasks, and open questions; task, ADR,
  and question records cite the source `ATT-n`, legacy IDs stay in task titles,
  and source files stay in place. Non-Claude agents use the universal
  `.agents/skills` layout (`~/.agents/skills` at user scope, `.agents/skills` at
  project scope), which omp, opencode, codex, pi, agy, cursor, copilot, and zed
  all discover. Claude Code documents no `.agents` alias, so it gets a second
  copy at `~/.claude/skills` or `.claude/skills`. Shared layouts are written once
  per run, so selecting several universal agents produces one file per skill.
  Each file is Dyad-owned: an identical copy reports `already_configured`, and
  stale content is replaced.
* Every step is idempotent and additive. JSON and JSONC files are patched in
  place, so comments, ordering, and unrelated members survive byte for byte;
  Codex `config.toml` gets an appended table and existing bytes are kept. A
  malformed file fails that agent only, is left untouched, and the run exits
  non-zero after the remaining steps complete. Re-runs report `already
  configured` and leave the files unchanged.
* `~/.config/dyad/config.toml` supplies the wizard defaults: `[setup]
  agents_md` (default true), `[setup] skills` (default true), `[setup]
  mcp_scope` (default `user`), and `[setup.agents.<id>] enabled`/`command`,
  where `enabled = false` hides the agent, `enabled = true` offers it even when
  its binary is missing, and `command` overrides detection.
* `AGENTS.md` gets the Dyad section once, delimited by `<!-- dyad:begin -->` and
  `<!-- dyad:end -->`; an existing `## Dyad` heading or the marker suppresses a
  second copy, and the existing bytes are kept as a prefix. The section tells
  the agent to load the `dyad-planning` skill before planning and names the
  phase/subtask/step ranges.
* `internal/setup` owns the rules (agent catalog, per-scope MCP and skill
  targets, JSONC and TOML merges, skill content, instructions detection) behind
  injected filesystem, process, and environment ports. `internal/cli` owns the
  prompts and the report. Tests cover candidate selection, exact-root status,
  JSONC comment preservation, TOML append, command failures, skill installation
  and refresh, instruction appending, CLI action dispatch and isolation, flags,
  and an end-to-end `--yes --json` run against a temporary home, PATH, and
  repository.

Deferred:

* Writing project-local MCP configuration for `agy` and `zed`, which document no
  such file, and granting Codex project trust or Claude project-server approval
  on the user's behalf (DEC-34). The wizard writes those files and reports
  success without touching trust or approval state.

### P3 — Attachment content over MCP

Status: implemented 2026-11-01.

Added:

* `internal/attachment` gains the read use case: `Service.Read(ctx, id,
  offset, limit)` resolves the record, opens the file through `os.OpenRoot`
  inside the attachment store so a traversal or escaping symlink fails, rejects
  non-regular files, caps a payload at 8 MiB, trims text pages to a complete
  UTF-8 rune, and returns the media type, size, truncation flag, and next
  offset. `ParseReference` accepts `ATT-n`, a bare number, or the full
  `dyad://attachment/ATT-n` URI.
* MCP registers the resource template `dyad://attachment/{id}` and advertises
  the project's existing attachments as static resources. `attach_file`
  registers each new file it stores and the SDK announces the list change.
* The `get_attachment` tool returns metadata plus `content` (text media),
  base64 `data` (binary media), or MCP image content (raster media), with
  `encoding`, `offset`, `returned_bytes`, `truncated`, and `next_offset` for
  paging.
* The MCP attachment view no longer carries the host path; the URI is the only
  reference an agent needs. The bundle Markdown keeps the URI.
* CLI `dyad attachment show ATT-n --content [--offset N] [--limit N]` writes
  the stored bytes to stdout from the same use case and reports truncation on
  stderr, so redirected output stays byte-exact. `dyad attachment path ATT-n`
  prints the stored path for a human. Every attachment-ID argument accepts the
  URI form.
* Tests cover text paging and rune boundaries, binary reads, traversal and
  symlink rejection, missing files, range validation, reference parsing, the
  MCP tool for text, paged, image, base64, and missing records, resource reads
  and listing, and the CLI content and path commands.

Deferred:

* `resources/list` is a boot snapshot plus self-stored files. A file added by
  another process while the server runs resolves through the URI template but
  appears in the list only after a restart; a dynamic list handler is the open
  choice (Q-4).

### P3.1 — Attachment revisions with delta storage

Status: implemented 2026-11-01.

Added:

* `attachments` gains `superseded_by_id`, `storage_kind`, and `delta_base_id`.
  `attachment.Service.Update` stores new bytes and supersedes the target in one
  repository transaction; `Service.Supersede` links two existing records.
  `Update` keeps the previous caption when none is supplied.
* Text revisions are stored as a gzip-compressed line delta when the patch is
  under 70% of the new content and the chain holds fewer than eight deltas.
  The codec splits lines with their terminators and emits copy and insert
  operations; every delta is applied and byte-compared before it is written, so
  any mismatch falls back to a full copy. Binary media always stores a full
  copy.
* `attachment.Service.Read` reconstructs a chain in memory, rejects a
  reconstructed length that disagrees with the recorded size, and bounds
  reconstruction depth. Paging, the 8 MiB cap, and UTF-8 rune trimming are
  unchanged.
* `List` returns current revisions unless `IncludeSuperseded` is set, so
  bundles, the TUI drawer, and search show one entry per logical file. `Get`,
  `Read`, and the `dyad://attachment/{id}` template still serve any revision.
* Search hides superseded revisions through a join on `attachments`; history is
  reachable by ID and URI but not by full-text query.
* Export materializes every revision to full bytes and carries `superseded_by`;
  import writes full rows and restores the link. Packs stay self-contained.
* CLI adds `dyad attachment update ATT-n PATH [--caption]`,
  `dyad attachment supersede ATT-n --by ATT-m`, and `list --all`. JSON and
  human output report `superseded_by`.
* MCP adds `update_attachment` and `supersede_attachment`, `list_attachments`
  gains `include_superseded`, and the attachment view reports `superseded_by`.
  A superseded revision leaves `resources/list` but keeps resolving.
* Tests cover delta encode/apply round trips and malformed streams, delta
  creation and snapshot cadence, binary fallback, corrupt delta rejection,
  supersession rules, repository transactions and list filtering, search
  exclusion, MCP update/supersede flows, CLI commands, legacy-schema migration,
  and export materialization.

Deferred:

* Deleting attachments, including superseded revisions, remains unimplemented (Q-5).
* A file stored by another process while the server runs still appears in
  `resources/list` only after a restart (Q-4).

### P3.2 — Harness-style attachment editing

Status: implemented 2026-11-02.

Added:

* `attachment.Service.Download(ctx, id, dir)` materializes any revision,
  including a superseded one, to `<dir>/ATT-n-<filename>` by streaming the
  paged reader and verifying the written length against the recorded size. The
  file is the caller's; the service never mutates stored bytes.
* MCP adds `download_attachment`, which writes into one temporary directory per
  server session, returns the path, filename, media type, and size without
  content, and removes the directory when `Server.Run` returns. No attachment
  bytes cross the JSON protocol.
* CLI adds `dyad attachment checkout ATT-n [--out DIR] [--json]`, which prints
  the materialized path; without `--out` it uses a fresh temporary directory
  that the caller owns.
* `attachment.Service.Update` keeps the attachment's filename and media type.
  The supplied path is only a byte source, so an extensionless scratch file
  cannot rename the attachment, change its media type, or disable delta storage
  and text indexing.
* `CreateRevision` supersedes only a row whose `superseded_by_id` is NULL and
  reports a conflict otherwise, so a writer branching from a stale revision
  cannot orphan another revision.
* Tests cover materialization of full copies, delta chains, and binary media
  larger than one read page; the invalid-input and missing-record paths; the
  MCP download-then-update flow with an extensionless upload; the repository
  conflict; and the CLI checkout output.

Deferred:

* Whole-document inline writes (`content` on `update_attachment`) and append are
  not part of this phase; the file path remains the write path for a complete
  new copy (DEC-43).
* A client without filesystem access to the server can read over MCP but cannot
  edit, because both `download_attachment` and `update_attachment` exchange
  paths. That is the documented contract of the write path, not a defect
  (DEC-43).

### P3.3 — Per-project numbering

Status: implemented 2026-11-02.

Added:

* `tasks`, `decisions`, `questions`, and `releases` gain a `number`
  column, unique per `(project_id, number)`. Allocation is
  `MAX(number)+1` inside the same transaction as the insert, so SQLite's
  single writer serializes it and the unique index is the backstop.
* Existing rows keep the identifier they were published under: the
  backfill sets `number = id`, and the unique indexes are created after
  it. Renumbering by creation order would silently repoint every `TSK-n`
  citation in ADRs, bundles, and transcripts, so a project with history
  continues from its highest number while a project with no rows starts
  at `1`. The migration is idempotent and transactional.
* `core` gains `TaskNumber`, `DecisionNumber`, `QuestionNumber`, and
  `ReleaseNumber` with `TSK-n`/`DEC-n`/`Q-n`/`REL-n` formatting and
  parsing. The old ID types remain the internal keys.
* CLI and MCP parse a public number and resolve it through a
  project-scoped `GetByNumber`: `dyad task claim TSK-1` and
  `start_task` both act on the record that `TSK-1` names in the resolved
  project. An unknown number is `ErrNotFound`.
* Views, the execution bundle, search rows, the TUI, and snapshots format
  the stored number. Domain models carry the numbers of the references
  they display (parent, release, partial-delivery decision, resolution
  decision, blocker question, owning task), populated by the repository
  from bulk lookups, so no adapter prints an internal key.
* Attachments keep the global `ATT-n` and their `dyad://attachment/ATT-n`
  URI; the attachment view reports the owning task's project number.
* Export writes public numbers. Import preserves them and resolves
  conflicts through the existing strategy: `upsert` updates the record
  that owns the number, `skip` leaves it, and `overwrite` replaces the
  graph first. Internal keys are always allocated locally.
* Tests cover per-project allocation across two projects, `GetByNumber`,
  stable numbers after deletion, the legacy backfill and its unique
  guard, two-project CLI resolution, and the import number rules.

Deferred:

* Attachment numbers stay global because the URI is a cross-project
  handle; a project-local attachment number would require a
  project-qualified URI and break every cited `dyad://attachment/ATT-n`
  (DEC-45).

### P3.4 — Build version reporting

Status: implemented 2026-11-02.

Added:

* `internal/version` declares `Version`, `Commit`, and `Date`, overridden
  at link time with `-X`. `Current()` prefers those values, falls back to
  the module build info (`Main.Version` without its `v`, `vcs.revision`,
  `vcs.time`), and reports `dev` when neither source supplies a version.
* `Info.String()` renders `0.2.0 (commit abc1234, 2026-11-02)`, shortening
  a full revision and the RFC 3339 timestamp to the calendar day.
* CLI adds `dyad version` (human), `dyad version --json`
  (`version`, `commit`, `date`, `go`), and `dyad --version` through
  Cobra's version template. The app resolves the identity once and passes
  it into the command tree.
* The MCP server reports the plain `Version` in its implementation info
  instead of the hardcoded `0.1.0`.
* `scripts/install_local.sh` stamps the version from
  `git describe --tags --always --dirty` with the leading `v` stripped,
  the short `HEAD`, and the UTC build time.
* Tests cover the resolution fallback, the render shapes for version-only
  and full identities, the CLI text and JSON output, and `--version`.

Deferred: none.

### P3.5 — Attachment hard delete

Status: implemented 2026-11-02.

Added:

* `attachment.Service.Delete` removes an attachment's metadata and bytes.
  Granularity follows storage: a non-text revision is a full copy, so it is
  deleted alone and the chain is relinked (predecessor → successor);
  deleting the current revision clears its predecessor's successor so that
  revision becomes current. A text revision is a delta over its base, so
  deleting any text revision removes the whole chain.
* `attachment.Repository.DeleteRevisions` deletes the chosen rows and
  applies relinks in one transaction. Payload files are removed afterwards
  through `os.OpenRoot` containment; a failed removal reports the orphan
  instead of restoring metadata.
* FTS triggers drop the deleted revisions from search, and the MCP server
  unregisters each deleted resource.
* MCP adds `delete_attachment`, returning the removed identifiers and the
  revision that is now current. CLI adds
  `dyad attachment delete ATT-n --yes [--json]`, which refuses to run
  without the confirmation flag.
* Q-5 is resolved by DEC-54, which replaces DEC-41's statement that
  deletion remains out of scope; the rest of the revision model stands.
* Tests cover text-chain deletion from any revision, non-text deletion of a
  middle revision and of the current revision, payload removal, the FTS
  cleanup, the repository relink transaction, the MCP tool, and the CLI
  confirmation and output.

Deferred: the TUI stays read-only (DEC-6); a tombstone or soft delete would
need its own decision (DEC-54).

### P3.6 — Task listing facets in MCP

Status: implemented 2026-11-02.

Added:

* `task.OwnerFilter` and `task.CriteriaFilter` carry the shared comparison
  semantics for claim ownership (`unclaimed`, `claimed`, `mine`, `stale`)
  and acceptance-criteria state (`unmet`, `met`, `partial`), plus
  `task.UnreleasedRelease`. `ParseOwnerFilter` and `ParseCriteriaFilter`
  validate case-insensitive values and return `ErrInvalidInput` otherwise.
* `task.ListInput` gains `UnassignedRelease`, `Owner`, `Claimant`, and
  `Criteria`. `Service.List` applies these facets after the repository read
  with `core.Clock` deciding stale claims; `ReleaseID` and
  `UnassignedRelease` together are invalid input. The repository still reads
  project and status only.
* MCP `list_tasks` accepts `owner`, `criteria`, `agent_id`, and
  `release_id=unreleased`. `owner=mine` compares the claim label with
  `agent_id`, defaulting to the MCP client name as `start_task` does.
* The TUI tree parses its facet keys into the task types and calls the
  shared matchers instead of keeping duplicate predicates, so Docket facets
  and MCP filters cannot drift.
* DEC-57 records the shared-vocabulary decision.

Deferred: the CLI `task list` does not expose the new facets; it can adopt
the same `ListInput` fields later (DEC-57).

### P3.7 — Rich text attachment reads in MCP

Status: implemented 2026-11-02.

Added:

* `attachment.Service.MarkdownSections` parses ATX headings outside fenced
  code blocks, assigns GitHub-style slugs with `-1`, `-2` suffixes for
  duplicate titles, and computes each section's span through the line before
  the next heading of the same or higher level. The parse is cached per
  immutable revision and evicted by hard delete.
* `attachment.Service.ReadRanges` accepts ordered `RangeInput` values. Any
  text media resolves 1-based inclusive line ranges, with `end_line`
  defaulting to `start_line`; Markdown also resolves a section id or
  case-insensitive heading title. Ranges are capped at `MaxReadLimit`, reject
  mixed section/line input, and reject non-text media.
* MCP `get_attachment` returns the section table of contents for Markdown by
  default and no content. `offset`/`limit` still page the bytes, and the
  `dyad://attachment/{id}` resource still returns the whole document.
  `read_in_ranges` returns one `Ranges` entry per requested range with its
  resolved span and content; `mode` reports `sections`, `ranges`, `content`,
  `image`, or `base64`.
* The section index is process-local: a restarted MCP server reparses on
  first use, and a hard delete evicts the cached revision.
* DEC-59 records the read contract.

Deferred: setext headings are not indexed, and the CLI keeps byte paging and
`--content`; richer CLI range selection can reuse the same service methods
later.

### P3.8 — Rich attachment reader in the TUI

Status: implemented 2026-11-02.

Added:

* `attachment.Service.Preview` reads a bounded text window (256 KiB by
  default), returns the full size and truncation flag, and parses Markdown
  sections from that window so their line spans always address the bytes the
  reader holds. `attachment.TextLines` exposes the same line boundaries for
  the shell.
* The attachment drawer gains a reader state. `Enter` loads a text attachment
  through a `tea.Cmd`; the card edge becomes `ATT-n  filename`, the right
  label reports `TEXT nL`, `MARKDOWN n/m`, `TOC n/m`, or `!`, and `Esc`
  returns to the list before a second `Esc` closes the drawer.
* Markdown renders through the existing glamour stylesheet as a whole
  document. The body is rendered heading-by-heading in document order so a
  ToC jump never repeats a parent's subtree; the selected section's body
  offset drives the scroll window. A ToC rail takes 18-26 cells beside the
  body at 60+ content cells; below that `t` opens a full-width contents mode
  and `Enter` returns to the selected section. `h`/`l` move section, `j`/`k`
  scroll, `g`/`G` jump, and `PgUp`/`PgDn` page. Scrolling keeps the ToC
  selection on the section at the top of the body.
* Plain text and code wrap with a five-cell muted line-number gutter and
  preserve indentation. A truncated window appends a muted note with the
  loaded and full sizes; an empty file reads `empty file`; a read failure
  stays in the card.
* `o` opens the selected attachment's containing folder through a shell
  `Opener` port. Non-text files use the same action on `Enter`. Linux runs
  `xdg-open`, macOS `open -R`, and Windows `explorer /select,`. Launch
  failures appear as a `!` banner above the list or reader.
* Rendering is cached by revision, width, and rail layout; the stylesheet or
  geometry change clears it. A task or file-list reload drops the reader.
* Key reference, footer hints, DESIGN.md, PRODUCT.md, README, and this
  specification are updated. DEC-60 records the contract.

Deferred: syntax highlighting for code-like text, editing from the reader,
and a persistent on-disk render cache. The reader remains read-only and
task/project upload stays on CLI/MCP.

### P3.9 — On-disk final cache for delta revisions

Status: implemented 2026-11-02.

Added:

* `materialize` checks `<stored payload>.final` before reconstructing a delta
  chain. Revisions are immutable, so the payload path is a stable cache key.
* The resolved bytes are written after the first successful materialization of
  a current revision through a temporary file and atomic rename. A missing or
  size-mismatched cache falls through to chain reconstruction and is replaced.
* Only the current revision is cached on read. A cache write re-reads the row
  and prunes every other final in the chain, so a racing stale read cannot
  leave a second copy behind. `Update` and `Supersede` prune the whole chain
  after the metadata write succeeds, keeping the current revision's cache when
  one exists, and `Delete` removes the cache with each deleted payload.
* A chain therefore holds at most one derived full copy.
* `attachment.Service.FinalPath` returns a path whose file holds the revision's
  complete bytes: a full copy returns its stored payload, while a current delta
  materializes and returns `<payload>.final`. A superseded delta has no final
  cache and returns `ErrConflict`. The TUI system opener uses this method, so
  opening a text revision never hands the file manager a `.delta` payload.
* Cache writes are best-effort derived data: a failed write never fails a read
  or an update, and the next read retries. No schema or dependency changes.
* DEC-64 records the contract.

Deferred: a process-local byte cache and integrity hashes for cache files.

### P3.10 — Inline image previews in the TUI

Status: implemented 2026-11-03.

Added:

* `attachment.Service.PreviewImage` reads a raster revision within the existing
  8 MiB read cap and returns terminal-ready PNG bytes, source dimensions,
  media type, and size. `image.DecodeConfig` runs before pixels are allocated;
  a dimension above 4096 on either axis is rejected. PNG passes through
  unchanged. JPEG, GIF (first frame), and WebP are decoded, downscaled into a
  four-megapixel NRGBA when needed, and encoded as PNG. The encoded preview is
  reduced until it fits the read cap or reaches the defensive 32-pixel floor;
  malformed, empty, SVG, non-image, and over-cap inputs return typed errors.
* `internal/tui/termimage` owns the protocol. `Detect` resolves Kitty support
  from `KITTY_WINDOW_ID`, `GHOSTTY_RESOURCES_DIR`, `TERM` containing kitty or
  ghostty, or `TERM_PROGRAM=ghostty`. WezTerm and Konsole advertise the base
  graphics protocol but render `U+10EEEE` as a missing glyph, so they fall back
  by default; `DYAD_IMAGE_PROTOCOL=kitty` forces the reader for a verified
  session, while `none` or `off` and a non-empty `DYAD_NO_IMAGES` disable it. A
  session under `$TMUX` wraps every graphics escape in tmux DCS passthrough and
  needs `allow-passthrough on` (DEC-66).
* One 8-bit image id per revision and one stable virtual placement id. PNG
  bytes are base64-chunked at 4096 bytes, transmitted with `a=t,f=100,q=2`, and
  bound with `a=p,U=1,c=COLUMNS,r=ROWS`. The reader sizes the grid through
  `Grid`, which preserves the image aspect ratio at an 8x16-pixel cell and
  never scales up beyond that ratio.
* The image is displayed by ordinary text cells containing `U+10EEEE` plus the
  row and column diacritics from Kitty's table; the image id rides the
  foreground color as `38;2;0;0;ID` under TrueColor or `38;5;ID` under
  ANSI256. Because the image is text, it scrolls, resizes, and survives the
  renderer's cell diff. ASCII and 16-color profiles cannot address the id, so
  they keep the fallback.
* `Enter` on a raster image opens the image reader only when the terminal
  capability and an addressable profile are both present. The reader centers
  the image in the inspector content, reserves one muted `FORMAT · size` row
  when six rows remain, drops that row before shrinking the image, and labels
  the right edge `IMAGE WxH`. The shell issues the upload and placement through
  `tea.RawMsg` from a `tea.Cmd`, re-places on `WindowSizeMsg`, and frees the
  image data on `Esc` or when the reader closes. `o` remains the
  system-file-manager action.
* Unsupported terminals, `NO_COLOR` and 16-color profiles, SVG and other
  non-raster files, oversized images, decode failures, and empty files keep
  the existing system-open behavior; a decode failure while the reader is open
  stays in the card as `! message`. No ASCII or block-glyph imitation is drawn.
* Tests cover normalization and decode caps (`internal/attachment`),
  detection, chunking, tmux wrapping, grid math, and the cell-buffer round trip
  of placeholder cells (`internal/tui/termimage`), and the reader's open,
  failure, resize, cleanup, and non-addressable-profile transitions
  (`internal/tui`). DEC-65 records the protocol and DEC-66 the verified
  terminals; DEC-60's non-text no-preview clause is superseded.

Deferred: Sixel and iTerm2 encoders, SVG rasterization, animated GIF playback,
zoom and pan, and any pixel-size query that would replace the 8x16 cell
assumption. EXIF orientation remains open in Q-8. Project-owned files now share
the reader through P3.11.

### P3.11 — Project-owned files share the attachment reader

Status: implemented 2026-11-03.

Added:

* `Enter` on a project-owned file in the Glance `FILES` queue opens the
  existing attachment drawer as a centered card over the page, listing the
  project-owned files and selecting the chosen row. The static project-file
  detail modal is removed; `internal/tui/glance` no longer owns file-detail
  state or rendering.
* The root model owns the overlay: it filters the attachment snapshot to files
  with no task owner, sizes the card from the page budget while respecting the
  60x12 floor, dims the deck behind it, and routes keys, the footer hints, and
  mouse guards to the drawer. `Esc` returns from the reader and then closes the
  card; `Enter`, `o`, `j`/`k`, `PgUp`/`PgDn`, `t`, and `h`/`l` keep the reader
  behavior from P3.8 and P3.10.
* The card shows `TYPE`, `SIZE`, `PREVIEW`, `OPEN`, `CAPTION`, `URI`, and
  `PATH`. It omits `OWNER` because every listed file is project-owned. The
  card title is `ATTACHMENTS`; the reader title becomes `ATT-n  filename`.
* Text, Markdown, and raster images use the same preview commands, caps,
  Kitty/Ghostty detection, tmux passthrough, profile checks, and system-open
  fallback as the Docket drawer. A read or launch failure stays in the card as
  `! message`.
* `internal/tui/glance` keeps the add picker and cover editor; the project file
  list, selection, reader state, and detail rendering come from the shared
  drawer. Tests cover opening, selection, preview, system open, image preview,
  unsupported-terminal fallback, the 60x12 frame, and footer hints; the
  `glance_file_80x24` golden pins the centered card.
* DEC-67 records the design, supersedes DEC-30's read-only-open deferral, and
  closes the project-owned half of Q-7. Q-8 tracks EXIF orientation alone.
* DESIGN.md, PRODUCT.md, README.md, and the internal-tui surface brief describe
  the centered card and the shared actions.

### P3.12 — Raw ledger sync

Status: implemented 2026-11-03 (TSK-121).

Added:

* `internal/export` writes a deterministic raw directory with `Raw: true`:
  `dyad-ledger.json` plus one JSON file per release, decision, task, question,
  and attachment, with materialized payloads beside attachment metadata. The
  manifest carries format `dyad-ledger`, version `1`, and the project
  name/description; no `exported_at` is written. Unchanged files are left in
  place, failed writes are atomic per file, and deleted records are pruned from
  managed subdirectories.
* `internal/ledgersync` stores one settings record per project, exports the
  raw mirror, and never runs Git.
* `internal/core.ChangeHook` is installed on the project, task, decision,
  question, release, and attachment services. `internal/app` subscribes it to
  the sync service under a mutex, so CLI, MCP, and TUI mutations all synchronize;
  synchronization errors go to stderr and never fail the mutation. Imports
  synchronize explicitly because they bypass feature services.
* `dyad export --raw <dir>` rejects `--json` and a missing destination.
  `dyad sync [PATH]` supports `--off` and `--json`; `--off` rejects a
  positional path.
* The `sync_settings` table stores the absolute mirror path keyed by project
  ID. Dyad never invokes Git.
* Tests cover raw layout, payload materialization, unchanged-file skipping,
  pruning, foreign-directory refusal, flag conflicts, settings persistence,
  service notifications, and an end-to-end project that writes a task and a
  description change, disables sync, and re-enables it.
* DEC-71 supersedes DEC-70: XDG remains authoritative, the raw directory is a
  derived mirror, and synchronization only exports files. AGENTS.md, PRODUCT.md,
  README.md, and this specification describe that exception.

### P3.13 — Migration skill

Status: implemented 2026-11-03 (TSK-123).

Added:

* `dyad setup` installs `dyad-migration` beside `dyad-planning` for every
  selected agent and layout. The skill ports existing Markdown specs, task
  lists, flow documents, and decision logs into the ledger: it inventories the
  sources, attaches each file to the project, then creates ADRs, releases,
  tasks, and open questions from the source. Task descriptions, ADR contexts,
  and question contexts cite the source `ATT-n`. It preserves legacy task IDs in
  titles, maps source status marks to Dyad statuses, and leaves source files in
  place.
* `ConfigureSkills` writes one file per skill per layout, returns one result per
  file, replaces stale content, and reports `already_configured` for an
  identical file. The setup report distinguishes `dyad-planning skill` and
  `dyad-migration skill`.
* Tests cover both skill files, idempotent reruns, stale-content refresh,
  project-scope targets, setup report entries, and the end-to-end `--yes --json`
  run.
* DEC-72 records the decision; README.md, AGENTS.md, and §4.8 describe the
  skill.

### P3.14 — Skill selection

Status: implemented 2026-11-03 (TSK-124).

Added:

* The setup wizard asks which skills to install in one multi-select named
  `Skills to install`: both are ticked by default, each row reads the skill name
  and its role, and only the ticked skills are written. Deselecting every skill
  records `no agent skills selected` and skips the step.
* `dyad setup --skills <names>` selects a subset without prompting. The flag
  repeats or takes a comma-separated list, is validated before any file is
  written, collapses duplicates into catalog order, and rejects an unknown or
  empty name with `ErrInvalidInput` naming the known skills. `--no-skills`
  remains the skip switch and is mutually exclusive with `--skills`.
* `internal/setup` exposes the catalog as `Skills`, `SkillNames`, and
  `ParseSkillNames`; `ConfigureSkills` takes the selection, keeps catalog order,
  and reports an unknown name as a failed result instead of writing anything.
* Tests cover subset installation per layout, unknown-name rejection with no
  files written, name parsing order and deduplication, the CLI flag and its
  validation, and an end-to-end run that installs one skill, is idempotent, then
  adds the other on a default run.
* DEC-73 records the decision; README.md and §4.8 describe the selection.

### P3.15 — Wizard agent list

Status: implemented 2026-11-03 (TSK-125).

Added:

* The wizard asks one `Agents to configure` multi-select instead of a
  Configure/Skip confirm followed by a Show/Hide confirm. Every agent the scope
  supports is listed; detected agents are preselected, a CLI missing from `PATH`
  stays selectable with a `(not found)` label, and the field description states
  both rules.
* Deselecting every agent records `no agents selected for MCP configuration` and
  writes nothing; `--no-mcp` still skips the step non-interactively, and the
  detected-agent defaults are unchanged.
* The multi-select helper reserves a row for a wrapped description, so a prompt
  with a description keeps every option visible on a 60-column terminal.
* DEC-74 records the decision; README.md and P1.12 describe the prompt.

### P3.16 — Skills as repository files

Status: implemented 2026-11-03 (TSK-126).

Added:

* `skills/dyad-planning/SKILL.md` and `skills/dyad-migration/SKILL.md` hold the
  playbooks at the repository root, so a skills-aware CLI and a reader can use
  them from a checkout. No skill text remains in Go source.
* The root package `skills` embeds both files with `go:embed`, exposes them as
  `Skill` values in report order, and is the only source `internal/setup`
  installs from. `internal/setup` keeps the catalog API (`Skills`, `SkillNames`,
  `ParseSkillNames`) over that package.
* A package test keeps the catalog honest: every entry must name itself in its
  frontmatter and carry a description, and every directory under `skills/` must
  be catalogued or the test fails.
* `skills/<name>/agents/openai.yaml` carries the interface metadata harnesses
  read (`display_name`, `short_description`, `default_prompt`), and README.md
  indexes both skills with a row linking each `SKILL.md`. The repository's
  published-skill check (`uv run --locked python scripts/validate_skills.py`)
  reports no errors or warnings.
* `dyad setup` writes the embedded bytes, verified by comparing the installed
  `SKILL.md` files against the repository files byte for byte.
* DEC-75 records the decision; README.md, AGENTS.md, and §4.8 describe the
  layout.

### P3.17 — Tagged releases and continuous integration

Status: implemented 2026-11-03.

Added:

* `.github/workflows/verify.yml` is the shared verification suite: `gofmt -l`,
  `go vet ./...`, `go test -race ./...`, CGO-free cross-builds for
  `linux/arm64`, `darwin/arm64`, and `windows/amd64`, and
  `scripts/validate_skills.py` through `uv`.
* `.github/workflows/ci.yml` runs that suite for pushes to `main`, pull
  requests, and manual dispatches. `.github/workflows/release.yml` runs the
  same suite for a `v*` tag before publishing.
* `.goreleaser.yaml` builds CGO-free `linux`, `darwin`, and `windows` binaries
  for `amd64` and `arm64` with `-trimpath`, stamps `internal/version` with the
  tag, short commit, and commit date, and publishes `tar.gz` archives
  (`.zip` on Windows) containing the binary, `LICENSE`, and `README.md`, plus
  `checksums.txt`.
* A version with a suffix such as `-rc1` publishes as a prerelease. The
  release job declares `contents: write`; the rest of the suite is read-only.
* Changelog entries render `<full sha>: <subject> (@login)`. The explicit
  `changelog.format` prefers GitHub handles from the compare API and falls
  back to the author name, never the email. The compare API needs the previous
  and current tags on GitHub; without a previous tag GoReleaser falls back to
  `git log`, so handles are unavailable and the entry shows the name instead.
* Every third-party action is pinned to a full commit SHA: checkout, setup-go,
  setup-uv, and attest-build-provenance. `setup-uv` pins uv (`0.11.13`).
  GoReleaser is not a workflow action: the release job downloads
  `goreleaser_Linux_x86_64.tar.gz` for `v2.19.0` and verifies a pinned SHA-256
  before installing it.
* Pull request runs use `pull_request`, never `pull_request_target`, with a
  read-only `GITHUB_TOKEN`, no secrets, `persist-credentials: false`, and no
  Go or uv cache. The release workflow starts from `permissions: {}`; only
  the publish job requests `contents: write`, `id-token: write`, and
  `attestations: write`.
* The publish job accepts only a `vX.Y.Z[-pre]` tag whose commit is on `main`
  (checked through the compare API), builds with `GOTOOLCHAIN=local` and
  `-mod=readonly`, and attaches build provenance attestations for public
  repositories.
* `scripts/release.sh vX.Y.Z` checks a clean tree, `gofmt`, `go vet`, and
  `go test`, requires `HEAD` to be on `origin/main`, declares the release
  milestone with passive Git metadata, pushes an annotated tag, and prints
  the `dyad release cut` command. Cutting stays manual so a failed workflow
  cannot mark a milestone released.
* Homebrew tap publishing is deferred (DEC-77) until the repository and a tap
  are public; README install instructions no longer advertise a tap. Q-9
  tracks the distribution decision.
* Snapshot builds are verified locally with `goreleaser check` and
  `goreleaser release --snapshot --clean`; the built binary reports the tag,
  short commit, and commit date through `dyad version --json`.

Deferred: Homebrew formula publishing (DEC-77, Q-9).

### P3.18 — Cross-project Global Glance

Status: implemented 2026-11-13 (TSK-130).

Added:

* `dyad global` opens Global Cover from any working directory. Bare `dyad`
  keeps resolving the current project and opening its Glance.
* The project repository and service list every registered project in stable
  case-insensitive name/root-path order. The read model adds each project's
  task status band without dropping projects that have no tasks; the aggregate
  band sums those same project summaries.
* The Global Cover presents aggregate status above a project roster and selected
  project detail. Selection does not navigate; `Enter` opens that project's
  existing Glance by ID. The application does not change its working directory.
* With no registered projects, `c` registers the current directory and `p`
  accepts an explicit project path. A successful registration returns to the
  roster and requires a separate `Enter` to open Glance.
* DEC-80 records the entry-point and navigation choice. README.md documents the
  command and first-run behavior.
## P3.19 — MCP contract update

Dyad exposes one MCP catalog for every server process. `dyad mcp` starts it directly. The catalog uses single-record create/update/delete tools, `complete_task` for completion, `reopen_task` to resume completed work, and named reads (DEC-101, DEC-102). Setup-generated configurations and server instructions describe the workflow, including retry-safe start, completion, and reopen; tool references are checked against the catalog (DEC-90). Existing repository instructions are preserved by setup. Decision records remain in the project decision log and are fetched explicitly.

### Workflow tools

The catalog uses `start_task` to claim work and `record_decision` to record architectural decisions. It also provides `get_task`, `complete_task`, and `reopen_task`; compound completion/reopen operations are transactional and retry safe.

`create_task` accepts `start=false` by default. With `start=true`, it requires `request_id`, creates and claims the task in one transaction, then returns execution context. `start_task` requires a request ID and claims an existing task, returning execution context. Claims stay advisory. A different claimant receives a conflict unless `takeover=true`; session-bearing claims match by session and label, while claims without sessions match by nonempty label. Stale claims are not automatically replaced (DEC-93).

`complete_task` requires a summary and may replace acceptance criteria when that field is explicitly supplied. It rejects any unsatisfied criterion; it never marks criteria satisfied automatically. Existing satisfied criteria may be reused, and a task without criteria can complete. `update_task_status` applies the same checks when targeting `done`.

`reopen_task` requires a reason and stable request ID, and only accepts tasks in `done`. It returns the task to `unassigned`, clears prior claim and partial-delivery metadata, and resets every existing acceptance criterion to unsatisfied so the next completion requires re-verification. Optional `new_acceptance_criteria` are appended as unsatisfied. If the task has children, the operation creates a corrective child under it and returns both the reopened parent and actionable child; otherwise the reopened task itself is actionable. `start=true` claims the actionable task and returns a fresh execution bundle in the same transaction. The previous completion summary is included with the reopen reason and copied into the corrective child's description when one is created. Repeating the same request ID returns the original result without creating a duplicate child. `update_task_status` rejects attempts to move a done task to an active status and directs callers to `reopen_task`; cancelled tasks remain terminal.

`record_decision` accepts the existing ADR fields and `status=proposed|accepted`, defaulting to proposed. `supersedes_id` requires accepted status. The replacement is created, accepted, and linked to the prior accepted decision atomically.

### Reads and errors

Named read tools accept optional `project_id` and default to the server's current project. Mutations remain current-project-only. Read individual tasks, decisions, and questions with their named get tools. For search hits, `search` can optionally hydrate matching records with `include_records`; fetching several known records outside search requires separate named calls. Discover attachments with `list_attachments` and read their contents with `get_attachment`.

Search is compact by default and every hit includes a directly reusable project-qualified reference. `include_records` hydrates task, decision, and question records plus attachment metadata. List tools default to compact summaries; `detail=full` returns full records. Summaries include identity, title, status, relationships, and applicable claim and criteria counts. Attachment summaries additionally include caption when present, media type, and logical byte size.

List tools and search use a default page size of 20 and maximum of 100, deterministic ordering, opaque cursors bound to filters and project selection, and `next_cursor`. Pages read the live ledger. Execution bundles return structured JSON by default; `format=markdown` returns Markdown. JSON omits duplicate Markdown and includes optional `related_decisions` entries with `referenced_id` and `effective` for explicit task references. SDK JSON text fallback remains available for clients without structured output. Attachment range reads include the table of contents only when `include_sections=true`; existing multi-range, byte-limit, and continuation behavior remains.

Tool errors carry stable `code`, safe `message`, `retryable`, and relevant details. Codes include `invalid_input`, `not_found`, `conflict`, `invalid_transition`, `unmet_criteria`, `invalid_cursor`, and `internal`. Schema errors identify a missing or invalid top-level argument when possible, without echoing its value. Expected errors include a concise next action: verify project-qualified IDs for missing records, correct invalid input against the advertised schema, inspect lifecycle state before transitions, and restart pagination without a stale cursor. Task transition errors include current and allowed states; completion errors identify an unmet criterion. Internal causes are logged to stderr and SQL details or local paths are never exposed.

Page-size schemas accept zero as the default and cap values at 100. Required identifier fields reject empty strings; attachment byte offsets are nonnegative and a read limit is capped at 8 MiB, with zero retaining its default/media-specific behavior. Completion ratio zero means omitted, while nonzero partial ratios are capped at 0.9. A server without the transactional workflow service rejects compound writes rather than executing them without replay protection.

### Transactions and replay

Compound writes require a non-empty request ID. Replay keys are scoped by project, operation, and request ID. The ledger stores a normalized input hash and successful output in the same transaction as the mutation. Identical retries do not repeat writes, claim timestamps, or change hooks. Task start and create-and-start retries refresh execution context so superseded decisions cannot be replayed as current guidance. Reusing a successful key with different input returns conflict. Failed transactions leave neither mutations nor replay records. Replay records have no automatic expiry and are excluded from portable exports and sync mirrors. Hooks run after commit. Starting a task commits only after claim and context assembly succeed.

### Delivery and verification

Deliver atomic workflows and replay, bounded and hydrated reads, and setup and agent guidance. TUI redesign is excluded. Verification covers the MCP catalog and schemas; compound operations; rollback and replay across reconnects; completion and lifecycle errors; project-qualified reads and cursors; structured-output and text-fallback clients; attachment range payloads; and fixed-ledger comparisons demonstrating fewer dependent calls and compact list and bundle payloads.

### Atomic compound transitions

Question resolution (including its accepted decision), release cutting (including blocker checks), and attachment supersession (including chain validation) execute their database reads and writes in one SQLite transaction. Failed transitions leave no partial database changes; notifications follow commit (DEC-91).

### Relationship integrity

Project ownership and ledger relationships are enforced by deferred SQLite foreign keys, including same-project links. Existing databases are checked before migration; invalid references cause migration to fail without deleting or rewriting the affected records. Snapshot imports may resolve forward references within their transaction. A task referenced by a question or attachment cannot be deleted until the relationship is removed (DEC-94).


### Explicit task decision references (DEC-98)

Tasks optionally refer to accepted decisions in the same project. No decision
reference is required to create or start a task. `task edit --decision DEC-n`
replaces the references (repeatable), and `--clear-decisions` clears them; MCP
`update_task` accepts `decision_ids`, with an empty array clearing the
references. References retain the original decision identifiers
across snapshots and imports, and do not alter decision ownership or scope.

Execution bundles include `related_decisions`: each entry identifies the
explicitly referenced decision and the effective accepted decision after
following supersession links. Markdown shows both identifiers when they differ.
Bundles with no explicit references remain valid and do not infer decisions
from path scopes. Broken or cyclic chains fail the bundle rather than returning
obsolete guidance. Open question scope and anchor matching remain as in DEC-97.

## P3.20 — Optional Dyad web server

The web interface is an optional build feature. `scripts/install_local.sh`
builds and installs it by default, first building the Solid 2 + TypeScript
client in `internal/web/ui`, then compiling Go with `-tags dyad_web`. Pass
`--no-web` to install a CLI-only binary. Other ordinary builds remain web-free
unless they explicitly use the `dyad_web` build tag; they do not embed the web
assets or register `dyad serve`.

`dyad serve` listens on `0.0.0.0:3923` by default; `DYAD` maps to 3-9-2-3 on a phone keypad. A phone or laptop on the
same network can reach it. `--port` changes the port while preserving the selected bind host; `--listen` sets the full bind address. Startup prints
usable local URLs and a random access code valid only for that process. The
browser exchanges the code for an in-memory session cookie. API writes require
that cookie, an exact same-origin `Origin`, and the `X-Dyad-Request` header.
The access code is a gate for that run, not a durable user identity. The server
opens the central XDG database and constructs its shared feature-service graph
once per run; all requests reuse that database pool and graph.

The UI shows all registered projects and supports task creation, editing,
acceptance criteria and scope updates, status transitions, claims, unclaims,
and deletion; project description updates; decision creation and acceptance or
rejection; question creation and resolution into an accepted decision; release
declaration and guarded or forced cuts; and attachment upload, read, revision,
and deletion. Cross-project search covers task, decision, question, release,
and attachment metadata. Work, Records, and Releases also provide page-level
search: Work searches task identifiers, project, title, description, summary,
claim, status, scopes, and criteria while preserving status and project filters
and showing matching tasks with their ancestors; Records searches decision,
question, and attachment identifiers and content; Releases searches milestone
identifiers, names, version tags, and status. Find task results open the selected
task in Work with its project context; subtasks also provide a direct action to
open their immediate parent. Find also filters by record type, project, and
available status, combining those facets with the text query. Results sort by
match quality by default, creation time, or title. Other Find result types
remain read-only. Project-owned record identifiers are qualified by project in
API paths; attachment IDs remain global. All writes pass through feature
services.

Build and run the optional variant:

```sh
cd internal/web/ui
bun install --frozen-lockfile
bun run build
cd ../../..
go build -tags dyad_web -o /tmp/dyad-web ./cmd/dyad
/tmp/dyad-web serve
```

DEC-103 records the build boundary, authentication, and service wiring.
