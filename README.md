# ⚡ Dyad

> **The local-first, TUI-first project tracker built for developers and AI agents.**
> Stop letting AI coding agents operate without architectural boundaries. Dyad gives humans and LLMs a shared operational ledger powered by Model Context Protocol (MCP)—with zero repository pollution.

## 💡 Why Dyad?

Dyad (/ˈdaɪ.æd/ • DYE-add) comes from the Greek word for a pair of two entities operating as a single, unified whole.

We chose the name because modern software development is no longer about solo humans or unguided AI scripts. It is about a tight, high-bandwidth partnership: the Human Architect and the Autonomous AI Agent. Dyad serves as the shared, local ledger that keeps this two-way partnership in perfect sync without friction or cloud overhead.

Traditional project management tools (Jira, Linear, Trello) were built for human web browsers. They are heavy, network-bound, and treat AI as an afterthought.

**Dyad** treats AI models as first-class team members with standardized tools to claim tasks, flag blockers, attach specs, and log architectural decisions—all running locally on a central, sub-millisecond SQLite engine.

* 🚀 **Sub-millisecond Speed:** Built in Go on an embedded SQLite engine. Spins up in 5ms with zero cloud lag.
* 🧹 **Zero Repo Pollution:** Stores state centrally in `~/.config/dyad/dyad.db`. No `.dyad/` folders cluttering your Git repositories.
* 🤖 **Agent-Native via MCP:** Exposes native tools and resource scopes to Claude Code, Cursor, Windsurf, and custom agent swarms.
* 🧠 **Cross-Project Intelligence:** Query past Architectural Decision Records (ADRs) and Open Questions across *all* your local repositories via SQLite FTS5.
* 📦 **Portable Snapshots:** Export and import full context bundles (`.dyadpack`) across machines, releases, or PRs.
* 🆓 **Free & Open Source:** Free forever. No subscriptions, no organization logins, no API rate limits.

## ✨ Key Features

### 🖥️ 1. Terminal Flight Deck (TUI)

Bare `dyad` opens **Glance**, a dashboard for the current project: one header card with its Markdown cover, state band, and fourteen-day intake tally, followed by ranked open tasks, questions, releases, and files. Each row opens its record in one keystroke. `2` opens the Docket — the task tree and case file — where you review status, claim metadata, the Markdown description, path scopes, acceptance criteria, attachments, accepted decisions, and open questions; create and edit tasks in a form, transition and claim them, force a crashed agent's claim back to unassigned from the key index, filter the tree as you type, and find context across every registered project with `Ctrl+F`. `3` opens the Releases register, where `Enter` cuts a milestone or arms a forced cut. On Glance, `e` edits the project description and `a` on the FILES queue adds a project-owned file with path completion. Claims with no movement for more than 24 hours carry a `STALE CLAIM` badge.

### 🛡️ 2. Immutable Decision Logs (ADRs)

When an agent or developer makes an architectural trade-off, Dyad records a **Decision Log**. Future agents pull these decisions into context automatically, ending the cycle of re-proposing rejected patterns.

### 💬 3. Contextual Open Questions

Park ambiguity safely without breaking flow. Attach **Open Questions** to specific file path scopes (`src/auth/*`) or releases. Dyad automatically injects relevant open questions into the agent's prompt whenever it touches matching files.

### 📊 4. Partial Execution Tracking

When an agent delivers 60% of a task due to missing scope or technical constraints, it updates the task's `completion_ratio` and links the authorizing ADR—giving you a clean audit trail instead of silent code omission.

### 📎 5. Attachments & Cross-Project Search

Copy specs, schemas, and mockups into the central attachment store. Text specs and supplied captions are indexed with SQLite FTS5, so one query finds matching tasks, decisions, questions, and files across every registered repository.

### 📦 6. Passive Release Management & Context Portability

