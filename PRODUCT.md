# Product

<!-- impeccable:product-schema 1 -->

## Platform

Terminal CLI and Bubble Tea TUI, plus `dyad-gui`, a MyGo native desktop
companion app (macOS/Windows/Linux), with Git-hosted Markdown workspaces.
Mobile targets in the GUI scaffold's configuration are not product targets.

## Users

Primary: a developer coordinating work across several AI agents in one clone
and its linked worktrees. They need a clear view of task state and enough
context to choose the next action.

Secondary: coding agents that read and update the same versioned workspace
documents through shell commands and ordinary file edits.

The GUI companion serves the same primary user; it is another surface over
the same task documents, not a separate audience or product.

## Product purpose

Dyad keeps durable tasks, architectural decisions, open questions, and project
context in `.dyad/` Markdown. Git carries those records between developers and
clones. A local index supports search; local coordination state guards claims
and lifecycle changes inside one clone and its linked worktrees.

Success: a developer can see what is ready, active, blocked, or complete in the
terminal or the desktop GUI, and a fresh agent can resolve a task to the
smallest relevant set of files without loading the whole project history.

## Product boundaries

- Repository documents are the authority for durable project knowledge.
- Index data is disposable and reconstructable. Leases and operation journals
  are local operational state, not cross-clone assignment authority.
- An organization's issue or pull-request tracker assigns work across clones.
  Dyad coordinates agents only inside one clone and its linked worktrees.
- The Classic migration command reads the Classic XDG ledger through the
  explicit importer and writes only to a selected new-workspace destination.
- No account, telemetry, hosted service, distributed claims, MCP server, or
  optional web runtime is part of this release.

## Capabilities

- Safely initialize and validate `.dyad/` workspaces.
- Search current workspace documents and resolve bounded task context.
- View task hierarchy, readiness, diagnostics, and guarded lifecycle actions in
  the TUI.
- The desktop GUI companion (`dyad-gui`, in `gui/`) presents the same
  workspace state and guarded actions over the same services and documents:
  a ranked triage inbox with filtered views and record detail, carrying the
  TUI's capability scope in GUI-native form. It ships as a separate binary
  from the `dyad` CLI/TUI.
- Coordinate leases and recover local operations through an XDG state adapter.
- Dry-run and explicitly apply a one-way Classic migration while preserving
  the original database, attachments, and project directories.

## Operating context

- Terminals include Kitty, Ghostty, tmux, and SSH sessions.
- Several agents may work in linked worktrees of one clone; separate clones
  have independent coordination state.
- `.dyad/` is intended for Git. Local index, cache, leases, and journals stay in
  platform cache/state directories.
- Documents may be reviewed, edited, merged, and validated as ordinary files.
  Dyad never stages, commits, pushes, or resolves same-document merge
  conflicts.

## Constraints

- Go, Bubble Tea v2, Lipgloss v2, and Bubbles v2; MyGo for the native GUI.
- All blocking I/O runs outside Bubble Tea `Update`; GUI work runs off the
  MyGo main thread and writes signals only from handlers.
- The TUI remains usable at 60x12 and with `NO_COLOR`.
- Experimental command compatibility is not promised before stable `v1.0.0`.
- The first distribution is planned as `v1.0.0-preview.1`; no Homebrew tap is
  planned initially.

## Brand commitments

- Name: Dyad. License: AGPL-3.0. GUI companion binary: `dyad-gui`.
- Voice: concise, direct, and evidence-first.
- Claim metadata is self-reported; the interface must not imply authenticated
  identity.

## Evidence on hand

- Product contract and architecture: `docs/new-dyad.md`,
  `docs/architecture-new-dyad.md`.
- Incumbent TUI world and surface briefs: `DESIGN.md`,
  `.impeccable/surfaces/internal-tui.md`.
- GUI: `gui/` (built MyGo app) with implementation captures in
  `.impeccable/review/` and its surface brief in `.impeccable/surfaces/gui.md`;
  light-theme pixels are code-evidenced (LightDark tokens) — see the brief.

## Product principles

1. Durable project knowledge belongs in readable, versioned files.
2. Derived state can be rebuilt; uncertain local ownership fails closed.
3. Agents and humans use the same task documents through different surfaces.
4. Cross-clone assignment belongs to the organization's existing tracker.
5. Every screen should make the next useful action easy to identify.

## Accessibility

- `NO_COLOR` must preserve meaning through text, symbols, or weight.
- Keep the TUI readable at 60x12 and over SSH.
- Mouse is an accelerator; every pointer action has a keyboard equivalent.
- The GUI keeps state readable in text (never color alone) and gives every
  pointer action a keyboard equivalent.
