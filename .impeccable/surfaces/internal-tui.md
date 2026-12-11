---
version: 1
slug: "internal-tui"
primary_target: "internal/tui"
related_targets: []
---

---
version: 1
slug: "internal-tui"
primary_target: "internal/tui"
related_targets: []
---

---
version: 1
slug: "internal-tui"
primary_target: "internal/tui"
related_targets: []
---

# Surface: Dyad terminal shell

Scope: the routed TUI at `internal/tui`: the Global Glance command surface (cross-project cover, project roster, and project detail), the project-local Glance page (project cover, activity tally, ranked ledger queues, profile, file-picker, and project-file reader modals), the Docket page (tree, inspector, task modal, drawers, FIND), the Releases page (register and milestone detail), and the screen grammar future screens inherit.
Mode: operate. Audience: a solo developer supervising several agents over SSH/tmux on a dark terminal.
Job: from any directory, see the state of every registered project and choose where to work; inside a project, see its context, claimed, active, held, or partial work, read task files, inspect release blockers, and decide the next action without leaving the terminal.
Constraints: 60x12 floor, `NO_COLOR`, keyboard parity for every pointer action, one painted band, no terminal background fill, claim metadata always marked self-reported, cross-project find is read-only except for opening a current-project task, task attachment upload and release declaration stay on the CLI/MCP, project-owned file upload and description edits happen in the shell, project file mutation beyond add, inspect, preview, and system open is deferred (DEC-67), project descriptions are not indexed in cross-project FTS, and attachment reading stays read-only: text and Markdown preview in the inspector, raster images preview inline on Kitty and Ghostty, other non-text opens the system file manager.

## Direction contract

THESIS: The docket desk — a flat, ledged desk of case files. Every panel is a card with its name set into the top edge; the file in hand is double-ruled and amber, the rest are rounded and grey. State is a stamp, never a mood. It refuses the borderless two-pane TUI that reads as an interactive CLI: no bare greys, no unpadded panes, no colour without a job.

OWN-WORLD: Docket amber (214/130) for focus and attention, motion teal (43/30) for work in motion only, held coral (203/124) for blocked, review, errors, and urgent questions, on the terminal's own ground. Greys build the desk: header slate 235/253 (the only full-width band), inset 236/254 for wells, selection 237/252 for the filled selected tile, border 238/250 for card frames and the meter track, muted 245/240 for IDs, tile frames, and labels, tile-muted 250/240 for claimant metadata. One mono face in four steps: card title, record title, body, uppercase label.

STORY: The developer opens on the Glance cover sheet, reads project context, the last fortnight's intake, and the four queues, opens the exact record in one keystroke, and trusts nothing implicitly because claim metadata never appears without a self-reported mark.

FIRST VIEWPORT: A slate header bar (`Dyad maneku` … `updated 2m ago`, `1 in flight`, `2 held`, `5 records` as stamps), then one full-width `GLANCE` card pairing the rendered project description and `OPEN` / `ACTIVE` / `HELD` / `DONE` band on the left with the fourteen-day tally on the right, followed by four ranked cards (`TASKS`, `QUESTIONS`, `RELEASES`, `FILES`) with one focused queue, one filled row and `▌` tab, and a right-aligned stamp or owner-age pair. The header is content-sized; the queues take the reclaimed rows. At 80 columns the four queues become one `LEDGER` card behind a tab strip; at 60x12 only the strip and its rows remain, with the intake total in the edge.

FORM: A clerk's docket desk and a case-file folder; code-led; the world enters only as frames, insets, stamps, type, one measured meter, and one data-only tally ramp. `1` / `2` switch between Glance and the Docket; `R` opens the Releases register, and `Esc` returns to the origin page. Creating or editing a task and editing the project cover raise one centred modal of boxed fields over the page, with chevron selects, textareas, a Markdown preview, and a path-completion sheet. `Ctrl+F` opens the cross-project FIND card in the inspector and `/` filters the current tree; `f` opens the selected task's ATTACHMENTS drawer, whose empty state prints the exact CLI command. Project-owned files from the Glance `FILES` queue open the same drawer as a centered card over the page, with the clicked file selected; `Esc` returns from the reader and closes the card. `Enter` turns a text or Markdown attachment into a read-only reader in the inspector: glamour Markdown with a ToC rail at wide widths or a `t` contents mode below 60 content cells, plain text with a line-number gutter, and a 256 KiB `PARTIAL` window; `Esc` returns to the list. Non-text files open the system file manager with `Enter`, and `o` reveals any selected file. The release page's `Enter` cuts a clean planned release or arms a forced cut on a blocked one. On Kitty or Ghostty, `Enter` on a raster image turns the same reader into a centered placeholder block with `IMAGE WxH` in the edge and `PNG · size` beneath it; unsupported terminals, profiles, and formats keep the system-open fallback.