Declare milestones (`v1.0.0-beta`), assign tasks and questions to them, and record `git_commit`, `git_tag`, and `git_remote_url` values supplied by your own Git context. Cutting a release is guarded: open critical questions tagged to the milestone or anchored to its tasks stop the cut unless you explicitly force it. Use `dyad export` and `dyad import` to bundle context snapshots into `.dyadpack` archives for seamless sharing.

## 📂 Architecture & Storage

Dyad follows XDG base directory specifications. All tasks, decisions, open questions, and attachment metadata live in a centralized, single-file SQLite database:

```text
~/.config/dyad/
├── config.toml           # UI keybindings, MCP configurations
├── dyad.db               # Central SQLite DB (Tasks, ADRs, FTS5 index)
├── attachments/          # Central storage for specs & images (indexed by project/task ID)
│   ├── proj_101/
│   └── proj_102/
└── exports/              # Default destination for .dyadpack snapshots

```

When you launch `dyad` or run `dyad mcp`, Dyad checks your current working directory (`$PWD`) against registered project paths to automatically bind context to the right project.

## 🛠️ Quickstart

### 1. Installation

```bash
# Install via Go
go install github.com/albetnov/dyad/cmd/dyad@latest

# Or using Homebrew
brew install dyad-dev/tap/dyad

# Report the build identity; release builds carry the git tag and commit
dyad version
dyad version --json
dyad --version

```

Release builds stamp the release version, commit, and UTC build date at link time. The repository's `scripts/install_local.sh` derives them from `git describe --tags --always --dirty`, `HEAD`, and the current time; a plain `go install` reports the module version the Go toolchain embedded, and a bare `go build` reports `dev`.

#### Let your coding agent do the install

If you already work with an AI coding agent (Claude Code, Cursor, Codex, OpenCode, or similar), paste this prompt and let it set Dyad up for you:

```text
Install Dyad on this machine.

1. Run: go install github.com/albetnov/dyad/cmd/dyad@latest
2. Ensure "$(go env GOPATH)/bin" is on PATH, then verify with: dyad --help
3. Run: dyad setup --yes
   It registers the repository, wires the MCP server, installs the
   dyad-planning skill, and appends a Dyad section to AGENTS.md.
4. Confirm the setup by listing tasks: dyad task list

Report each step and any errors you hit. Keep Dyad state in ~/.config/dyad/.
The only repository files setup may touch are AGENTS.md and, with project
scope, the agent MCP and skill configuration.
```

### 2. Register Your Project

Navigate to your codebase directory and register it with Dyad:

```bash
cd ~/projects/maneku
dyad register

```

This registers `$PWD` in `~/.config/dyad/dyad.db` without writing any files to your repository.

### 3. Track Tasks from the CLI

