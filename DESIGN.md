---
name: Dyad
description: Local-first task ledger for humans and coding agents, rendered as a desk of case-file cards in the terminal.
colors:
  docket-amber: "#ffaf00"
  motion-teal: "#00d7af"
  held-coral: "#ff5f5f"
  header-slate: "#262626"
  inset-grey: "#303030"
  selection-grey: "#3a3a3a"
  border-grey: "#444444"
  muted-grey: "#8a8a8a"
  tile-muted: "#bcbcbc"
  chip-ink: "#262626"
  light-amber: "#af5f00"
  light-teal: "#008787"
  light-coral: "#af0000"
  light-header-slate: "#dadada"
  light-inset-grey: "#e4e4e4"
  light-selection-grey: "#d0d0d0"
  light-border-grey: "#bcbcbc"
  light-muted-grey: "#585858"
  light-tile-muted: "#585858"
  light-chip-ink: "#eeeeee"
typography:
  card-title:
    fontFamily: "terminal monospace"
    fontSize: "1em"
    fontWeight: 700
  record-title:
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
  card-border: "1 cell"
  card-padding: "1 cell left and right"
  card-gutter: "1 blank column"
  tile-gap: "1 blank row between tiles (yields at the 60x12 floor)"
  masthead-column: "8 cells + 2 cells"
  section-item-indent: "2 cells"
  idle-meter: "10 cells at 100+ columns, 8 at 88-99, none below 88"
components:
  header-bar:
    backgroundColor: "{colors.header-slate}"
    textColor: "#fafafa"
    padding: "0 1 cell"
  card-frame:
    backgroundColor: "transparent"
    textColor: "{colors.border-grey}"
    border: "1 cell, rounded unfocused and double focused"
  card-title:
    backgroundColor: "{colors.header-slate} (only inside the bar)"
    textColor: "{colors.muted-grey} unfocused, {colors.docket-amber} focused"
  status-chip:
    backgroundColor: "{colors.inset-grey}"
    textColor: "{colors.chip-ink}"
    padding: "0 1 cell"
  field-well:
    backgroundColor: "{colors.inset-grey}"
    textColor: "terminal foreground"
  selected-row:
    backgroundColor: "{colors.selection-grey}"
    textColor: "terminal foreground, bold"
  task-tile:
    backgroundColor: "transparent"
    textColor: "terminal foreground"
    border: "1 cell, rounded tile-muted, amber when selected"
  task-tile-selected:
    backgroundColor: "{colors.selection-grey}"
    textColor: "terminal foreground, bold"
  idle-meter-bar:
    backgroundColor: "{colors.border-grey}"
    textColor: "{colors.motion-teal} in motion, {colors.held-coral} held"
---

# Design System: Dyad

## Overview

**Creative North Star: "The Docket Desk"**

Dyad's terminal shell is a clerk's desk of case files. Every panel is a card with its name set into the top edge; the file in hand is double-ruled and the rest are single-ruled. State is a stamp — a filled chip that always reads as words — never a mood. One meter measures how long each open claim has gone quiet. The ground stays the terminal's own: the desk is built from cards, insets, chips, and the meter, not from a painted canvas.

The shell is also the ledger's editing surface. Creating, editing, transitioning, and claiming happen in the inspector card, never in a modal that hides the board; the tree card stays visible and every write has an explicit save. Parent and scope fields are searchable dropdowns rather than free text, decisions and questions open as drawers in the same card, and search drops a query strip into the tree.

**Key Characteristics:**
- Cards, not panes: a 1-cell frame, a 1-cell padding column, and a name in the top edge. The task list repeats that grammar at row scale.
- Every task is an outlined tile: its ID sits in the top edge, the title and state stamp share a row, the claimant and idle meter share the next, and one blank row separates tiles.
- Focus is a shape: the current card is double-ruled and its name is amber; the others stay rounded and muted. The selected tile is filled and amber-framed while the tree owns the keyboard.
- One painted band: the header bar is the only full-width ground. Card bodies and unselected tiles stay transparent; only the selected tile is filled.
- State is a stamp: status, decision state, priority, and counts are filled chips with words in them.
- One meter, real time: only open claims draw a bar, the bar is time since that claim last moved, and its exact delay sits beside it on the claim row.
- Density is ruled and exact: fixed label column, tabular IDs and durations, one blank row between sections and tiles.

