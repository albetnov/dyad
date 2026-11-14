# Product

<!-- impeccable:product-schema 1 -->

## Platform

terminal

## Users

Primary: a solo developer running several AI coding agents in parallel terminals, often over `ssh` or inside `tmux`, who needs to know what is claimed, active, blocked, or partially delivered without leaving the terminal or reading agent logs.

Secondary: the coding agents themselves (`Claude Code`, `Cursor`, `omp`, custom MCP clients). Agents never see the TUI; they read and write the same ledger through MCP.

Documentation site: developers learning to install, configure, and use Dyad, including with coding agents. The site gives them a browser-accessible place to find guidance alongside the CLI help and dashboard reference.

## Product Purpose

Dyad is a local-first ledger shared by a human and AI coding agents: hierarchical tasks, architectural decision records, and open questions, stored once in XDG paths. It exists because agent work drifts when context lives in chat logs; a durable ledger plus prompt-ready bundles keeps decisions and constraints attached to the work.

Success: the developer can decide the next action from the TUI in one look, and an agent can pull a bundle that already contains the accepted ADRs and open questions for a task's path scopes.

## Positioning

One local ledger addressed two ways: a structured MCP/CLI tool surface for agents, and a terminal dashboard for the human, with decisions and questions as first-class records that are injected by path scope. No other local tool combines agent-writable task state, immutable accepted decisions, and open questions in a single database with zero required repository files; an opt-in `dyad sync` mirror adds a derived, non-authoritative copy.

## Operating Context

- Terminals: Kitty, Ghostty, tmux, and SSH sessions; dark and light user themes; the shell itself must never paint the terminal background.
- Multi-agent sessions: several agents claim and update tasks while the human watches the same project.
- Work boundaries: commit, review, and release points; partial delivery is normal and must record why via an ADR.
- Storage: `~/.config/dyad/dyad.db` (or `$XDG_CONFIG_HOME/dyad/`); attachments under the same root. Nothing is written into a repository unless the user enables `dyad sync`, which writes a derived raw ledger mirror; Dyad never commits it.

## Capabilities and Constraints

- Go; Bubble Tea v2, Lipgloss v2, Bubbles v2. SQLite through GORM; single connection; all I/O off the `Update` loop.
- The TUI is routed. `Glance` is the initial page: one content-sized `GLANCE` header card pairing the Markdown description and OPEN/ACTIVE/HELD/DONE band with the fourteen-day intake tally, followed by ranked TASKS, QUESTIONS, RELEASES, and FILES queues that pin the first five rows and fill taller cards with the rest of the ranking. `2` opens the Docket (task tree, case-file inspector, task modal, parent and scope sheets, status picker, delete card, decision/question/attachment drawers, project-local search strip, and cross-project FIND card). `R` opens the Releases page, a register and milestone detail with the guarded cut. At constrained sizes the four queues collapse into one LEDGER card with a tab strip; at the 60x12 floor the activity summary and cover collapse into edge labels. Glance edits the project description in a Markdown modal and adds project-owned files through a path-completion picker. Writes run in `tea.Cmd` through the same feature services; FIND stays read-only except for opening a current-project task.
- The attachment drawer reads files in place. `Enter` opens a text or Markdown attachment in a read-only inspector reader: Markdown uses glamour with a ToC rail at wide widths and a `t` contents mode below that, plain text wraps with a line-number gutter, and a 256 KiB window labels itself `PARTIAL`. `h`/`l` move section, `j`/`k` scroll, and `Esc` returns to the list before closing the drawer. Raster images preview inline on terminals that implement the Kitty graphics Unicode placeholder form (Kitty and Ghostty): the reader centers the image, labels the edge `IMAGE WxH`, and prints the source format and size below it. PNG passes through; JPEG, GIF first frame, and WebP are normalized to PNG within the attachment service's decode caps. Unsupported terminals and formats, a 16-color or `NO_COLOR` profile, and oversized images keep the system file manager on `Enter`; `o` reveals any selected file. Editing and upload remain CLI/MCP actions.
- Constraints: minimum 60x12; mouse capture on by default with `DYAD_NO_MOUSE=1` off-switch; `NO_COLOR` must keep meaning without color; animation is disabled by `DYAD_NO_MOTION=1`; inline images are disabled by `DYAD_NO_IMAGES=1`; a session without a terminal marker can force the protocol with `DYAD_IMAGE_PROTOCOL=kitty`, and tmux needs `allow-passthrough on`; keyboard reaches every action the mouse reaches.
- Release milestones are declared and assigned through CLI/MCP. The TUI `RELEASES` page shows a register and the selected milestone with its work set, Git metadata, blockers, and cut action; `Enter` cuts a clean planned release or arms a forced cut when critical questions remain, and moving the selection disarms. Forced cuts are recorded. Git commit, tag, and remote values are caller-supplied; Dyad never runs Git for release metadata. The separate opt-in `dyad sync` mirror never runs Git either; it only exports files.
- Context portability is CLI-only: `dyad export` writes a `.dyadpack` archive, a sanitized JSON graph, or a deterministic raw ledger directory with `--raw`; `dyad import` merges a snapshot into the project resolved from `$PWD` with `upsert`, `overwrite`, or `skip`. Attachments are re-anchored into the local XDG store; project roots and absolute paths never travel. Import is one SQLite transaction and never rewrites another project's records.
- `dyad sync` opts a project into automatic export: every successful ledger mutation from CLI, MCP, or TUI writes the raw directory under the project root (default `.dyad/ledger`). The XDG database remains authoritative and the mirror is never read back; `--off` stops automatic export without deleting the directory. Dyad never runs Git; the user commits the mirror if they want it in history. An export failure is reported and never fails the ledger mutation.
- Claims are advisory and reclaimable: `U` in the TUI forcibly returns a non-terminal task to `unassigned` and clears all claim metadata; finished tasks reject the action. An `in_progress` task whose claim has not moved for more than 24 hours carries a passive `STALE CLAIM` badge. Path scopes use segment globs plus recursive `**`, and the shared pathscope layer strips a known project root before comparing concrete paths.
- Entry point decided: bare `dyad` opens the TUI; `dyad --help`, `dyad -h`, and `dyad help` print the command list without launching it, and every CLI subcommand keeps working. A non-terminal stdout exits with the dashboard's terminal error (DEC-18).
- Design scope decided: the docket-desk world — case-file cards, stamp chips, one idle meter, one painted header bar, and one data-only tally ramp — covers the routed shell: the Glance cover and LEDGER tabs, the release register, the centred task and profile modals, the path sheet, and the editing grammar (boxed fields, parent and scope sheets, status picker, record drawers, search strip) that future screens inherit.
- Deferred deliberately: project descriptions are not indexed in cross-project FTS (DEC-28); task attachment upload remains on CLI/MCP while project-owned files can be added from Glance (DEC-29); project files are read-only after upload, with delete, rename, and caption edits left out (DEC-30), while project-owned files now share the attachment drawer's text, Markdown, and image reader plus system open (DEC-67). The remaining open decision is decision lifecycle changes in the shell; cross-project FTS has an in-shell FIND card, tasks keep their attachment drawer, and releases now have a guarded page.
- The Dyad application runs in the terminal. The documentation site in `docs/` is a separate web surface that shares this product context; its Astro scaffold is not yet substantive documentation.