```bash
# Create a task (task create is an alias for task add)
dyad task add "Implement OAuth middleware" --description "Acceptance notes in Markdown" \
  --path-scope "src/auth/**" --acceptance "Unit tests pass"
dyad task list --status in_progress

# Record advisory claim metadata
dyad task claim TSK-1 --agent claude --harness "Claude Code" --model claude-3-7-sonnet

# Advance the lifecycle
dyad task update TSK-1 --status awaiting_review --summary "Ready for review"

# Record partial delivery with its required rationale ADR
dyad task update TSK-1 --status awaiting_review --completion-ratio 0.6 --partial-reason DEC-1

# Render a prompt-ready execution bundle
dyad task bundle TSK-1
dyad task bundle TSK-1 --json

# Edit metadata without changing status or claim data
dyad task edit TSK-1 --title "Implement OAuth 2.1 middleware" --description "Updated notes"
dyad task edit TSK-1 --path-scope "tests/auth/**" --acceptance "Integration test passes"
dyad task edit TSK-1 --clear-path-scopes --clear-acceptance
dyad task edit TSK-1 --parent TSK-2
dyad task edit TSK-1 --clear-parent

# Delete a leaf task; tasks with children must be reparented or deleted first
dyad task delete TSK-3

# Bulk forms apply to multiple titles or IDs
dyad task add "First task" "Second task"
dyad task edit TSK-1 TSK-2 --title "Shared title"
dyad task delete TSK-1 TSK-2

# Record and manage architectural decisions
dyad decision add --title "Use SQLite" --context "Local-first storage" \
  --option "Postgres" --option "DuckDB" --decision "Use embedded SQLite" \
  --consequences "No database server" --path-scope "internal/store/**"
dyad decision list
dyad decision show DEC-1
dyad decision accept DEC-1
dyad decision supersede DEC-1 --by DEC-2

# Park contextual questions and resolve them into ADRs
dyad question add --question "Should tokens rotate?" --context "Security review" \
  --task TSK-1 --path-scope "src/auth/**" --priority high
dyad question add --question "Ship with the auth gap?" --release REL-1 --priority critical
dyad question list --status open
dyad question list --release REL-1
dyad question show Q-1
dyad question resolve Q-1 --decision "Rotate refresh tokens" \
  --consequences "Requires token storage"

# Declare, inspect, and cut release milestones
dyad release declare --name "First release" --version v1.0.0-beta \
  --git-commit "$(git rev-parse HEAD)" --git-tag v1.0.0-beta \
  --git-remote "$(git remote get-url origin)"
dyad release list
dyad release show REL-1
dyad task add "Ship the release" --release REL-1
dyad release cut REL-1 --git-commit "$(git rev-parse HEAD)"

# Force a cut while open critical questions remain, recording the override
dyad release cut REL-1 --force

```

Path scopes are relative to the project root. `*` and `?` match within one path segment, and `**` matches recursively across directories; `**/` also matches zero directories, so `src/**/*.go` covers `src/main.go`. A claim with no task movement for more than 24 hours is shown as `STALE CLAIM`; `U` in the TUI is the explicit reclamation action. Acceptance criteria are ordered and can be marked satisfied through MCP.

Decision content is immutable after creation. Lifecycle commands change only status and supersession links; a proposed decision can be accepted or rejected, and an accepted decision can be superseded by another accepted decision.

Open questions can be anchored to a task, release, path scopes, or any combination. Resolving a question creates and accepts an ADR automatically, then links the question to that decision.

Releases move from `planned` to `cut`. `release cut` refuses while an open critical question is tagged to the release or anchored to a task assigned to it; `--force` overrides the guardrail and records the forced cut. Git metadata is caller-supplied; Dyad never runs Git for it.

Add `--json` to any task command for machine-readable output. Bulk commands return per-item results and allow partial success; delete processes IDs in input order.

Attach files to a task and search the whole ledger:

```bash
# Describe the project and attach files to the project itself
dyad project show
dyad project describe --file ./COVER.md
dyad project attach ./docs/architecture.md --caption "Architecture notes"

# Copy a spec into ~/.config/dyad/attachments/ and index its text
dyad attachment add TSK-1 ./docs/oauth.md

# Index a caption for a visual asset instead
dyad attachment add TSK-1 ./mockups/dashboard.png --caption "Dashboard mock"

dyad attachment list
dyad attachment list --all
dyad attachment show ATT-1
dyad attachment show ATT-1 --content --offset 0 --limit 4096
dyad attachment path ATT-1

# Store a new revision; the previous one stays readable by ID
dyad attachment update ATT-1 ./docs/oauth.md --caption "OAuth spec, rev 2"
dyad attachment supersede ATT-1 --by ATT-2

# Permanently delete a non-text revision, or a text attachment's whole chain
dyad attachment delete ATT-5 --yes

# Materialize a revision for editing with your own tools, then store it back
dyad attachment checkout ATT-1 --out /tmp/work
dyad attachment update ATT-1 /tmp/work/ATT-1-oauth.md

# Global FTS5 search across every registered project
dyad search refresh tokens
dyad search oauth --kind decision --project PROJ-1
dyad search mock --kind attachment --json
```

