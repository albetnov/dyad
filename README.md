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

Vim-keybinding navigable interface (`h`/`j`/`k`/`l`) to manage tasks, review agent pull requests, inspect markdown specs, and monitor live agent execution logs directly in your terminal.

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
dyad task add "Implement OAuth middleware" --description "Acceptance notes in Markdown"
dyad task list --status in_progress

# Record advisory claim metadata
dyad task claim TSK-1 --agent claude --harness "Claude Code" --model claude-3-7-sonnet

# Advance the lifecycle
dyad task update TSK-1 --status awaiting_review --summary "Ready for review"

# Edit metadata without changing status or claim data
dyad task edit TSK-1 --title "Implement OAuth 2.1 middleware" --description "Updated notes"
dyad task edit TSK-1 --parent TSK-2
dyad task edit TSK-1 --clear-parent

# Delete a leaf task; tasks with children must be reparented or deleted first
dyad task delete TSK-3

# Bulk forms apply to multiple titles or IDs
dyad task add "First task" "Second task"
dyad task edit TSK-1 TSK-2 --title "Shared title"
dyad task delete TSK-1 TSK-2

```

Add `--json` to any task command for machine-readable output. Bulk commands return per-item results and allow partial success; delete processes IDs in input order.

### 4. Launch the TUI

```bash
# Auto-detects project based on current working directory
dyad

# Or launch global dashboard from anywhere
dyad --global

```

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
| `create_task` | Creates an unassigned task, optionally attached to a parent task. |
| `create_tasks` | Creates multiple tasks and returns one result per item. |
| `claim_task` | Records self-reported claimant metadata for an `agent_id`. Duplicate claims are allowed and do not block updates. |
| `update_task` | Updates title, description, or parent metadata without changing lifecycle status or claim data. |
| `update_tasks` | Applies per-item metadata updates and returns one result per item. |
| `update_task_status` | Advances task status and records a summary. Claim identity is not an authorization gate. |
| `delete_task` | Deletes a leaf task. Tasks with children must be reparented or deleted first. |
| `delete_tasks` | Deletes multiple leaf tasks in input order and returns one result per item. |

Bulk tools allow partial success. Inspect each result's `error` field rather than relying on a single tool-level failure.

### Planned tools

| MCP Tool | Description & Agent Protocol |
| --- | --- |
| `get_task_execution_bundle` | Fetches task spec, path scopes, linked ADRs, and blocking open questions in a single prompt bundle. |
| `raise_open_question` | Flags technical ambiguity and links it to specific file paths (`path_scopes`). |
| `raise_decision_request` | Proposes or records an Architectural Decision Record (ADR) to establish project boundaries. |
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
       Human Developer (TUI)                    AI Agent (MCP)
  ┌─────────────────────────────┐       ┌─────────────────────────────┐
  │ 1. Creates Task & Specs     │       │                             │
  │    (dyad)                   │       │                             │
  └──────────────┬──────────────┘       └──────────────┬──────────────┘
                 │                                     │
                 │            2. Claims Task           │
                 ├────────────────────────────────────►│
                 │     ('claim_task' via MCP)          │
                 │                                     │
                 │        3. Encounters Ambiguity      │
                 │◄────────────────────────────────────┤
                 │     ('raise_open_question')         │
                 │                                     │
  ┌──────────────┴──────────────┐                      │
  │ 4. Resolves Question into   │                      │
  │    Accepted ADR             │                      │
  └──────────────┬──────────────┘                      │
                 │                                     │
                 │     5. Completes Work with Context  │
                 ├────────────────────────────────────►│
                 │   ('update_task_status' -> done)    │
                 │                                     │
  ┌──────────────┴──────────────┐                      │
  │ 6. Inspects & Approves in   │                      │
  │    Terminal UI              │                      │
  └─────────────────────────────┘                      └─────────────────────────────┘

```

## 📄 License

Distributed under the AGPL-3.0 License. See `LICENSE` for more information.
