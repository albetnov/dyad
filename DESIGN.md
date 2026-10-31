---
name: Dyad
description: Local-first task ledger for humans and coding agents, rendered as a working timetable in the terminal.
colors:
  signal-chartreuse: "#afd700"
  alert-vermilion: "#ff5f5f"
  band-slate: "#262626"
  bone-ink: "#eeeeee"
  tunnel-grey: "#808080"
  rule-grey: "#444444"
  light-signal: "#5f8700"
  light-alert: "#af0000"
typography:
  band:
    fontFamily: "terminal monospace"
    fontSize: "1em"
    fontWeight: 700
  heading:
    fontFamily: "terminal monospace"
    fontSize: "1em"
    fontWeight: 700
  body:
    fontFamily: "terminal monospace"
    fontSize: "1em"
    fontWeight: 400
  label:
    fontFamily: "terminal monospace"
    fontSize: "1em"
    fontWeight: 400
    letterSpacing: "none (uppercase tracked by case, not spacing)"
spacing:
  pane-gutter: "2 cells"
  masthead-column: "8 cells + 2 cells"
  section-item-indent: "2 cells"
  rail: "16 cells at 100+ columns"
components:
  band:
    backgroundColor: "{colors.band-slate}"
    textColor: "{colors.bone-ink}"
    padding: "0 1 cell"
  rule:
    backgroundColor: "transparent"
    textColor: "{colors.rule-grey}"
    height: "1 row"
  tree-row-selected:
    backgroundColor: "inverse video"
    textColor: "inverse of terminal foreground"
  rail-bar-active:
    backgroundColor: "{colors.signal-chartreuse}"
    height: "1 cell"
  rail-bar-held:
    backgroundColor: "{colors.alert-vermilion}"
    height: "1 cell"
---

# Design System: Dyad

## Overview

**Creative North Star: "The Working Timetable"**

Dyad's terminal shell is a working timetable for agent labor. A developer supervising several agents sees one board: who holds what, what moved, and what is waiting on a human. The system carries that idea through palette, type, density, and one signature move — the delay rail — and refuses everything a timetable would never do: boxes, decorative glyph species, drawers that hide state, or color as the only carrier of meaning.

The ground belongs to the terminal, never to the app. Content sits in the theme's own ink, while a fixed slate band owns the top and bottom of the frame. Color appears as two data signals (chartreuse for motion, vermilion for anything held) and as filled rail cells; the band is the only large colored field.

**Key Characteristics:**
- One monospace voice in four fixed steps, never a costume of "technical".
- A band, two hairlines, and whitespace carry structure. No boxes, no box-drawing borders.
- State is text first: `in_progress`, `blocked`, `[SELF-REPORTED]`, `!` — color is reinforcement.
- The rail measures delay, not history: only open claims draw a bar.
- Density is ruled and exact: fixed label column, tabular IDs, aligned rail.

## Colors

The palette is a signal board on the terminal's own ground: two saturated data colors, one fixed slate field, and theme-owned ink.