Identifiers are project-local. Every project numbers its tasks, decisions, questions, and releases from `TSK-1`, `DEC-1`, `Q-1`, and `REL-1`, so a new project reads as its own ledger instead of continuing a global counter. `dyad` and `dyad mcp` resolve a number against the project they are bound to, and cross-project `search` results carry the project name. Numbers are stored and stay stable when other records are deleted. Attachments keep a globally unique `ATT-n`, because `dyad://attachment/ATT-n` is the cross-project handle cited in bundles and decisions.

Attachments are never written into the repository. Stored paths live under XDG config, and `dyad://attachment/ATT-n` is the stable URI used in execution bundles. The URI resolves as an MCP resource and through the `get_attachment` tool, so an agent reads bytes without the host path: text media returns UTF-8 content, binary media returns base64, and raster images return MCP image content. Reads page with `offset` and `limit`, so a large specification is consumed in bounded chunks. A Markdown attachment instead returns an indexed table of contents by default: stable section ids, heading levels, and line spans, with subsections included in their parent's span. `read_in_ranges` fetches one or more 1-based inclusive line ranges from any text attachment, or a Markdown section by id or heading title, so an agent can pull only the relevant part of a large spec; ranges and their combined payload are capped at 8 MiB. Section indexes are cached per revision. `dyad attachment path ATT-n` remains the deliberate local escape hatch for humans.

Attachments are revised rather than duplicated. `dyad attachment update ATT-n PATH` stores a new revision and marks the previous one superseded, and `dyad attachment supersede ATT-n --by ATT-m` repairs a chain without new bytes. `list`, bundles, and search show current revisions only (`list --all` includes history), while every revision keeps its URI and stays readable. Text revisions are stored as gzip-compressed line deltas over the previous revision, with a full copy whenever the patch is not smaller, the media is binary, or a chain reaches eight deltas; a delta is applied and byte-compared before it is stored, and a mismatch falls back to a full copy. The first read of a current delta revision materializes its chain and caches the result next to the payload as `<payload>.final`; a later materialization prunes every other final in the chain, and superseding or deleting the revision drops its cache, so a chain keeps at most one derived full copy. Exports materialize every revision to full bytes, carry the `superseded_by` link, and imports restore it.

Deletion is explicit and permanent. `dyad attachment delete ATT-n --yes` and MCP `delete_attachment` remove a non-text revision alone and relink the chain, or every revision of a text attachment, because its deltas depend on their base. Payload files are removed, search drops the rows, and the ID stops resolving.

Agents edit attachments with their own tools instead of re-uploading the document. `download_attachment` (MCP) or `dyad attachment checkout ATT-n [--out DIR]` materializes a revision to a local file and returns its path; the client edits that file, then passes the path to `update_attachment`. The MCP server writes downloads into one temporary directory per session and removes it on exit, so a file never lands in the repository. An upload path is only a byte source: the revision keeps the attachment's filename and media type, so an extensionless scratch file cannot rename the attachment or disable delta storage and text indexing. Uploading against a revision that was superseded while the file was out is a conflict, not a lost update.

### 4. Launch the TUI

```bash
# Bare dyad opens the dashboard for the project resolved from $PWD
dyad

# The explicit subcommand does the same
dyad tui

# Help still prints the full command list without opening the dashboard
dyad --help
```

The TUI needs a terminal of at least 60x12; below that it shows a "terminal too small" message. Wide terminals show the task tree and inspector side by side; narrower ones show one pane at a time, toggled with `Tab`. A parent task that is `done` starts folded so finished work stays out of the way; every other status starts expanded, and unfolding a done parent keeps it open until you fold it again. Each task tile carries a folio row with the record's real fields — acceptance progress, partial delivery, release, scope count — and its last movement; the row yields at the 60x12 floor so two tiles still fit.

