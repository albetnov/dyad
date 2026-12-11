---
version: 1
slug: "gui"
primary_target: "gui"
related_targets: []
---

# Surface: Dyad GUI companion

Scope: the MyGo native desktop app at `gui/` (binary `dyad-gui`): a triage inbox over one Git repository workspace, with filtered views (Ready, In flight, Blocked, All tasks, Decisions, Questions, Releases, Diagnostics, Search) and record detail with guarded actions.
Mode: operate. Audience: the same primary user as the TUI — a developer supervising several agents in one clone — at a desktop, in mixed office light and evening sessions, so surfaces follow the system theme and nothing reads by colour alone.
Job: open the app, land on the oldest item needing a decision, see why it needs one, act, and repeat until the inbox reads all clear.
Constraints: full TUI-v1 capability parity in GUI-native form; separate binary, shared `internal/app` backend, `.dyad/` remains the only source of truth; guarded writes confirm first and reload in place; every pointer action has a keyboard equivalent; no terminal chrome, glyphs, or tile cosplay; no release cutting, artifact promotion/opening, or cross-project aggregation.

## Direction contract

THESIS: One ranked stream, processed to zero. The inbox refuses both the docket-tree-as-home and the dashboard-as-home, and refuses the PM board: Dyad states are derived from files and leases, so they arrive as justified rows, never as draggable cards.
OWN-WORLD: The Docket Desk's state language expanded into native material: amber #ffaf00 focus and attention (light #af5f00), motion teal #00d7af for work in motion (light #008787), held coral #ff5f5f for blocked, stale, and errors, header slate #262626 as the only painted band, system-theme grounds elsewhere. Sans carries headings, buttons, and body; monospace is reserved for IDs, counts, and ages, tabular. Every colour travels with its word; standard native controls throughout.
STORY: The developer opens the GUI on a workspace and is placed on the top item needing a decision. Each row states its stamp and its evidence — claim age, lease state, dependency facts — and offers the one guarded action that resolves it. Acting reloads the stream in place; when nothing remains, the inbox says all clear instead of showing an empty page.
FIRST VIEWPORT: Slate header bar (DYAD, workspace path, Rescan) over a slim rail of views with live counts; the inbox stream owns the center — stamp chip, title, why-line, inline next action — with the first row focused under an amber edge and its action primary. A quiet health strip (index generation, coordinator state, diagnostic count, in words) closes the bottom.
FORM: Triage inbox structure, position 3 of 7 grounded candidates (dealt); seed:c0b17f48a1e2957c.
FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