### Primary
- **Signal Chartreuse** (#afd700, ANSI 149): the in-motion signal. Used for the in-progress mark `·`, the claim-window bar of a task being worked, and nothing else. On light backgrounds it resolves to **Light Signal** (#5f8700, ANSI 64).
- **Alert Vermilion** (#ff5f5f, ANSI 203): anything waiting on the human — blocked, awaiting review, a failed load, a high-priority question, and the held count in the band. On light backgrounds it resolves to **Light Alert** (#af0000, ANSI 124).

### Neutral
- **Bone Ink** (#eeeeee, ANSI 255): text inside the band only, because the band paints its own ground.
- **Band Slate** (#262626, ANSI 235): the band and footer field. Always dark, whatever the terminal ground; it is the one surface the app paints.
- **Tunnel Grey** (#808080, ANSI 244): labels, section headings, timestamps, secondary metadata. On light backgrounds it resolves to ANSI 240.
- **Rule Grey** (#444444, ANSI 238): hairline rules and closed claim bars. On light backgrounds ANSI 250.
- Content ink is the terminal's default foreground; the app does not override it.

### Named Rules
**The Signal-Only Rule.** Saturated color marks state, never decoration. If a cell is chartreuse or vermilion, a reader can name the state it encodes.

**The One Field Rule.** The band is the only large colored field. Panes are never tinted; selection is reverse video, not a colored slab.

## Typography

**Display Font:** terminal monospace (user's configured face)
**Body Font:** the same face
**Label Font:** the same face, uppercase

**Character:** One voice, four steps. The interface never imitates a poster or a code editor's chrome; it borrows the register of a timetable: figures aligned, labels tracked by case, values plain.

### Hierarchy
- **Band** (bold, 1em, single row): product name, project, live counts. Fixed bone ink on band slate.
- **Heading** (bold, 1em): the selected record's ID and title, pinned at the top of the inspector.
- **Body** (regular, 1em): values, titles, scopes, criteria, decisions, questions.
- **Label** (regular, 1em, uppercase): masthead labels and section headings in tunnel grey. Uppercase is the tracking; no added letter spacing.

### Named Rules
**The Four Steps Rule.** A screen uses band, heading, body, and label and nothing between. Emphasis comes from weight and case, never from size tricks.

**The Tabular Rule.** IDs, counts, durations, and rail cells are padded to fixed widths so columns compare down the screen.

## Layout

A fixed frame: band (1 row), hairline (1), content, hairline (1), band footer (1). Content height is terminal height minus four.

- **Wide (80+ columns):** tree left, inspector right, separated by two blank cells. Tree width is `clamp(40% of width, 28, 40)`.
- **Rail branch (88+ columns):** the tree keeps the rail and its width becomes `clamp(45% of width, 44, 64)`. The rail takes the rightmost 16 cells at 100+ columns and 10 cells at 88-99, with a one-cell gap. Titles truncate with `...` before the rail may shrink.
- **Narrow (below 80 columns):** one pane at a time, toggled with `Tab`; `Esc` returns to the tree. The tree reserves a 9-cell right-aligned state column so no state hides behind the pane toggle.
- **Floor (below 60x12):** a truthful size message replaces the shell.
- **Inspector:** a pinned heading row, then the movement card: label column 8 cells, two-cell gap, value. Sections indent their items two cells and sit under a blank line.
- **Rhythm:** hairlines only at frame edges and once between the masthead and the card body. No rule between sections; whitespace does that work.

## Elevation & Depth

There are no shadows. Depth is tonal and positional: the fixed dark band above and below, a reverse-video selection, hairline rules, and filled rail cells. Nothing floats; every element occupies the terminal grid.

## Shapes

No borders, no rounded corners, no boxes. The only drawn geometry is the full-width hairline, the one-cell state mark (`·`, `!`), the reverse-video selection row, and horizontal claim bars made of filled background cells. A mark never gets a second glyph species: needs-you is `!`, in-motion is `·`, everything else is blank.

## Components

### Band
The signal board. Left: `Dyad` in bold bone plus the project name. Right: ledger freshness (`updated 2m ago`, or `updated just now`), `N in flight`, `N held` (vermilion count when non-zero), and the record count at 80+ columns. Loading replaces the counts; a load error replaces them with `! message` in vermilion. The band always fills the width.

### Hairline
One row of `─` in rule grey at full frame width. It is the only rule the frame owns.

### Task tree
Rows are `mark indent ID title`, plus a right-aligned state word at narrow widths. The mark is one cell: `!` for blocked, `?` for awaiting review, `·` for in progress, blank otherwise. Depth indents two cells per level. In the focused pane the selected row is reverse video; in the unfocused pane it is underlined, so focus stays visible without a second color. The selected task's cursor keys load its card.

| State | Mark | Narrow word |
|---|---|---|
| `unassigned` | blank | `open` |
| `in_progress` | `·` | `active` |
| `awaiting_review` | `?` | `review` |
| `blocked` | `!` | `blocked` |
| `done` | blank | `done` |
| `cancelled` | blank | `cancelled` |

### Delay rail (signature)
At 88+ columns, the tree's right edge carries a delay column: 16 cells at 100+ and 10 cells at 88-99. Its header reads `TASKS` on the left, `IDLE` above the bars, `0` at the column rule and the longest wait (for example `20m`) at the end.

Only open claims appear: `in_progress`, `awaiting_review`, and `blocked`. Each bar's length is how long that record has gone without movement (its last update), so a long bar is a task that has gone quiet and a short bar is a task that just moved. Done, cancelled, and unassigned records carry no bar, because there is nothing left to watch. Bars are foreground `━` glyphs in every mode, so the column survives copy, grep, and terminals without background painting; a one-cell `│` rule separates it from the titles and runs the full pane height.

The duration scale never drops below 15 minutes and every bar keeps at least two cells, so a claim made seconds ago still reads as a mark on the rail instead of vanishing. All bars share the left edge; length, not position, carries the comparison. The rail encodes real timestamps; it never draws decorative time.

### Movement card
The inspector. Pinned heading, then `STATUS`, `PARTIAL` (ratio and reason), `CLAIM` (label, harness, model) followed by an indented `[SELF-REPORTED]`, `WINDOW` (`claimed 42m ago · moved 6m ago`), and `PARENT` when present. One hairline, then the sections: `PATH SCOPES`, `ACCEPTANCE CRITERIA`, `DECISIONS`, `OPEN QUESTIONS`. Empty sections disappear; the session ID never renders.

### Footer band
The same slate field as the band. Hints are `keys` in bone and `description` muted, joined by ` | `, dropped from the end to fit. `q quit`, `tab`, `j/k`, `h/l`, `enter`, `r refresh`; at narrow widths the pane hint becomes `tab inspector` / `tab tasks`.

## Do's and Don'ts

### Do:
- **Do** keep the frame free of boxes: band, hairlines, and whitespace only.
- **Do** render every state as words first, then reinforce with a signal color and at most one mark.
- **Do** keep the band dark in both themes; it is the app's one painted surface.
- **Do** derive durations from the injected clock and claim timestamps, so goldens and screenshots stay truthful.
- **Do** keep the rail to open claims; done records never draw a bar.
- **Do** collapse the rail before the titles: 16 cells at 100+, 10 cells at 88-99, none below.
- **Do** keep the focused pane's selection reversed and the unfocused pane's selection underlined.

### Don't:
- **Don't** paint the terminal background or assume a dark one; content uses the theme's ink.
- **Don't** number sections or add eyebrows; uppercase labels carry the structure.
- **Don't** introduce a second glyph family or an icon set; `·` and `!` are the whole vocabulary.
- **Don't** encode state in color alone; `NO_COLOR` must keep every distinction.
- **Don't** hide state behind extra screens; the inspector is the only second surface and it never replaces the tree.