| Keys | Action |
| --- | --- |
| `Space` | Open the key index; the next key picks a group or command |
| `?` | Open the full key reference |
| `j` / `k`, arrows | Move in the tree, scroll the inspector |
| `h` / `l`, arrows | Fold, unfold, or move between parent and child |
| `Enter` | Open, toggle, or cut the selected record |
| `Tab` | Switch panes (wide) or show the other pane (narrow) |
| `Esc` | Close a drawer or editor, return to the tree, or clear a search |
| `g` / `G`, `PgUp` / `PgDn`, `Ctrl+U` / `Ctrl+D` | Top, bottom, page |
| `1` / `2` / `3` | Glance / Docket / Releases |
| `/` | Filter the current tree by task ID or title; `Enter` applies, `Esc` clears |
| `Ctrl+F` | Open the cross-project `FIND` card |
| `r` | Reload the project |
| `q` / `Ctrl+C` | Quit |

Leader commands (`Space` then…):

| Keys | Action |
| --- | --- |
| `t n` / `t e` | New / edit task |
| `t s` / `t c` / `t u` | Status / claim / unclaim |
| `t d` | Delete (opens `DELETE TSK-n`, second `Enter` confirms) |
| `f t` / `f p` / `f a` | Task attachments / project files / add project file |
| `d` / `q` | Decisions / questions drawer |
| `r` | Releases register |
| `p` | Describe the project cover |
| `v f` / `v c` | Filter facets / clear filters |

In forms: `Tab` / `Shift+Tab` move fields, `Enter` saves, `Ctrl+S` saves, `Esc` cancels, `Space` opens the parent or scope picker, `Ctrl+P` previews the description, and `Ctrl+T` checks a criterion.

| Environment variable | Effect |
| --- | --- |
| `NO_COLOR` | Disables color |
| `DYAD_COLOR=always` | Forces color even when `NO_COLOR` is exported; `DYAD_COLOR=never` disables it explicitly |
| `DYAD_NO_MOUSE=1` | Disables mouse capture |
| `DYAD_NO_MOTION=1` | Disables the refresh spinner and eased scrolling |
| `DYAD_NO_IMAGES=1` | Disables inline image previews; `Enter` opens the file manager instead |
| `DYAD_IMAGE_PROTOCOL=kitty` | Forces Kitty graphics on a session that exports no terminal marker, such as some SSH sessions |

The `DESC` field is the task's Markdown document. It takes the rows the other fields leave, up to eight, so it is always the tallest field in the form. `Ctrl+P` renders the current draft with glamour inside the task card: the edge reads `MARKDOWN`, the footer swaps to `ctrl+p write`, and `Ctrl+S` saves from either mode. Headings, lists, emphasis, links, inline code, and fenced code are rendered in the docket palette; `NO_COLOR` keeps the same text with weight and underline only. An empty description shows `nothing to preview yet`.

The selected task's description also appears in the inspector as the first `DESCRIPTION` section after the metadata hairline, rendered with the same Markdown stylesheet. `j`/`k` and the page keys scroll long descriptions; an empty description omits the section entirely.

`space t d` opens `DELETE TSK-n` for the selected task. The card names the task and warns that the removal is permanent; tasks with direct children show `! N child tasks remain` and can only be closed. Otherwise the first `Enter` arms the deletion and the second removes it; `Esc` cancels. After a successful delete the ledger reloads and the nearest surviving task is selected. Deletion matches the CLI and MCP rule: leaf tasks only.

The `FIND` card ranks FTS5 matches across every registered project. Results show the project, record family, ID, title, and the matched snippet; `Enter` opens a task in the current project, while results from other projects stay read-only. `/` remains the project-local tree filter, and `dyad search` exposes the same index to scripts and agents.

