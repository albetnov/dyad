---
version: 1
slug: "internal-tui"
primary_target: "internal/tui"
related_targets: []
---

# Surface: Dyad terminal shell

Scope: the read-only TUI at `internal/tui` (tree, inspector, footer, states) and the screen grammar future screens inherit.
Mode: operate. Audience: a solo developer supervising several agents over SSH/tmux on a dark terminal.
Job: see what is claimed, active, held, or partially delivered, and decide the next action without leaving the terminal.
Constraints: 60x12 floor, `NO_COLOR`, keyboard parity for every pointer action, no state hidden behind a screen, section labels never decorative.

## Direction contract

THESIS: A working timetable for agent labor. Every open record shows how long it has gone without movement, on one shared delay scale. It refuses the bordered two-pane TUI with a status-glyph column: no boxes, no glyph species, nothing behind another screen.

OWN-WORLD: Signal-board palette on the terminal's own ground: tinted band of bg 235 with ink 255, content in the theme's default ink, muted 244, hairlines 238, chartreuse signal 149 for anything in motion, alert red 203 for held or moved-out work. One mono face in four steps: bold record ID, regular title, uppercase tracked section label, tabular durations.

STORY: The developer opens mid-session, reads who holds what and what needs them, sees which open claim has gone quiet longest, and trusts nothing implicitly because claim metadata is printed as `[SELF-REPORTED]`.

FIRST VIEWPORT: Tinted board band (`Dyad maneku` … `updated 2m ago · 1 in flight · 2 held`), one hairline, a left tree whose right edge is an `IDLE` delay rail from 88 columns (state words instead at narrow widths), a right movement card whose masthead is STATUS / CLAIM / WINDOW / PARTIAL above ruled sections, and a tinted footer band of key hints. The focused pane's selection is reverse video; the unfocused pane's is underlined.

FORM: Railway working timetables and the train graph; code-led; the world enters only as type, palette, density, and the delay rail. Navigation stays the shipped tree/inspector/footer.

SIGNATURE: The delay rail — one bar per open claim, flush against a full-height column rule, length is time since that claim last moved, chartreuse while in motion and vermilion when held, scale labelled `IDLE 0 … longest`. Long bar, quiet task. It must encode real timestamps or it is decoration.

seed: seed:e238f1fd629d862b
