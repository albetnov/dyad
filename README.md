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

Vim-keybinding navigable interface (`h`/`j`/`k`/`l`) to review the task tree and inspect a task's status, claim metadata, path scopes, acceptance criteria, accepted decisions, and open questions directly in your terminal. Create and edit tasks in a centred modal of boxed fields, transition and claim them from the inspector; open decision and question drawers; and filter the tree as you type.

### 🛡️ 2. Immutable Decision Logs (ADRs)

When an agent or developer makes an architectural trade-off, Dyad records a **Decision Log**. Future agents pull these decisions into context automatically, ending the cycle of re-proposing rejected patterns.

### 💬 3. Contextual Open Questions

Park ambiguity safely without breaking flow. Attach **Open Questions** to specific file path scopes (`src/auth/*`) or releases. Dyad automatically injects relevant open questions into the agent's prompt whenever it touches matching files.

### 📊 4. Partial Execution Tracking

When an agent delivers 60% of a task due to missing scope or technical constraints, it updates the task's `completion_ratio` and links the authorizing ADR—giving you a clean audit trail instead of silent code omission.

### 📦 5. Passive Release Management & Context Portability

Track development phases and tag tasks against releases (`v1.0.0-beta`) alongside `git_commit` hashes and `git_remote_url` references. Use `dyad export` and `dyad import` to bundle context snapshots into `.dyadpack` archives for seamless sharing.

## 📂 Architecture & Storage

Dyad follows XDG base directory specifications. All tasks, decisions, open questions, and attachment metadata live in a centralized, single-file SQLite database:

```text
~/.config/dyad/
├── config.toml           # UI keybindings, MCP configurations
├── dyad.db               # Central SQLite DB (Tasks, ADRs, FTS5 index)
└── attachments/          # Central storage for specs & images (indexed by project/task ID)
    ├── proj_101/
    └── proj_102/

```

When you launch `dyad` or run `dyad mcp`, Dyad checks your current working directory (`$PWD`) against registered project paths to automatically bind context to the right project.

## 🛠️ Quickstart

### 1. Installation

```bash
# Install via Go
go install github.com/albetnov/dyad/cmd/dyad@latest

# Or using Homebrew
brew install dyad-dev/tap/dyad

```

#### Let your coding agent do the install

If you already work with an AI coding agent (Claude Code, Cursor, Codex, OpenCode, or similar), paste this prompt and let it set Dyad up for you:

```text
Install Dyad on this machine.

1. Run: go install github.com/albetnov/dyad/cmd/dyad@latest
2. Ensure "$(go env GOPATH)/bin" is on PATH, then verify with: dyad --help
3. Register the current repository: dyad register
4. Add a stdio MCP server named "dyad" with command "dyad" and args ["mcp"]
   to your MCP configuration for this project.
5. Confirm the setup by listing tasks: dyad task list

Report each step and any errors you hit. Do not write any Dyad files into the repository.
```

The agent should keep all Dyad state in `~/.config/dyad/` and leave the working tree untouched.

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
dyad question list --status open
dyad question show Q-1
dyad question resolve Q-1 --decision "Rotate refresh tokens" \
  --consequences "Requires token storage"