The `ATTACHMENTS` drawer lists the selected task's files with their family, ID, filename, media type, size, caption, URI, and stored path. `Enter` opens a text or Markdown file in a read-only reader inside the inspector: Markdown renders with glamour and a section table of contents, plain text wraps with a line-number gutter, and a 256 KiB window labels itself `PARTIAL`. `t` toggles the contents, `h`/`l` move section, `j`/`k` scroll, and `Esc` returns to the list before closing the drawer. Raster images preview inline on Kitty and Ghostty (other Kitty-graphics terminals fall back until their placeholder support is verified): `Enter` centers the image in the inspector, labels the edge `IMAGE WxH`, and prints the source format and size under it. PNG is sent as-is; JPEG, GIF (first frame), and WebP are normalized to PNG within a 4096-pixel source dimension and a four-megapixel preview cap. Under tmux the graphics escape needs `allow-passthrough on`; a session that exports no terminal marker can set `DYAD_IMAGE_PROTOCOL=kitty`. Other files, unsupported terminals, a 16-color or `NO_COLOR` profile, and images outside the caps keep the system file manager on `Enter`, and no ASCII imitation is drawn. `o` reveals any selected file, resolving a current text delta to its materialized `.final` path rather than the `.delta` payload. Uploads remain deliberate CLI/MCP actions (`dyad attachment add TSK-n PATH`), and an empty drawer prints that command for the selected task. Project-owned files in the Glance `FILES` queue open the same drawer, centered over the page with the clicked file selected, so they gain the same reader, image preview, and `o` system-open action while upload stays in the `ADD FILE` picker.

The `RELEASES` drawer lists planned milestones first, with their version, work set, Git metadata, and critical-question blockers. `Enter` cuts a clean planned release immediately. When blockers remain, the first `Enter` arms a forced cut and the second records it; moving the selection disarms it. Release creation and metadata edits remain CLI/MCP actions.

Pipe `dyad` or `dyad tui` through a non-terminal and it exits with an error instead of drawing a broken frame. Scripts should use `dyad --help` or a subcommand.

## 🔌 Connecting AI Agents (MCP Setup)

Dyad includes a built-in Model Context Protocol (MCP) server. Pass the `mcp` subcommand to your favorite AI environment.

### Setup wizard

Run the wizard once per repository:

```bash
dyad setup
```

It registers the repository, configures Dyad's MCP server for detected agent CLIs, installs the `dyad-planning` skill, and appends a Dyad section to `AGENTS.md`. The skill step is on by default. Use `--yes` for non-interactive defaults, `--scope user|project` to choose where configuration lands, and `--no-mcp`, `--no-skills`, or `--no-agents-md` to skip a step. Set `[setup] skills = false` in `~/.config/dyad/config.toml` to disable skill installation permanently.

The skill defines the planning hierarchy: phases `E1`-`E99`, subtasks `E1.1`-`E1.99`, and steps `E1.1a`-`E1.1z`. Only the active phase is broken down; later phases are decomposed lazily as the work moves.

### Claude Code / Claude Desktop

Add Dyad to your `claude_desktop_config.json` or project MCP settings:

```json
{
  "mcpServers": {
    "dyad": {
      "command": "dyad",
      "args": ["mcp"]
    }
  }
}

```

### Cursor / Windsurf

Navigate to **MCP Settings** and add a new stdio server:

* **Name:** `dyad`
* **Command:** `dyad mcp`

## 🤖 Available MCP Tools for Agents

### Implemented tools