## Colors

The palette carries three signals on the terminal's own ground, plus the greys the cards are built from.

### Primary
- **Docket Amber** (#ffaf00, ANSI 214): focus and action. The focused card's frame and name, the wordmark, footer keycaps, the selected row's tab, the caret, and attention stamps — a proposed decision and partially delivered work. On light grounds it resolves to **Light Amber** (#af5f00, ANSI 130).
- **Motion Teal** (#00d7af, ANSI 43): work in motion only — the `·` state mark, the `IN PROGRESS` stamp, and the meter bar of a claim being worked. On light grounds **Light Teal** (#008787, ANSI 30).
- **Held Coral** (#ff5f5f, ANSI 203): anything waiting on the human — `BLOCKED` and `REVIEW` stamps, load and write errors, high and critical questions, the header's held count, and the meter bar of a claim that stopped. On light grounds **Light Coral** (#af0000, ANSI 124).

### Neutral
- **Header Slate** (#262626, ANSI 235): the header bar's ground, and only the bar. Light grounds use **Light Header Slate** (#dadada, ANSI 253) with dark ink.
- **Inset Grey** (#303030, ANSI 236): everything that is a well rather than a page — muted chip grounds, the search strip, and the focused field's value well. Light: ANSI 254.
- **Selection Grey** (#3a3a3a, ANSI 237): the selected task tile's fill and the tab that starts it. Light: ANSI 252.
- **Border Grey** (#444444, ANSI 238): unfocused card frames, the idle meter's track, and hairlines inside a card. Light: ANSI 250.
- **Muted Grey** (#8a8a8a, ANSI 245): IDs, card names, labels, metadata, priorities. Light: ANSI 240.
- **Tile Muted** (#bcbcbc, ANSI 250): claimant identity, `[SELF-REPORTED]`, and meter delays on a task tile; one tone that survives both the terminal ground and the selected tile's fill. Light stays at ANSI 240.
- **Chip Ink** (#262626 on vivid dark; #eeeeee on vivid light): the text inside a saturated stamp.
- Content ink is the terminal's default foreground; the app never overrides it, and never paints a page background.

### Named Rules
**The Signal-Only Rule.** Every saturated cell encodes a named state or the focused file. If a cell is amber, teal, or coral, a reader can name what it means.

**The One Band Rule.** The header bar is the only full-width painted field. Card bodies and unselected tiles are transparent; insets, chips, the selected tile, field wells, and meter tracks paint only their own cells.

**The Words-Before-Colour Rule.** Every stamp and state also reads as text. `NO_COLOR` keeps every distinction through glyphs, spacing, weight, reverse video, underline, and the double frame.

## Typography

**Display Font:** terminal monospace (the user's configured face)
**Body Font:** the same face
**Label Font:** the same face, uppercase

**Character:** One voice, four steps. The interface never imitates a poster or an editor's chrome; it borrows a filing clerk's register: names set into card edges, stamps set in caps, values plain.

### Hierarchy
- **Card title** (bold): the name in a card's top edge — `TASKS`, `DECISIONS`, `NEW TASK`, the record a case file holds (`TSK-2  OAuth middleware`), or a task tile's ID (`TSK-2`). Muted when the container is unfocused, amber when it is the file in hand.
- **Record title** (bold): the selected decision or question in a drawer's detail half, and the task title on a tile's first content row.
- **Body** (regular): titles, values, scopes, criteria, decisions, questions, wrapped text.
- **Label** (regular, uppercase, muted): `CLAIM`, `WINDOW`, `CURRENT`, `MOVE TO`, `SELF-REPORTED` on a tile edge, `[SELF-REPORTED]` in the case file, section names. Uppercase is the tracking; there is no added letter spacing.

### Named Rules
**The Four Steps Rule.** A screen uses card title, record title, body, and label and nothing between. Emphasis comes from weight, case, and colour, never from size tricks.

**The Tabular Rule.** IDs, counts, and durations are padded to fixed widths so columns compare down the screen.

## Layout

A fixed frame: one header bar, the card deck, one footer hint line. The deck is `height-2` rows tall; each card's content is `height-4` rows.

- **Wide (80+ columns):** two cards side by side with a one-column gutter. The tree card is `clamp(40% of width, 30, 50)`; the inspector card takes the rest.
- **Meter branch (88+ columns):** the tree card's rows end with the idle meter. The meter takes 10 cells at 100+ columns and 8 cells at 88-99, separated from the titles by one cell and a faint `│`. Titles truncate with `...` before the meter may shrink.
- **Narrow (below 80 columns):** one card at a time, toggled with `Tab`; `Esc` closes a form or drawer and returns to the tree. The visible card is always the focused one, so it is always double-ruled. Tiles keep their stamps and drop the meter, so no state hides behind the pane toggle.
- **Floor (below 60x12):** a truthful size message, centred, replaces the deck.
- **Card content:** one cell of padding inside each vertical frame; the text area is `width-4`.
- **Task tiles:** each tile is four rows: top edge, title and stamp, claimant and meter, bottom edge. Tiles share the card's content width so the meter keeps one left edge, and one blank row separates them. At the 60x12 floor the gap yields, showing two adjacent tiles instead of one.
- **Nested tiles:** a child's frame steps in two cells per level and keeps its right edge, so depth reads as a stepped stack while the meters stay aligned. The step stops at eight cells or when the tile would lose room for its ID and claim mark; deeper levels continue the indent inside the tile. The selected row's tab moves with the frame, sitting in the cell immediately left of the title row.
- **Case-file card:** a stamp row, one blank row, then `CLAIM` and its indented `[SELF-REPORTED]` row, `WINDOW`, `PARENT`, then one hairline between two blank rows and the sections. Labels own 8 cells plus two spaces; section items indent two cells; one blank row separates sections.
- **Editor:** fields as `LABEL` + 2 spaces + value. The focused value is a well that spans the rest of the card's content width, with a one-cell amber caret. `DESC` replaces `DESCRIPTION` so every label keeps the column.
- **Field dropdowns:** a nested card inside the form, full content width, named `SCOPES` or `PARENT` in its own top edge, with the filter row and at most five option rows; the right label reports `position/total`, or the scope catalog's `loading` / `! catalog`. Below sixteen content rows (terminal height 19 or less) they flatten into an inset filter row and indented option rows, which keeps every field and the status report visible at the 60x12 floor.
- **Drawer:** record rows, one hairline, then the selected record's detail; the list and detail scroll independently and the detail wraps inside the label column.
- **Search strip:** the tree card's first content row, on the inset ground: `/` in amber, the query, and the caret.
- **Rhythm:** no rules at frame edges; the card edge is the only full-width geometry. Hairlines appear once inside the case file and once inside a drawer.

## Elevation & Depth

There are no shadows. Depth is tonal and positional: an inset ground for anything you read *into* (meter track, chips, the search strip, the focused field), a selection fill for anything you stand *on*, and a double-ruled frame for the file in hand. Nothing floats; every element occupies the terminal grid.

## Shapes

Two frame weights and a small stamp vocabulary:
- **Rounded frame** — every card that is not in hand.
- **Double frame** — the card that owns the keyboard.
- **Tab** `▌` — one cell in the focused card's left padding on the selected row, joined to that row's fill.
- **Stamp** — a chip: ` text ` with a filled ground and bold ink.
- **Meter bar** `━` — foreground glyphs on an inset track, so the meter survives copy, grep, and terminals without background painting.
- **State marks** — `!` blocked, `?` awaiting review, `·` in progress, blank otherwise.
- **Disclosure** — `▾` expanded and `▸` collapsed, one muted cell on a parent tile's title row before its state mark; leaves keep the cell blank.
- **Caret** — one amber-reversed cell inside a focused field.

## Components

### Header bar
The one painted band. Left: a leading space, `Dyad` in amber bold, two spaces, the project name in bright ink. Right, most important first: ledger freshness (`updated 2m ago`), an `N in flight` stamp, an `N held` stamp, an `N records` stamp at 80+ columns, and a `mono` tag when colour is off. Counts are muted stamps while they measure nothing. Segments join with two spaces, right-align with at least two blank cells of gap, and drop from the end until they fit; the last segment truncates with `...` rather than vanishing. A reload replaces them with a spinner and `loading`; a load error replaces them with a coral `! message` stamp. In monochrome the bar is a continuous reversed strip.

### Card frame
One cell of border, one cell of padding, and the card's name set into the top edge: `corner`, one edge cell, a space, the name, a space, edge fill, an optional right label, corner. The right label (the meter's `IDLE 0 · 20m`, a drawer's count, a sheet's position) is dropped before the name loses its room; the name truncates with `..`.

### Task tile
An outlined card of four rows on the terminal's own ground; only the selected tile is filled. The top edge names the task (`TSK-n`) and, when the record carries claim metadata, right-aligns `SELF-REPORTED`. The title row holds the disclosure cell (`▾` expanded, `▸` collapsed, blank for leaves), the state mark, the title, and the right-aligned status stamp. The claim row holds the claimant (`agent · harness · model`, or `unclaimed`/`unknown`) and the idle meter with its delay, both in Tile Muted; when the edge is too narrow for the claim mark, the row carries `SELF-REPORTED` instead. Depth indents the frame two cells per level, capped so the tile keeps room for its ID and mark; deeper levels indent the content. The selected tile in the focused card is filled with selection grey, framed in amber, carries the tab immediately left of its title row, and names the task in amber; in the unfocused card its title is underlined. The title truncates before the stamp; the claimant truncates before the meter.

The tile frame is rounded and muted even though the card around it may be double-ruled; focus still belongs to the card, and selection belongs to the tile.

| State | Mark | Narrow word | Stamp |
|---|---|---|---|
| `unassigned` | blank | `open` | `OPEN`, muted |
| `in_progress` | `·` teal | `active` | `IN PROGRESS`, teal |
| `awaiting_review` | `?` coral | `review` | `REVIEW`, coral |
| `blocked` | `!` coral | `blocked` | `BLOCKED`, coral |
| `done` | blank | `done` | `DONE`, muted |
| `cancelled` | blank | `cancelled` | `CANCELLED`, muted |

### Idle meter (signature)
At 88+ columns every task tile ends with a meter on its claim row: 10 cells at 100+, 8 at 88-99, its scale in the tree card's top edge (`IDLE 0 · 20m`), and the claim's exact delay after the bar. Only open claims draw a bar; its length is how long that claim has gone without movement, so a long bar is a task that has gone quiet. Teal while in motion, coral while held. Done, cancelled, and unassigned records show the empty track. The scale floors at 15 minutes and every bar keeps two cells, so a claim made seconds ago still reads as a mark. Bars share one left edge: length, not position, carries the comparison.

### Case-file card
The inspector. A stamp row — the status chip, then `PARTIAL n%` in amber when delivery is partial, followed by the muted reason — then one blank row, `CLAIM` (`agent · harness · model`) with an indented `[SELF-REPORTED]`, `WINDOW` (`claimed 42m ago · moved 6m ago`), `PARENT` when present, one hairline, and the sections `PATH SCOPES`, `ACCEPTANCE CRITERIA`, `DECISIONS`, `OPEN QUESTIONS`. Empty sections disappear; the session ID never renders. The record's identity lives in the card's top edge, not in a heading row.

### Task editor
`a` opens `NEW TASK`; `e` opens `EDIT TSK-n`. Fields: `TITLE`, `PARENT`, `SCOPES`, `CRITERIA`, `DESC`. The focused value sits in a well and scrolls around its caret; unfocused values truncate with `...`. `PARENT` reads as a single-select: the chosen task renders as `ID  title`, and an empty parent reads as muted `none`. `Tab` / `Shift+Tab` move, `Enter` saves, `Esc` cancels. Errors appear first as `! message` in coral and wrap to the card. In the wide layout the tree card stays visible throughout.

### Parent sheet
`Space` opens the sheet under the `PARENT` field; typing opens it with the typed filter. It is the same dropdown as `SCOPES` with single-choice semantics: a filter row on the inset ground, at most five option rows, and `[x]` / `[ ]` marks. Options are the project's tasks as `ID  title`, excluding the task being edited and its descendants, so the picker cannot propose a cycle; a `no parent` row clears the field and is pinned first only while the filter is empty. Typing matches IDs and titles; `↑` / `↓` move, `Enter` selects and closes, and `Esc` closes without changing the field. The highlighted row is filled and, inside the sheet, carries the tab; the flat picker below sixteen content rows keeps the fill only.

### Scope sheet
`Space` opens the sheet under the `SCOPES` field; typing opens it with the typed filter. It is a card in its own right, with a filter row on the inset ground, at most five option rows, `[x]` / `[ ]` marks, and a synthesized `add "query"` row for a scope the ledger does not know yet. Options are unique path scopes from the project's tasks, decisions, and questions plus the current selection; task rows never appear. The highlighted row is filled and, inside the sheet, carries the tab; the flat picker below sixteen content rows keeps the fill only. `↑` / `↓` move, `Enter` toggles or adds, `Esc` closes. The flat form is what keeps every field, and the filter's position, load, or failure report, visible at the 60x12 floor.

### Status picker
`s` opens `STATUS TSK-n`: `CURRENT` with the status stamp, `MOVE TO` with only the transitions the domain allows, then the `SUMMARY` field. The chosen transition is a filled row carrying the tab while the list owns the keyboard, and underlined while the summary does. A terminal transition (`done`, `cancelled`) arms on the first `Enter` and states the warning in coral; the second `Enter` applies it. Below ten content rows the picker drops its spacer rows, so the warning and the summary still fit at the 60x12 floor.

### Record drawer
`d` opens `DECISIONS`; `Q` opens `QUESTIONS`. Rows are `ID`, a stamp (`ACCEPTED`, `PROPOSED`, `HIGH`, …), and the title; the selected row is filled and carries the tab in the focused card, underlined otherwise. One hairline separates the list from the detail half (`STATUS`, `CONTEXT`, `DECISION`, `OPTIONS`, `CONSEQS`, `SCOPES` for decisions; `PRIORITY`, `STATUS`, `TASK`, `CONTEXT`, `SCOPES` for questions). `j` / `k` move, `g` / `G` jump to the ends, `PgUp` / `PgDn` scroll the detail.

### Search strip
`/` gives the tree card a first content row on the inset ground: `/` in amber, the query, and the caret. Matching task IDs and titles stay with their ancestors, and collapsed rows expand while the filter is active. `Enter` applies, `Esc` clears, and text keys go to the query instead of the shell.

### Footer
Plain ground, no band. Hints are `keys` in amber bold and descriptions muted, joined by two spaces after one leading space, dropped from the end to fit. The tree shows `q quit`, `tab`, `a new`, `e edit`, `s status`, `c claim`, `/ search`, `d adrs`, `Q asks`, `r refresh`; the inspector shows `j/k scroll`; forms show `tab field`, `shift+tab back`, `enter save`, `esc cancel`, and `space pick` while `PARENT` or `SCOPES` is focused; either dropdown shows `type find`, `↑/↓ move`, `enter choose`, `esc close`; the status picker shows `j/k status`; drawers show `pgup/dn detail`; search shows `enter apply`, `esc clear`. At narrow widths the pane hint becomes `tab inspector` / `tab tasks`.

### Too-small frame
Below 60x12 the deck is replaced by three centred lines: `terminal too small: need 60x12`, the current size, and `resize the window, or press q to quit`. No card fragments survive.

## Do's and Don'ts

### Do:
- **Do** give every panel a frame and a name in its top edge; the edge is the heading, not a separate row. Task tiles follow the same rule at row scale.
- **Do** make focus structural: double frame and amber name for the card in hand.
- **Do** render every state as words first, then as a filled stamp; colour is reinforcement.
- **Do** keep the header bar the one painted band, and keep every card body and unselected tile transparent; only the selected tile is filled.
- **Do** use the inset ground for wells and chips; border grey for the meter track; and the selection fill for the selected tile.
- **Do** derive durations from the injected clock and claim timestamps, so goldens and screenshots stay truthful.
- **Do** keep the meter to open claims; done records never draw a bar.
- **Do** keep the tree card visible while the inspector edits or a drawer browses; the desk is the context.
- **Do** cap option lists at five rows, show the position when they scroll, and keep them searchable; scope options are unique path scopes, while parent options are task rows that exclude the edited task and its descendants.
- **Do** keep every write explicit: a form with `Enter` to save, `Esc` to cancel, and the error left in place.

### Don't:
- **Don't** paint the terminal background or assume a dark one; the bar and the insets are the only grounds.
- **Don't** add a second frame weight, an icon set, or a decorative glyph family; rounded, double, `▌`, `━`, `·`, `?`, `!`, `▸`, `▾` are the whole vocabulary.
- **Don't** put a heading row inside a card that already has a name in its edge.
- **Don't** encode state in colour alone; `NO_COLOR` must keep every distinction through text, weight, reverse video, underline, and the double frame.
- **Don't** number sections or add eyebrows; uppercase labels carry the structure.
