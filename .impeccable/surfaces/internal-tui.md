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

Scope: the TUI at `internal/tui` (tree card, inspector card, footer, states, editing, the cross-project FIND card, and the ATTACHMENTS and RELEASES drawers) and the screen grammar future screens inherit.
Mode: operate. Audience: a solo developer supervising several agents over SSH/tmux on a dark terminal.
Job: see what is claimed, active, held, or partially delivered, find prior context across every registered project, read a task's stored files, inspect release blockers and cut a milestone, and decide the next action without leaving the terminal.
Constraints: 60x12 floor, `NO_COLOR`, keyboard parity for every pointer action, no state hidden behind a screen, one painted band, no terminal background fill, claim metadata always marked self-reported, cross-project find is read-only except for opening a current-project task, and attachment upload plus release declaration stay on the CLI/MCP.

## Direction contract

THESIS: The docket desk — a flat, ledged desk of case files. Every panel is a card with its name set into the top edge; the file in hand is double-ruled and amber, the rest are rounded and grey. State is a stamp, never a mood. It refuses the borderless two-pane TUI that reads as an interactive CLI: no bare greys, no unpadded panes, no colour without a job.

OWN-WORLD: Docket amber (214/130) for focus and attention, motion teal (43/30) for work in motion only, held coral (203/124) for blocked, review, errors, and urgent questions, on the terminal's own ground. Greys build the desk: header slate 235/253 (the only full-width band), inset 236/254 for wells, selection 237/252 for the filled selected tile, border 238/250 for card frames and the meter track, muted 245/240 for IDs, tile frames, and labels, tile-muted 250/240 for claimant metadata. One mono face in four steps: card title, record title, body, uppercase label.

STORY: The developer opens mid-session, reads who holds what and what needs them from the cards, sees which open claim has gone quiet longest on the meter, and trusts nothing implicitly because claim metadata never appears without a self-reported mark.

FIRST VIEWPORT: A slate header bar (`Dyad maneku` … `updated 2m ago`, `1 in flight`, `2 held`, `5 records` as stamps), then two cards: the focused `TASKS` card double-ruled in amber, holding a list of outlined task tiles on the terminal's own ground — ID and `SELF-REPORTED` in each tile's top edge, title and stamp on the first content row, claimant beside a 10-cell idle meter and its delay on the second, parent tiles carrying `▾` or `▸` before the state mark, child tiles stepping their frame in two cells per level, only the selected tile filled and amber-framed with the `▌` tab, the meter scale captioned `IDLE 0 · 20m` in the card edge; and the record's case-file card, named `TSK-2  OAuth middleware` in its top edge, opening with `IN PROGRESS` and `PARTIAL 60%` stamps above the claim and window rows; a plain footer of amber keycaps. At 60 columns the same grammar collapses to one card, keeps the tiles' stamps, and drops the meter.

FORM: A clerk's docket desk and a case-file folder; code-led; the world enters only as frames, insets, stamps, type, and one measured meter. Navigation stays the shipped tree/inspector/footer; creating or editing a task raises one centred modal of boxed fields over the desk, with chevron selects and textareas. `Ctrl+F` opens the cross-project FIND card in the inspector and `/` filters the current tree; `f` opens the selected task's ATTACHMENTS drawer, whose empty state prints the exact CLI command; `R` opens the RELEASES drawer, where `Enter` cuts a clean planned release or arms a forced cut on a blocked one.

SIGNATURE: The idle meter — one bar per open claim on a fixed scale, length is time since that claim last moved, teal while in motion and coral when held, scale labelled in the card's top edge. Long bar, quiet task. It must encode real timestamps or it is decoration.