| MCP Tool | Description & Agent Protocol |
| --- | --- |
| `list_tasks` | Lists tasks in the resolved project, optionally filtered by status, release (or `unreleased`), claim owner (`unclaimed`, `claimed`, `mine`, `stale`), and acceptance criteria (`unmet`, `met`, `partial`). `owner=mine` matches `agent_id`, defaulting to the MCP client name. |
| `get_task_execution_bundle` | Returns a prompt-ready task bundle with metadata, context, claim data, parent, direct children, matching accepted ADRs, open questions, and attachments with their URIs. |
| `create_task` | Creates an unassigned task with optional parent, release, path scopes, and acceptance criteria. |
| `create_tasks` | Creates multiple tasks with optional per-item context and returns one result per item. |
| `claim_task` | Records self-reported claimant metadata for an `agent_id`. Duplicate claims are allowed and do not block updates. |
| `update_task` | Updates title, description, parent, release, path scopes, or acceptance criteria without changing lifecycle status or claim data. |
| `update_tasks` | Applies per-item metadata and context updates and returns one result per item. |
| `update_task_status` | Advances task status and records a summary. Partial delivery sets `completion_ratio` (0.1–0.9) and must link an accepted `partial_reason_decision_id`; terminal statuses clear partial tracking. Claim identity is not an authorization gate. |
| `delete_task` | Deletes a leaf task. Tasks with children must be reparented or deleted first. |
| `delete_tasks` | Deletes multiple leaf tasks in input order and returns one result per item. |
| `raise_decision_request` | Creates a proposed decision with context, options, consequences, and path scopes. |
| `list_decisions` | Lists decisions in the resolved project, optionally filtered by status. |
| `get_decision` | Returns one decision record by ID. |
| `update_decision_status` | Accepts or rejects a proposed decision. |
| `supersede_decision` | Marks an accepted decision as superseded by another accepted decision. |
| `raise_open_question` | Creates an open question anchored to a task, release, or path scopes with priority and context. |
| `list_questions` | Lists questions in the resolved project, optionally filtered by status or release. |
| `get_question` | Returns one question record by ID. |
| `resolve_open_question` | Resolves a question into an accepted ADR and links both records. |
| `search` | Searches tasks, decisions, questions, and attachments across all registered projects with FTS5; optional `kind`, `project_id`, and `limit`. |
| `attach_file` | Copies a local file into the central attachment store, links it to a task, and indexes text content or the supplied caption. |
| `list_attachments` | Lists current attachments in the resolved project, optionally limited to one task; `include_superseded` adds older revisions. |
| `get_attachment` | Reads one attachment by `ATT-n` or its `dyad://attachment/ATT-n` URI, current or superseded. Markdown returns a section table of contents by default; `read_in_ranges` fetches 1-based inclusive line ranges for any text media or a Markdown section by id/title. Text media returns UTF-8 `content`, binary media returns base64 `data`, raster images return image content, and `offset`/`limit` page large files with `truncated` and `next_offset`. |
| `download_attachment` | Writes one revision to a local file and returns its path, filename, media type, and size. Edit the file with your own tools and pass that path to `update_attachment`; the file is removed when the server exits. |
| `update_attachment` | Stores a new revision from a local path and supersedes the target atomically. The revision keeps the attachment's filename and media type; text revisions use delta storage when it is smaller than a full copy. |
| `supersede_attachment` | Marks an existing attachment as replaced by a newer revision without storing new bytes. |
| `delete_attachment` | Permanently deletes a non-text revision and relinks the chain, or the entire revision chain of a text attachment. Returns the removed IDs and the revision that is now current. |
| `declare_release` | Declares a planned release with `name`, `version_tag`, and passive `git_commit`, `git_tag`, and `git_remote_url` metadata. |
| `list_releases` | Lists release milestones in the resolved project, optionally filtered by status. |
| `get_release` | Returns one release with Git metadata and the open critical questions that block its cut. |
| `cut_release` | Cuts a planned release. Open critical questions tagged to the release or its tasks reject the cut unless `force` is set. |

Bulk tools allow partial success. Inspect each result's `error` field rather than relying on a single tool-level failure.

Release assignment is available on `create_task`, `create_tasks`, and `update_task` (`release_id`, `clear_release`), and on `raise_open_question` (`release_id`). The TUI `RELEASES` drawer provides the same inspection and guarded cut; creation and metadata edits stay on the CLI or MCP.