## Brand Commitments

- Name: Dyad. License: AGPL-3.0.
- Voice: terse, evidence-first engineering. No marketing language, no emoji, no gamification.
- Claim metadata is self-reported; the interface must never imply authenticated identity.

## Evidence on Hand

- Image preview reads, PNG normalization, protocol encoding, and reader transitions are covered by tests in `internal/attachment`, `internal/tui/termimage`, and `internal/tui`.
- Working shell, editing flows, and fixture data in `internal/tui` (goldens at 120x30, 100x28, 90x24, 80x24, 60x24, 60x12, and 50x10, including Glance, tabbed ledger, profile and path modals, form, drawer, FIND, attachment list, attachment reader, release page, and local-search frames); `internal/tui/testdata/*.golden` are the only rendered artifacts.
- Product prose in `README.md` and `AGENTS.md`; the authoritative technical specification is attached to task TSK-38 in the Dyad ledger.
- Real ledger state lives outside the repository in the user's XDG database; the optional raw mirror is derived and covered by export, ledgersync, and end-to-end CLI tests.
- Attachment storage, FTS5 indexing, and cross-project search are covered by service, repository, CLI, MCP, bundle, and inspector tests in `internal/attachment`, `internal/search`, and `internal/store/sqlite`.
- Release milestones, guarded cuts, critical-question blockers, Git metadata, and task/question associations are covered by service, repository, CLI, and MCP tests in `internal/release`, `internal/question`, `internal/task`, and `internal/store/sqlite`.
- TUI release goldens pin the planned, blocked, armed, and cut page states at 120x30, 80x24, and 60x12, in colour and monochrome; attachment-reader goldens pin the Markdown rail, narrow body, ToC mode, and reader footers at 120x30, 80x24, and 60x12, in colour and monochrome; transition tests cover selection-preserving reloads, origin-return, and forced-cut arming. Glance goldens cover the combined cover-and-tally header, queues, tab strip, empty/loading/error states, and profile modals at 120x30, 120x40, 160x50, 100x28, 80x24, 80x32, 60x24, and 60x12. `internal/glance` ranking and window boundaries and `internal/pathcomplete` completion, ignore precedence, explicit typing, caching, and cancellation have table tests. The attachments owner migration is tested against a legacy NOT NULL database, and project profile/files round-trip through export/import.
- No logo, imagery, brand assets, customers, benchmarks, or press. Future work must not fabricate them.

## Product Principles

1. The ledger is the source of truth; claims are hints, never authority.
2. Local-first and repository-clean: every feature works offline, in XDG; the only repository-local state is an opt-in, derived `dyad sync` mirror.
3. Agents get machine contracts; humans get legible state. Same data, different surfaces.
4. Explicit writes: every mutation is deliberate, submitted from a form or a single action, and validated by the same services as the CLI and MCP; claims are self-reported hints, never authority.
5. Every screen answers "what should I do next" before it answers "what exists".

## Accessibility & Inclusion

- `NO_COLOR` must preserve every distinction through text, symbols, weight, or reverse video; color is never the only encoding.
- Readable at 60x12 and over SSH; no reliance on truecolor, Unicode width assumptions beyond East-Asian-neutral glyphs, or terminal-specific extensions.
- Mouse is an accelerator only: every pointer action has a keyboard equivalent.
