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
- The TUI shell edits the ledger: task tree, case-file inspector (including the rendered Markdown description and the selected task's attachments), a centred modal task form with a boxed textbox, chevron-select parent and scope pickers, and criteria/description textareas, status picker, claim and delete actions, decision, question, attachment, and release drawers, live project-local tree search, a cross-project `Ctrl+F` FIND card, footer hints, mouse, spinner, too-small frame. `DESC` is a Markdown document that takes the rows the other fields leave (up to eight), and `Ctrl+P` renders it with glamour in the same card. Writes run in `tea.Cmd` through the feature services; find results are read-only except for opening a current-project task. Attachment upload and release declaration remain CLI/MCP-only.
- Constraints: minimum 60x12; mouse capture on by default with `DYAD_NO_MOUSE=1` off-switch; `NO_COLOR` must keep meaning without color; animation is disabled by `DYAD_NO_MOTION=1`; keyboard reaches every action the mouse reaches.
- Release milestones are declared and assigned through CLI/MCP. The TUI `RELEASES` drawer browses milestones with their work set, Git metadata, and blockers; `Enter` cuts a clean planned release or arms a forced cut when critical questions remain. Forced cuts are recorded. Git commit, tag, and remote values are caller-supplied; Dyad never runs Git for them.
- Context portability is CLI-only: `dyad export` writes a `.dyadpack` archive or sanitized JSON graph, and `dyad import` merges it into the project resolved from `$PWD` with `upsert`, `overwrite`, or `skip`. Attachments are re-anchored into the local XDG store; project roots and absolute paths never travel. Import is one SQLite transaction and never rewrites another project's records.
- Claims are advisory and reclaimable: `U` in the TUI forcibly returns a non-terminal task to `unassigned` and clears all claim metadata; finished tasks reject the action. An `in_progress` task whose claim has not moved for more than 24 hours carries a passive `STALE CLAIM` badge. Path scopes use segment globs plus recursive `**`, and the shared pathscope layer strips a known project root before comparing concrete paths.
- Entry point decided: bare `dyad` opens the TUI; `dyad --help`, `dyad -h`, and `dyad help` print the command list without launching it, and every CLI subcommand keeps working. A non-terminal stdout exits with the dashboard's terminal error (DEC-18).
- Design scope decided: the docket-desk world — case-file cards, stamp chips, one idle meter, one painted header bar — covers the base shell and the editing grammar (the centred task modal and its boxed fields, parent and scope sheets, status picker, record and release drawers, search strip) that future screens inherit.
- Open decisions: decision lifecycle changes in the shell; whether attachment upload belongs in the TUI. Cross-project FTS now has an in-shell FIND card, attachments have an inspector drawer, and releases have a guarded drawer.
- Platform decided: terminal only. No web or mobile surface is planned.

## Brand Commitments

- Name: Dyad. License: AGPL-3.0.
- Voice: terse, evidence-first engineering. No marketing language, no emoji, no gamification.
- Claim metadata is self-reported; the interface must never imply authenticated identity.

## Evidence on Hand

- Working shell, editing flows, and fixture data in `internal/tui` (goldens at 120x30, 90x24, 80x24, 60x24, 60x12, and 50x10, including form, drawer, FIND, attachment, release, and local-search frames); `internal/tui/testdata/*.golden` are the only rendered artifacts.
- Product prose in `README.md` and `AGENTS.md`; the authoritative technical specification is attached to task TSK-38 in the Dyad ledger.
- Real ledger state lives outside the repository in the user's XDG database.
- Attachment storage, FTS5 indexing, and cross-project search are covered by service, repository, CLI, MCP, bundle, and inspector tests in `internal/attachment`, `internal/search`, and `internal/store/sqlite`.
- Release milestones, guarded cuts, critical-question blockers, Git metadata, and task/question associations are covered by service, repository, CLI, and MCP tests in `internal/release`, `internal/question`, `internal/task`, and `internal/store/sqlite`.
- TUI release goldens pin the planned, blocked, armed, and cut drawer states at 120x30, 80x24, and 60x12, in colour and monochrome; transition tests cover selection-preserving reloads and forced-cut arming.
- No logo, imagery, brand assets, customers, benchmarks, or press. Future work must not fabricate them.

## Product Principles

1. The ledger is the source of truth; claims are hints, never authority.
2. Local-first and repository-clean: every feature works offline, in XDG, with no repo files.
3. Agents get machine contracts; humans get legible state. Same data, different surfaces.
4. Explicit writes: every mutation is deliberate, submitted from a form or a single action, and validated by the same services as the CLI and MCP; claims are self-reported hints, never authority.
5. Every screen answers "what should I do next" before it answers "what exists".

## Accessibility & Inclusion

- `NO_COLOR` must preserve every distinction through text, symbols, weight, or reverse video; color is never the only encoding.
- Readable at 60x12 and over SSH; no reliance on truecolor, Unicode width assumptions beyond East-Asian-neutral glyphs, or terminal-specific extensions.
- Mouse is an accelerator only: every pointer action has a keyboard equivalent.
