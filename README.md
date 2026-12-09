# Dyad

**Local-first coordination ledger for developers and AI coding agents.**

> **Dyad Classic is in feature freeze.** The final Classic release will be
> prepared from the `classic` branch. Only release-blocking bug fixes, security
> fixes, release documentation, and release engineering are in scope. See
> [the Classic release plan](docs/classic-release.md).

Dyad keeps tasks, architectural decisions, and open questions in one SQLite ledger outside your repository, and exposes the same records to you in the terminal and to your agents over the Model Context Protocol (MCP). The name is Greek for a pair working as one: the developer and the agents running beside them.

- **Barely anything in your repository.** State and attachments live in `~/.config/dyad/`; a repository gains at most the Dyad section `dyad setup` appends to `AGENTS.md`. If you want a reviewable copy, opt in with `dyad sync` and Dyad maintains a derived raw ledger under the project root.
- **Agents get contracts, not chat history.** Tasks carry path scopes and acceptance criteria, and a prompt-ready bundle already includes the accepted decisions and open questions that touch them.
- **Decisions outlive the session.** Accepted ADRs are immutable, so a rejected pattern stops coming back.
- **Ambiguity has a home.** Park an open question against a task, a release, or a file scope; resolving it produces an ADR.
- **One dashboard.** See what is claimed, blocked, partially delivered, or gone quiet without reading agent logs.
- **One search index.** Query tasks, decisions, questions, and attachments across every registered project.
- **Offline and open source.** AGPL-3.0, no accounts, no telemetry, no network calls.

## Install

```bash
# With Go 1.27+
go install github.com/albetnov/dyad/cmd/dyad@latest

# Or download a prebuilt archive for Linux, macOS, or Windows
# (amd64 and arm64) from https://github.com/albetnov/dyad/releases
# and verify it against checksums.txt.
```

Make sure `$(go env GOPATH)/bin` is on your `PATH`, then confirm the build:

```bash
dyad version
```

### Let your coding agent do the install

Paste this into Claude Code, Cursor, Codex, or any agent with shell access:

```text
Install Dyad on this machine: run
`go install github.com/albetnov/dyad/cmd/dyad@latest`, ensure
"$(go env GOPATH)/bin" is on PATH, then run `dyad setup --yes` in this
repository and confirm with `dyad task list`. Keep Dyad state in
~/.config/dyad/. The only repository files setup may touch are AGENTS.md and,
with project scope, the agent MCP and skill configuration.
```

## Quick start

```bash
cd ~/projects/my-app
dyad register       # bind this repository to the ledger
dyad task add "Implement OAuth middleware" \
  --acceptance "Unit tests pass" --path-scope "internal/auth/**"
dyad                # open the dashboard
```

Bare `dyad` opens the dashboard for the project resolved from the current directory. It has three pages: **Glance** (project status and ranked queues), the **Docket** (task tree and case file), and **Releases**. Press `?` for the full key reference, or `Space` for the key index.

### Optional: Use the web interface

To open the same ledger in a browser on this computer or a phone on your local
network, build the optional Solid 2 client and server from a Dyad source
checkout. Replace `/path/to/dyad` with that checkout's path. This separate
binary leaves the normal `dyad` command unchanged:

```bash
cd /path/to/dyad
(cd internal/web/ui && bun install --frozen-lockfile && bun run build)
go build -tags dyad_web -o /tmp/dyad-web ./cmd/dyad

# Run from your registered application directory
/tmp/dyad-web serve
```

`dyad serve` listens on the local network at port 3923 by default: `DYAD` maps to 3-9-2-3 on a phone keypad. It prints
reachable addresses and a per-run access code; enter that code in the browser
on your phone or computer. Writes apply to the same central ledger as the CLI
and MCP. Use `dyad serve --port 9000` to choose another port, or `dyad serve --listen 127.0.0.1:3923` to restrict access to this
computer. The standard build has no `serve` command or embedded web UI.

## Use it with your agents

Run the setup wizard once per repository:

```bash
dyad setup
```