SIGNATURE: The idle meter — one bar per open claim on a fixed scale, length is time since that claim last moved, teal while in motion and coral when held, scale labelled in the card's top edge. Long bar, quiet task. It must encode real timestamps or it is decoration. The Glance tally is the only chart: one series of records created per local day, fourteen columns, a block ramp, no gridlines or series colours; it measures intake, never velocity.

### Global Glance

THESIS: One shared cover shows the state of every registered project before the user chooses where to work. It preserves the current `dyad` project-local startup and makes cross-project entry explicit as `dyad global`.

OWN-WORLD: Inherit the Docket Desk unchanged: terminal ground, one slate header band, framed transparent cards, mono type, amber selection, teal active work, coral held work, and no color without a state.

STORY: A developer starting from any directory scans aggregate task states, selects a project, reads its detail, then explicitly opens that project's existing Glance without changing the working directory.

FIRST VIEWPORT: The header names `DYAD / GLOBAL GLANCE`; a full-width aggregate `OPEN / ACTIVE / HELD / DONE` band leads the project roster. Each roster row carries its description and four task counts. A right-side `PROJECT DETAIL` card follows the selected row with its root, description, and counts. At constrained widths the roster and detail become sequential views; at 60x12 the aggregate band and project rows remain navigable.

FORM: A project roster beside a selected-project case file, ranked alphabetically so zero-open projects stay visible. Move with `j` / `k`; the detail follows selection; `Enter` opens the selected project's local Glance as a separate action. Empty registry offers current-directory registration and an explicit path. This is the assigned Global Cover structure, built code-led inside the established TUI world; seed:2818128a2694c1b8.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance

### Project Glance (redesign, confirmed shape brief)

Scope of this contract: the project-local Glance page only (`glanceBody` in `internal/tui/view.go`). It supersedes the Glance parts of FIRST VIEWPORT / SIGNATURE above (project cover, four ranked queues), which describe a Glance the code never implemented. The fourteen-day tally returns in secondary form (below) at the user's request after the first build felt empty. The dashboard-model redesign (confirmed shape brief, Structure C) then moved the band to a full-width header and assembled rail panels into one dashboard model. Docket, Releases, modals, and all other surfaces are untouched.

THESIS: Next action, drawn. Glance refuses the label/value dump: state proportions are a segmented bar you read by eye across the dashboard header, ready work is the largest thing on screen below it, and everything else is demoted to an attention zone, one quiet intake tally, and a health strip — all assembled by one dashboard model and rendered purely.

OWN-WORLD: Docket Desk unchanged — amber focus, teal motion, coral held, stamps with words, double-ruled focused card, terminal ground, one painted header band. Band segments use distinct block glyphs (`▓` open, `█` active, `▒` held, `░` done) so `NO_COLOR` keeps the proportions.

STORY: The developer opens Glance, sees how much work is open/active/held/done as lengths, spots blocked tasks and critical questions in ATTENTION, claims/opens the top ready task in one keystroke, and treats validity/coordination/index as a quiet strip at the rail's foot.

FIRST VIEWPORT: A full-width GLANCE band header card (proportional bar with centered % stamp labels + worded legend) heads every size. At 80x24+ an OVERVIEW rail (ATTENTION rows, remaining open questions, the fourteen-day ACTIVITY tally drawn whole from created_at, health strip pinned to the bottom) sits beside the full-height READY TASKS hero card with its bottom count line. Below 80 columns one OVERVIEW card stacks ready queue, attention, questions, activity when height allows, health pinned to the bottom. At 60x12 the band card drops its legend row, the tally never renders, health yields to attention, at least two ready rows always survive, and budget-hidden rows are counted in their section heading. Rail panels are assembled once into the dashboard model on load/resize/background change; rendering never re-derives them.

FORM: Code-led inside the established world; structure A "Ready-first split" (seed: none (pinned) "A — Ready-first split (Recommended)"), later amended by the dashboard redesign (Structure C: band header over OVERVIEW rail + ready hero) and by focusable ATTENTION (`Tab` toggles READY TASKS <-> ATTENTION; `j`/`k` move in the focused list; `Enter` opens the blocked task or the critical question's anchored task). No other new keys, no new data sources.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
