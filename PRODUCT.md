# Product

<!-- impeccable:product-schema 1 -->

## Platform

terminal

## Users

Primary: a solo developer running several AI coding agents in parallel terminals, often over `ssh` or inside `tmux`, who needs to know what is claimed, active, blocked, or partially delivered without leaving the terminal or reading agent logs.

Secondary: the coding agents themselves (`Claude Code`, `Cursor`, `omp`, custom MCP clients). Agents never see the TUI; they read and write the same ledger through MCP.

## Product Purpose

Dyad is a local-first ledger shared by a human and AI coding agents: hierarchical tasks, architectural decision records, and open questions, stored once in XDG paths. It exists because agent work drifts when context lives in chat logs; a durable ledger plus prompt-ready bundles keeps decisions and constraints attached to the work.

Success: the developer can decide the next action from the TUI in one look, and an agent can pull a bundle that already contains the accepted ADRs and open questions for a task's path scopes.

## Positioning

One local ledger addressed two ways: a structured MCP/CLI tool surface for agents, and a terminal dashboard for the human, with decisions and questions as first-class records that are injected by path scope. No other local tool combines agent-writable task state, immutable accepted decisions, and open questions in a single database with zero repository files.

## Operating Context

- Terminals: Kitty, Ghostty, tmux, and SSH sessions; dark and light user themes; the shell itself must never paint the terminal background.
- Multi-agent sessions: several agents claim and update tasks while the human watches the same project.
- Work boundaries: commit, review, and release points; partial delivery is normal and must record why via an ADR.
- Storage: `~/.config/dyad/dyad.db` (or `$XDG_CONFIG_HOME/dyad/`); attachments under the same root. Nothing is written into a repository.

## Capabilities and Constraints

- Go; Bubble Tea v2, Lipgloss v2, Bubbles v2. SQLite through GORM; single connection; all I/O off the `Update` loop.
- The TUI shell is read-only today: task tree, inspector, footer hints, mouse, spinner, too-small frame. Task editing, ADR/question drawers, and search are future milestones (P1.8, P1.9).
- Constraints: minimum 60x12; mouse capture on by default with `DYAD_NO_MOUSE=1` off-switch; `NO_COLOR` must keep meaning without color; animation is disabled by `DYAD_NO_MOTION=1`; keyboard reaches every action the mouse reaches.
- Entry point decided: bare `dyad` opens the TUI when stdout is a TTY; `dyad --help` and every CLI subcommand keep working.
- Design scope decided: establish the visual world for the read-only shell and the screen/component grammar future screens inherit, without implementing editing.
- Open decisions: exact set of future screens beyond the inspector (task editing, ADR drawer, question drawer, search, releases, attachments) and whether attachments appear in-shell.
- Platform decided: terminal only. No web or mobile surface is planned.

## Brand Commitments

- Name: Dyad. License: AGPL-3.0.
- Voice: terse, evidence-first engineering. No marketing language, no emoji, no gamification.
- Claim metadata is self-reported; the interface must never imply authenticated identity.

## Evidence on Hand

- Working shell and fixture data in `internal/tui` (goldens at 80x24, 60x24, 50x10); `internal/tui/testdata/*.golden` are the only rendered artifacts.
- Product prose in `README.md`, `agent_native_project_tracker_specification.md`, `AGENTS.md`.
- Real ledger state lives outside the repository in the user's XDG database.
- No logo, imagery, brand assets, customers, benchmarks, or press. Future work must not fabricate them.

## Product Principles

1. The ledger is the source of truth; claims are hints, never authority.
2. Local-first and repository-clean: every feature works offline, in XDG, with no repo files.
3. Agents get machine contracts; humans get legible state. Same data, different surfaces.
4. Read-only trust first: state changes stay explicit and deliberate until the model earns more.
5. Every screen answers "what should I do next" before it answers "what exists".

## Accessibility & Inclusion

- `NO_COLOR` must preserve every distinction through text, symbols, weight, or reverse video; color is never the only encoding.
- Readable at 60x12 and over SSH; no reliance on truecolor, Unicode width assumptions beyond East-Asian-neutral glyphs, or terminal-specific extensions.
- Mouse is an accelerator only: every pointer action has a keyboard equivalent.