It registers the repository, wires Dyad's MCP server into each selected agent CLI (detected agents preselected, undetected ones listed and selectable), installs the `dyad-planning` and `dyad-migration` skills, and appends a Dyad section to `AGENTS.md`. Every step is idempotent and existing configuration is merged, never replaced. Use `--yes` for non-interactive defaults, `--scope user|project` to choose where configuration lands, and `--no-mcp`, `--no-skills`, or `--no-agents-md` to skip a step. The wizard offers both skills preselected and installs the ones you keep; `--skills dyad-planning` selects a subset without prompting, and `--no-skills` skips the step entirely. The playbooks ship as `skills/<name>/SKILL.md` in this repository and are embedded in the binary, so a skills-aware CLI can read them from a checkout without running `dyad`.

| Skill | What it does |
| --- | --- |
| [`dyad-planning`](skills/dyad-planning/SKILL.md) | Track meaningful work with tasks and acceptance criteria. |
| [`dyad-migration`](skills/dyad-migration/SKILL.md) | Port existing Markdown specs, task lists, and decision logs into the ledger. |

Run `dyad setup update` to refresh installed skills and Dyad MCP entries for
supported, detected agents and update the managed `AGENTS.md` section. Use
`--scope user|project` to override the configured scope.


To configure a client by hand, add a stdio server named `dyad`:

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

Agents then list and claim tasks, pull a task bundle, attach specs, and raise decisions and questions against the same ledger you are watching.

## Common commands

```bash
# Tasks
dyad task add "Implement OAuth middleware"
dyad task list --status in_progress
dyad task claim TSK-1 --agent claude --harness "Claude Code"
dyad task update TSK-1 --status awaiting_review --summary "Ready for review"
dyad task bundle TSK-1

# Decisions and questions
dyad decision add --title "Use SQLite" --decision "Embedded SQLite" \
  --context "Local-first storage" --option "Postgres" --option "DuckDB"
dyad question add --question "Should tokens rotate?" --task TSK-1 --priority high
dyad question resolve Q-1 --decision "Rotate refresh tokens"

# Releases
dyad release declare --name "First release" --version v1.0.0-beta
dyad release cut REL-1

# Files and search
dyad attachment add TSK-1 ./docs/oauth.md
dyad search refresh tokens

# Context portability and mirrors
dyad export --output=/tmp/snapshot.dyadpack
dyad export --raw /tmp/ledger
dyad import /tmp/snapshot.dyadpack
dyad sync                     # write .dyad/ledger after every ledger write
dyad sync --off               # stop syncing; keep the directory
```

Add `--json` to commands for machine-readable output; `export --raw` writes the directory itself and rejects `--json`. `dyad --help` lists every command, and `dyad <command> --help` documents its flags.

## Where state lives

```text
~/.config/dyad/          # or $XDG_CONFIG_HOME/dyad/
├── config.toml          # UI and setup preferences
├── dyad.db              # tasks, decisions, questions, releases, search index
├── attachments/         # specs, schemas, and mockups, grouped by project
└── exports/             # default destination for .dyadpack snapshots

<repository>/.dyad/ledger/   # only after `dyad sync`
├── dyad-ledger.json         # manifest: format, version, project name/description
├── releases/REL-1.json
├── decisions/DEC-1.json
├── tasks/TSK-1.json
├── questions/Q-1.json
└── attachments/             # metadata plus materialized payloads
```

The raw directory is a deterministic, derived mirror. The XDG database remains authoritative, the mirror is never imported, and `dyad sync --off` leaves the directory in place. Dyad never runs Git; commit the mirror yourself if you want it in history.

Dyad resolves the project from the current directory, so the same commands work in any registered repository and from any subdirectory.

Run `dyad global` to open Global Glance from any directory. It summarizes task status across all registered projects, including projects with no open tasks. Select a project to inspect its root and counts, then press Enter to open that project's existing Glance. On first run, register the current directory or enter another project path.

## Documentation

- `dyad --help` and `dyad <command> --help` — every command and flag.
- `?` inside the dashboard — the full key reference.
- [Technical specification](docs/specification.md) — product requirements and contracts.
- [Architecture](docs/architecture.md) — system boundaries, storage, and data flow.
- [AGENTS.md](AGENTS.md) — the engineering contract for contributors and agents.

## Uninstall

```bash
# Asks separately: remove the binary? clear the config and data?
dyad --uninstall

# Skips the config-clearing prompt
dyad --uninstall --clear
```

## License

Distributed under the AGPL-3.0 License. See [LICENSE](LICENSE) for more information.