## 📦 Context Portability (`export` / `import`)

Share architectural context, task graphs, decisions, questions, releases, and attachments across machines, worktrees, PRs, or release milestones without cloud dependencies.

A `.dyadpack` is a ZIP archive with a versioned `snapshot.json` graph and an `attachments/` payload directory:

```text
dyad-snapshot-dyad-20261101.dyadpack
├── snapshot.json       # normalized project graph
└── attachments/        # ATT-n filename payloads
```

IDs keep their canonical form (`TSK-1`, `DEC-2`), timestamps are RFC 3339, and path scopes stay project-relative. Local absolute paths and the exported project root never travel in the snapshot.

```bash
# Export to the XDG exports directory:
# ~/.config/dyad/exports/dyad-snapshot-<project>-<YYYYMMDD>.dyadpack
dyad export

# Or choose the destination
dyad export --output=./snapshots/v1.0.0-context.dyadpack

# Export the sanitized JSON graph (no attachment payloads)
dyad export --json > /tmp/graph.json

# Import into the project resolved from $PWD; an unregistered repository is
# registered with the snapshot's project name
dyad import ./snapshots/v1.0.0-context.dyadpack --strategy=upsert
```

Conflict strategies:

| Strategy | Behavior |
| --- | --- |
| `upsert` (default) | Insert missing records, update conflicting target records, keep local-only records. |
| `overwrite` | Replace the target project's graph with the snapshot; local-only records are deleted. |
| `skip` | Insert missing records and leave conflicting target records and local-only records untouched. |

A conflict is an existing record with the same ID in the target project. IDs that belong to another project are never overwritten: the importer allocates a fresh local ID and rewrites parent, release, decision, question, and attachment references. Imports run in one SQLite transaction. Attachment files are copied into `~/.config/dyad/attachments/proj_<id>/` under a fresh stored name and indexed again, so a snapshot exported on one machine imports cleanly on another.

Sanitized JSON exports carry attachment metadata but no payloads, so a JSON snapshot that names attachments is rejected on import. Use `.dyadpack` when the snapshot must restore files.

## 🔄 The Human + Agent Workflow

```
           Human Developer (TUI)                          AI Agent (MCP)
                     │                                           │
     ┌───────────────┴──────────────┐                            │
     │ 1. Creates task and spec     │                            │
     └───────────────┬──────────────┘                            │
                     ├───claim_task (MCP)───────────────────────►│
                     │                                           │
                     │                           ┌───────────────┴──────────────┐
                     │                           │ 2. Claims task, starts work  │
                     │                           └───────────────┬──────────────┘
                     │◄──raise_open_question─────────────────────┤
                     │                                           │
     ┌───────────────┴──────────────┐                            │
     │ 3. Resolves into an ADR      │                            │
     └───────────────┬──────────────┘                            │
                     ├───update_task_status─────────────────────►│
                     │                                           │
                     │                           ┌───────────────┴──────────────┐
                     │                           │ 4. Completes the work        │
                     │                           └───────────────┬──────────────┘
                     │◄──done────────────────────────────────────┤
                     │                                           │
     ┌───────────────┴──────────────┐                            │
     │ 5. Reviews and approves      │                            │
     └──────────────────────────────┘                            ▼
```

## 🧹 Uninstall

Remove the Dyad binary and the entire local config directory, including the database, attachments, and `config.toml`:

```bash
# Asks separately: remove the binary? clear the config and data?
dyad --uninstall

# Still asks to remove the binary, but skips the config-clearing prompt
dyad --uninstall --clear
```

Declining binary removal cancels the uninstall. Declining config clearing removes only the binary. The config directory is `~/.config/dyad/` or `$XDG_CONFIG_HOME/dyad/`.

## 📄 License

Distributed under the AGPL-3.0 License. See `LICENSE` for more information.