```

Path scopes are relative to the project root and may include globs. Acceptance criteria are ordered and can be marked satisfied through MCP.

Decision content is immutable after creation. Lifecycle commands change only status and supersession links; a proposed decision can be accepted or rejected, and an accepted decision can be superseded by another accepted decision.

Open questions can be anchored to a task, path scopes, or both. Resolving a question creates and accepts an ADR automatically, then links the question to that decision.

Add `--json` to any task command for machine-readable output. Bulk commands return per-item results and allow partial success; delete processes IDs in input order.

### 4. Launch the TUI

```bash
# Opens the dashboard for the project resolved from $PWD
dyad tui
```

The dashboard is a full-screen shell: the task tree on the left as a list of outlined tiles, the selected task's inspector on the right, and a task form that opens as a centred modal over the live desk, which stays visible and dims behind it, when you create or edit. Status transitions and context drawers replace or split the inspector instead. It needs a terminal of at least 60x12; below that it shows a "terminal too small" message. Wide terminals show both panes, narrower ones show one pane toggled with `Tab`.

| Keys | Action |
|---|---|
| `j` / `k`, arrows | Move in the tree, scroll the inspector |
| `h` / `l`, arrows | Fold, unfold, or move between parent and child |
| `Enter` | Toggle the selected row |
| `Tab` | Switch panes (wide) or show the other pane (narrow) |
| `Esc` | Close a drawer or editor, return to the tree, or clear a search |
| `g` / `G`, `PgUp` / `PgDn` | Top, bottom, page scroll in the inspector |
| `a` | Create a task (title, parent, path scopes, criteria, description) |
| `e` | Edit the selected task's metadata |
| `s` | Choose an allowed status transition and an optional summary |
| `c` | Claim the selected task as the configured self-reported identity |
| `d` / `Q` | Toggle the decisions or questions drawer |
| `/` | Filter the tree by task ID or title; `Enter` applies, `Esc` clears |
| `r` | Reload the project |
| `q` / `Ctrl+C` | Quit |

The task form is a centred modal card: `TITLE` is a required textbox, `PARENT` and `SCOPES` are searchable select boxes with a chevron, and `CRITERIA` and `DESC` are textareas. Criteria are a checklist: the first typed character seeds `[ ] `, `Enter` starts the next unchecked item, `Ctrl+T` toggles the item under the caret, and `Backspace` on a lone item removes it; an empty item is ignored on save. `Tab` and `Shift+Tab` move between fields, `Enter` saves from a textbox or select, and in a textarea it adds a line while `Ctrl+S` (or `Ctrl+Enter`) saves; `Esc` cancels. `PARENT` and `SCOPES` pickers open with `Space` or typing: text filters the options, `↑`/`↓` move, `Enter` chooses, and `Esc` returns to the form. `PARENT` is single-choice over the project's tasks, matched by ID or title, with a `no parent` row to clear the field; the task being edited and its descendants are excluded so the picker cannot propose a cycle. `SCOPES` is multi-choice and lists unique path scopes already used by the project's tasks, decisions, and questions, plus the current selection; it never lists task rows, and `Enter` toggles a known scope or adds the typed value. In the status picker, `j` / `k` choose the transition, `Tab` reaches the summary field, and `Enter` applies it. Terminal transitions (`done`, `cancelled`) require a second `Enter` after the picker warns in place. In a drawer, `j` / `k` choose a record, `PgUp` / `PgDn` scroll its detail, and `Esc` closes the drawer.

Mutations run through the same feature services as the CLI and MCP server, reload the ledger after every write, and surface validation or transition errors in the editor instead of closing it. Claim identity is self-reported: the TUI records `$USER` with the `dyad tui` harness and the inspector always labels it `[SELF-REPORTED]`. Search is a live filter over the loaded project's task IDs and titles, keeping ancestors visible; global FTS search across projects arrives with P1.9.

The shell is a docket desk: each panel is a card with its name set into the top edge, and the card that owns the keyboard is double-ruled in amber while the others stay rounded and muted. Every task is its own outlined tile: the ID and a `SELF-REPORTED` claim mark sit in the top edge, the title shares a row with the state stamp, and the claimant shares a row with the idle meter. Parent tiles show `▾` expanded or `▸` collapsed before their state mark; child tiles step their frame in two cells per level while keeping their right edge, so depth reads at a glance and the meters stay aligned. Only the selected tile is filled, and it is amber-framed while the tree owns the keyboard. State is a stamp: `IN PROGRESS` in teal for work in motion, `REVIEW` and `BLOCKED` in coral for work waiting on you, and `PARTIAL 60%` in amber for partial delivery. From 88 columns every open claim draws a bar on the shared idle meter (10 cells at 100+, 8 at 88-99) with its exact delay, so quiet work stands out. The header bar is the only painted band, the footer is a line of amber keycaps, and `NO_COLOR` keeps every distinction through text, stamps, frames, and attributes.

Mouse clicks select tiles, collapse or expand a parent by clicking its disclosure or state-mark cell, focus the inspector, and run the footer's `q` / `r` / `tab` hints; the wheel moves the tree selection, scrolls the inspector, or steps through a drawer. Hold `Shift` to select terminal text while mouse capture is on. Clicks on the desk are ignored while the task modal, a status picker, or the search line owns the keyboard; the modal closes with `Esc`.

| Environment variable | Effect |
|---|---|
| `NO_COLOR` | Disables color; the header shows a `mono` tag, and text, stamps, frames, and attributes keep every distinction |
| `DYAD_COLOR=always` | Forces color even when `NO_COLOR` is exported; `DYAD_COLOR=never` disables it explicitly |
| `DYAD_NO_MOUSE=1` | Disables mouse capture |
| `DYAD_NO_MOTION=1` | Disables the refresh spinner and eased scrolling |

Pipe `dyad tui` through a non-terminal and it exits with an error instead of drawing a broken frame.

## 🔌 Connecting AI Agents (MCP Setup)

Dyad includes a built-in Model Context Protocol (MCP) server. Pass the `mcp` subcommand to your favorite AI environment.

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
| `list_tasks` | Lists tasks in the resolved project, optionally filtered by status. |
| `get_task_execution_bundle` | Returns a prompt-ready task bundle with metadata, context, claim data, parent, direct children, matching accepted ADRs, and open questions. |
| `create_task` | Creates an unassigned task with optional parent, path scopes, and acceptance criteria. |
| `create_tasks` | Creates multiple tasks with optional per-item context and returns one result per item. |
| `claim_task` | Records self-reported claimant metadata for an `agent_id`. Duplicate claims are allowed and do not block updates. |
| `update_task` | Updates title, description, parent, path scopes, or acceptance criteria without changing lifecycle status or claim data. |
| `update_tasks` | Applies per-item metadata and context updates and returns one result per item. |
| `update_task_status` | Advances task status and records a summary. Partial delivery sets `completion_ratio` (0.1–0.9) and must link an accepted `partial_reason_decision_id`; terminal statuses clear partial tracking. Claim identity is not an authorization gate. |
| `delete_task` | Deletes a leaf task. Tasks with children must be reparented or deleted first. |
| `delete_tasks` | Deletes multiple leaf tasks in input order and returns one result per item. |
| `raise_decision_request` | Creates a proposed decision with context, options, consequences, and path scopes. |
| `list_decisions` | Lists decisions in the resolved project, optionally filtered by status. |
| `get_decision` | Returns one decision record by ID. |
| `update_decision_status` | Accepts or rejects a proposed decision. |
| `supersede_decision` | Marks an accepted decision as superseded by another accepted decision. |
| `raise_open_question` | Creates an open question anchored to a task or path scopes with priority and context. |
| `list_questions` | Lists questions in the resolved project, optionally filtered by status. |
| `get_question` | Returns one question record by ID. |
| `resolve_open_question` | Resolves a question into an accepted ADR and links both records. |

Bulk tools allow partial success. Inspect each result's `error` field rather than relying on a single tool-level failure.

### Planned tools

| MCP Tool | Description & Agent Protocol |
| --- | --- |
| `declare_release` | Registers a milestone release with Git commit metadata. |

## 📦 Context Portability (`export` / `import`)

Share architectural context, task graphs, and decision logs across machines, PRs, or release milestones without cloud dependencies.

```bash
# Export project context to a portable archive bundle
dyad export --output=./releases/v1.0.0-context.dyadpack

# Import context into a new machine and re-anchor file paths
dyad import ./releases/v1.0.0-context.dyadpack --strategy=upsert

```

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
