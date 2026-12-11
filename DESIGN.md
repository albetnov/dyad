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
  web-charcoal: "#20211f"
  web-ink: "#f4f0e8"
  web-muted: "#c3c1b9"
  web-quiet: "#aaa89e"
  web-line: "#62635a"
  web-paper: "#e8e4d9"
typography:
  web-display:
    fontFamily: "Fira Sans, sans-serif"
    fontWeight: 700
  web-record:
    fontFamily: "monospace"
    fontWeight: 400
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
  tile-gap: "one blank row when the slack covers every separator, else none"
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
  field-box:
    backgroundColor: "transparent"
    textColor: "{colors.border-grey} unfocused, {colors.docket-amber} focused"
    border: "1 cell, rounded unfocused and double focused"
    padding: "1 cell left and right"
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

The shell is routed. **Glance** is the home sheet and a dashboard: a full-width `GLANCE` band header draws the `OPEN`/`ACTIVE`/`HELD`/`DONE` proportions as a segmented bar with centered percentage labels over worded counts; below it, an `OVERVIEW` rail lists blocked tasks and critical questions under `ATTENTION`, the remaining open questions, the `ACTIVITY` tally, and a quiet health strip (validity, coordination, index, diagnostics, question counts) pinned to its foot, beside a full-height `READY TASKS` hero queue. One dashboard model assembles those rail panels once per load/resize and rendering reads it purely. Below 80 columns the band header sits over one `OVERVIEW` card (ready queue first, then the rail panels); at the 60x12 floor the band drops its legend row and at least two ready rows always survive. **Questions** — `Q` opens the open-question queue: priority-ordered rows beside a case-file preview, `Enter` into detail, and from there to the anchored task. **The Docket** is the work desk: the task tree and case file, with creating and editing in a centred modal of framed fields, transitions and claims acting in place, and decisions, questions, and attachments opening as drawers. **Releases** is the project register: a milestone list and its case file with the guarded cut. `1`, `2`, and `3` switch pages, and `Esc` returns to the page a register was opened from.

Every write is explicit. The task modal and the project profile share the same interrupted surface: the deck steps back, the card scrolls under keyboard focus, and it closes on save or cancel. The description preview renders Markdown in place. The project file picker offers path completions in a sheet under the field. `/` opens the current-workspace SEARCH page; the tree-filter strip and the cross-project `Ctrl+F` FIND card are specified below but not yet built.

**Key Characteristics:**
- Cards, not panes: a 1-cell frame, a 1-cell padding column, and a name in the top edge. The task list repeats that grammar at row scale.
- Tasks are accordion tiles: compact two-row tiles (title and stamp; claimant and folio facts muted) scan many at once, and the selected task expands into the full outlined tile — its ID in the top edge, claimant and idle meter sharing a row, and a folio row carrying the record's real fields (partial delivery, acceptance progress, release, scopes) with last movement right-aligned. Fold/unfold and expand/collapse are instant state changes; there is no tile animation. At the 60x12 floor the folio row yields so two tiles still fit.
- Focus is a shape: the current card is double-ruled and its name is amber; inside the task modal the focused field box does the same, and the others stay rounded and muted. The selected tile is filled and amber-framed while the tree owns the keyboard.
- One painted band: the header bar is the only full-width ground. Card bodies and unselected tiles stay transparent; only the selected tile is filled.
- State is a stamp: status, decision state, priority, and counts are filled chips with words in them.
- One meter, real time: only open claims draw a bar, the bar is time since that claim last moved, and its exact delay sits beside it on the claim row.
- Search jumps to the record: `/` opens SEARCH in the current workspace — type, Enter to move, Enter to open — compact kind/title/path rows with the selected hit expanded to its full snippet. The tree-filter strip and the cross-project FIND card remain specified, unbuilt scales.
- Filters are a card, not a query language: `space v f` opens `FILTER` over the tree with one row per facet — `STATUS`, `OWNER`, `RELEASE`, `CRITERIA` — each leading to a checkbox sheet. Active filters leave one plain state row above the tiles; `esc` clears them.
- Density is ruled and exact: fixed label column, tabular IDs and durations, one blank row between sections and tiles.
- Pages are routed, not layered: Glance is the home sheet, the Docket is the work desk, Releases is the register. On Glance the cursor lives in the ready queue, or in `ATTENTION` after `Tab` (the only focus switch on the page); the focused card is the only cursor on Releases.
- Proportions are drawn, not listed: the Glance band allocates its cells across open, active, held, and done in proportion, one glyph per state (`▓` `█` `▒` `░`), with the counts spelled out in the legend row beneath it, so the shape survives `NO_COLOR`.
- Glance stacks, it does not scroll sideways: below 80 columns the band header sits over one `OVERVIEW` card in reading order — ready queue, attention, questions, tally, health — and at the floor the health strip and overflow panels yield before the band or the first ready rows.

The documentation landing page extends the Docket Desk into the browser. A charcoal ground, ruled case file, amber focus, and worded status stamps keep the ledger recognizable; sans-serif headings and generous spacing give the explanatory page its own reading rhythm. Illustrative records are labeled as examples, not presented as a live dashboard.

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

### Web surface

The landing page uses Web Charcoal (#20211f) and Web Ink (#f4f0e8), with Web Muted (#c3c1b9), Web Quiet (#aaa89e), and Web Line (#62635a) for secondary content and rules. Docket Amber and Motion Teal carry focus and in-progress status. A Web Paper (#e8e4d9) section provides contrast. These painted grounds are browser-specific; the terminal still uses its own background.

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

On the web landing page, Fira Sans carries headings and body copy; monospace carries navigation, record metadata, status stamps, and terminal examples.

## Layout

A fixed frame: one header bar, the card deck, one footer hint line. The deck is `height-2` rows tall; each card's content is `height-4` rows.

- **Wide (80+ columns):** two cards side by side with a one-column gutter. The tree card is `clamp(40% of width, 30, 50)`; the inspector card takes the rest.
- **Meter branch (expanded tile):** the selected tile's claimant row ends with the idle meter: 10 cells at 44+ tile-inner columns, 8 at 36+, 6 at 28+, 4 below. The claimant truncates before the meter may shrink; titles truncate with `...` before the stamp.
- **Narrow (below 80 columns):** one card at a time, toggled with `Tab`; `Esc` closes a form or drawer and returns to the tree. The visible card is always the focused one, so it is always double-ruled. Tiles keep their stamps and claim state; the expanded tile's meter shrinks to its 4-cell minimum instead of disappearing, so no state hides behind the pane toggle.
- **Floor (below 60x12):** a truthful size message, centred, replaces the deck.
- **Card content:** one cell of padding inside each vertical frame; the text area is `width-4`.
- **Task tiles (accordion):** compact tiles are two rows — title and stamp, then claimant plus folio tokens in Tile Muted. The selected tile expands to the framed five-row tile: top edge, title and stamp, claimant and meter, folio, bottom edge (four rows at the 60x12 floor, folio yielded). Switching between compact and expanded is instant — no tile animation at all. The folio row lists only fields the record carries — `PARTIAL 60%` in amber, `ACCEPT 2/4`, `REL-2`, `N SCOPES` — and right-aligns `MOVED 4h`; fields that do not fit drop whole from the right, and the movement time keeps its cells. Every separator carries the same number of rows, at most one, so the stack keeps one pitch; when the leftover rows cover all separators they take a blank row. When the list continues and at least the next tile's top edge and title fit below the last complete tile, that record peeks through instead of leaving the rows empty; otherwise the remaining rows stay below the stack. A list that ends inside the window leaves the rest empty.
- **Nested tiles:** a child's frame steps in two cells per level and keeps its right edge, so depth reads as a stepped stack while the meters stay aligned. The step stops at eight cells or when the tile would lose room for its ID and claim mark; deeper levels continue the indent inside the tile. The selected row's tab moves with the frame, sitting in the cell immediately left of the title row.
- **Case-file card:** a stamp row, one blank row, then `CLAIM` and its indented `[SELF-REPORTED]` row, `WINDOW`, `PARENT`, `RELEASE` when present, then one hairline between two blank rows and the sections. `DESCRIPTION` leads the sections as rendered Markdown, followed by `PATH SCOPES`, `ACCEPTANCE CRITERIA`, `DEPENDS ON`, `DECISIONS`, and `OPEN QUESTIONS`. Labels own 8 cells plus two spaces; section items indent two cells; one blank row separates sections.
- **Task modal:** `space t n` and `space t e` centre a double-ruled card over the live deck, which fades behind it. Its width is `width-4` below 80 columns and `width-12` above, clamped to `50..84`, so the form keeps its room on narrow terminals and the deck keeps at least five cells on each side when there is room. Its height is what its fields need, settled to leave deck rows above and below where the terminal allows; the header and footer never move. The card's right edge reports `position/total` while its body scrolls. Each field is a framed box named in its top edge: `TITLE` carries a `REQUIRED` right label, `PARENT` and `SCOPES` carry the right-aligned `▾` that turns `▴` while open, and `CRITERIA` and `DESC` are textareas. The focused box is double-ruled with an inset value well and one amber caret; the others are rounded and truncate with `...`. `CRITERIA` shows at most three rows; `DESC` takes the rows the other boxes and gaps leave, up to eight, so the document field is always the tallest. The one-row gaps yield before `DESC` shrinks, keeping every box whole at normal sizes; only the floor scrolls.
- **Status picker:** fields as `LABEL` + 2 spaces + value. The focused value is a well that spans the rest of the card's content width, with a one-cell amber caret. `DESC` replaces `DESCRIPTION` so every label keeps the column.
- **Delete card:** the status picker's geometry with a single filled `delete` action. `TASK` names the record, then either the permanent-removal warning or the child blocker. A leaf arms on the first `Enter`; a task with direct children offers only `esc close`.
- **Field dropdowns:** a nested card inside the modal, full content width, named `SCOPES` or `PARENT` in its own top edge, with the filter row and at most five option rows; the right label reports `position/total`, or the scope catalog's `loading` / `! catalog`. The modal scrolls to the dropdown, so the sheet may use the content height at the 60x12 floor instead of flattening; below four content rows it falls back to an inset filter row and indented option rows.
- **Drawer:** record rows, one hairline, then the selected record's detail; the list and detail scroll independently and the detail wraps inside the label column. Decisions, questions, and attachments share the shape. An attachment's text reader takes the whole card: a 18-26 cell ToC rail above 60 content cells, or a full-width ToC mode below it, with the body keeping the remaining width.
- **Glance page:** a dashboard header over a split. At every size a full-width `GLANCE` band card (bar + legend, four rows; three at the floor, legend dropped) heads the deck. Below it at 80+ columns the deck splits 45/55: an `OVERVIEW` rail (`ATTENTION`, remaining `OPEN QUESTIONS`, the `ACTIVITY` tally, health pinned to the bottom) beside a full-height `READY TASKS` card whose bottom row counts `N ready · M total`. Below 80 columns one `OVERVIEW` card stacks the ready queue first, then attention, questions, activity (when height allows), and health pinned to the bottom row. At the 60x12 floor attention outranks the health strip, the tally never renders, and at least two ready rows always remain; sections hidden by their budget are counted in their heading (`ATTENTION · +N more`). Rail panels come from one dashboard model assembled on load/resize/background change.
- **Glance band:** a proportional segmented bar (one glyph per state: `▓` open in docket amber — unclaimed work asks for attention — `█` active, `▒` held, `░` done) over a legend of worded counts. Non-zero segments are separated by one blank cell, and the bar is a single row at every size so each label sits centered in its segment row. DONE cells render in bold sage (ANSI 65 dark / 66 light; a fixed grey or plain foreground `░` reads as empty fill) while its legend word stays faint. Each segment carries its share as centered percentage text (`33%`, `100%` when it is the only segment) over its glyphs in the single bar row, rendered as a stamp (segment background, dark ink) so no terminal ground shows through the text cells. Allocation reserves each non-zero segment enough cells to fit its label before distributing the rest by proportion, so even a 1% sliver shows its label without overflowing into a neighbour. The legend drops zero counts first, then `DONE`, then `OPEN`, when the counts do not fit — a segment carrying the whole bar never loses its label; the bar always carries every proportion. A workspace with no tasks draws an empty `░` track. The bar is static: no animation, no tick loop.
- **Glance health strip:** `VALID`/`INVALID`, document count, sealed count when present, coordination readiness or its failure, index freshness, diagnostics count, and open/critical question counts, packed onto lines that break only between facts. Invalid, stale, unavailable, and non-zero-diagnostic facts render in held coral; the strip is pinned to the rail's bottom row at wide sizes and is the first zone to yield at the floor.
- **Glance attention:** blocked tasks (with `!` and their `BLOCKED` stamp) and critical questions as focusable rows, then actionable faults (missing workspace, unavailable coordination with its recovery keys) as display-only rows. `Tab` switches focus between the ready queue and this list (landing on its first row); `j`/`k` move within the focused list and only the focused list's selected row is filled — the ready row underlines while attention is focused. `Enter` opens the blocked task, or the task a critical question anchors to; a question with no anchored task explains itself in the footer. Capped by zone budget; hidden rows are counted in the section heading, never dropped silently. Resolved questions never appear.
- **Glance activity tally:** one series of records created per local day over fourteen days from `created_at`, drawn on the block ramp (`▁▂▃▄▅▆▇█`) with today's bar bold and a worded caption (`14D +N · peak P/day`). It sits below attention and questions in the rail and above health; it renders whole or not at all, never at the floor, and a zero window reads `nothing new in 14 days`. It measures intake, never velocity, and it is the only chart on Glance.
- **Questions page:** `Q` from any deck page (not while searching, confirming, or in help/actions), remembering its origin (`Esc` returns). `a` on the list toggles resolved questions in after the open ones (card titled `QUESTIONS · ALL`); an open-empty queue hints the toggle when resolved questions exist. At 80+ columns a split deck mirroring Decisions: the `QUESTIONS` list (priority stamp, short ID, truncated question text; selected row filled) beside the selected question's case file titled `<shortID> · <PRIORITY>` (stamp row, `QUESTION` text, `TASK`/`RELEASE`/`CREATED` facts, `CONTEXT` body, `SCOPES`). Below 80 one list card; `Enter` opens the full-width detail, `Enter` there jumps to the anchored task or explains in the footer when there is none. Open questions only, critical-first; an empty queue reads `No open questions.`
- **Release page:** two cards at 80+ columns: the `RELEASES` register (names 36-56 cells wide) and the selected milestone's case file. The register rows carry ID, name (and version at 40+ content cells), and a `PLANNED`, `BLOCKED`, or `CUT` stamp; the detail leads with `STATUS` and version, the cut line, blockers, the task work set, and passive Git values. Below 80 columns, one card is shown and `Tab` toggles list and detail. `Enter` cuts or arms; the armed line is coral.
- **Search page:** one full-width focused `SEARCH` card at every size. First content row is the inset query strip (`/` in amber, the query, and the caret while typing); below it a worded results line (`N results · index fresh · move`, with `+N above`/`+N below` overflow counted and `for "…"` naming the searched query after an edit diverges), then compact hit rows (kind word padded to eight cells, title, path muted; fields drop whole from the right) with the selected hit filled, tabbed, and expanded to its wrapped snippet. Windowing counts rendered rows so the selected hit expands whole inside its row budget, snippet lines yielding whole before the title does; at the 60×12 floor the query strip, results line, and selected hit survive first.
- **FIND card (specified, not yet built):** the inspector's query strip, a ranked result list, one hairline, and the selected result's match detail. The list takes half the remaining content rows; the detail takes the rest and scrolls independently. The card edge reports the live result count, `searching`, or `!`.
- **Search strip (specified, not yet built):** the tree card's first content row, on the inset ground: `/` in amber, the query, and the caret. It filters the current project; `Ctrl+F` is the cross-project FIND card.
- **Rhythm:** no rules at frame edges; the card edge is the only full-width geometry. Hairlines appear once inside the case file and once inside a drawer.

The web landing page uses a centered container up to 1320px wide, with a two-column hero and paired sections. At 850px the major columns stack; at 520px margins and type scale tighten. The case-file example follows the headline on narrow screens.

## Elevation & Depth

There are no shadows. Depth is tonal and positional: an inset ground for anything you read *into* (meter track, chips, the search strip, the focused field), a selection fill for anything you stand *on*, and a double-ruled frame for the file in hand. Nothing floats; every element occupies the terminal grid.

## Shapes

Two frame weights and a small stamp vocabulary:
- **Rounded frame** — every card that is not in hand.
- **Double frame** — the card that owns the keyboard.
- **Tab** `▌` — one cell in the focused card's left padding on the selected row, joined to that row's fill.
- **Stamp** — a chip: ` text ` with a filled ground and bold ink.
- **Meter bar** `━` — foreground glyphs on an inset track, so the meter survives copy, grep, and terminals without background painting.
- **State band** — proportional block segments (`▓` open, `█` active, `▒` held, `░` done) with a worded legend; one glyph per state so length and legend carry the data without colour.
- **State marks** — `!` blocked, `?` awaiting review, `·` in progress, blank otherwise.
- **Segment label** — centered `x%` share text (exactly once) inside each band segment (minimum `1%` for any non-zero segment), width-guaranteed by allocation so labels never overflow; rendered as a stamp so no terminal ground shows through the text cells.
- **Disclosure** — `▾` expanded and `▸` collapsed, one muted cell on a parent tile's title row before its state mark; leaves keep the cell blank.
- **Caret** — one amber-reversed cell inside a focused field.

## Components

### Header bar
The one painted band. Left: a leading space, `Dyad` in amber bold, two spaces, the project name in bright ink. Right, most important first: ledger freshness (`updated 2m ago`), an `N in flight` stamp, an `N held` stamp, an `N records` stamp at 80+ columns, and a `mono` tag when colour is off. Counts are muted stamps while they measure nothing. Segments join with two spaces, right-align with at least two blank cells of gap, and drop from the end until they fit; the last segment truncates with `...` rather than vanishing. A reload replaces them with a spinner and `loading`; a load error replaces them with a coral `! message` stamp. In monochrome the bar is a continuous reversed strip.

### Card frame
One cell of border, one cell of padding, and the card's name set into the top edge: `corner`, one edge cell, a space, the name, a space, edge fill, an optional right label, corner. The right label (the meter's `IDLE 0 · 20m`, a drawer's count, a sheet's position) is dropped before the name loses its room; the name truncates with `..`.

### Task tile
Compact tiles are two unframed rows on the terminal's own ground: the title row (disclosure cell `▾`/`▸`/blank, state mark, title, right-aligned status stamp) and a muted claimant row carrying the short claim state (`claimed`/`stale`/`unclaimed`) plus folio tokens that fit. The selected tile expands instantly into an outlined card framed in amber: its top edge names the task (short ID) and, when the record carries claim metadata, right-aligns `SELF-REPORTED`; the title row is selection-filled; the claim row holds the short claimant and the idle meter with its exact delay, both in Tile Muted; the folio row carries the record's other facts in Tile Muted — `PARTIAL 60%` in amber, acceptance progress (`ACCEPT 2/4`), release (`REL-2`), scope count — and right-aligns `MOVED <age>` from `updated_at` on the injected clock; absent fields are omitted, never zeroed, and the row drops at the 60x12 floor so two tiles still fit. Depth indents by two cells per level, capped at eight, keeping the tile's right edge at the card edge. The title truncates before the stamp; the claimant truncates before the meter.

The expanded tile's frame is rounded and amber; compact tiles are unframed. Focus still belongs to the card, and selection belongs to the tile.

| State | Mark | Narrow word | Stamp |
|---|---|---|---|
| `unassigned` | blank | `open` | `OPEN`, muted |
| `in_progress` | `·` teal | `active` | `IN PROGRESS`, teal |
| `awaiting_review` | `?` coral | `review` | `REVIEW`, coral |
| `blocked` | `!` coral | `blocked` | `BLOCKED`, coral |
| `done` | blank | `done` | `DONE`, muted |
| `cancelled` | blank | `cancelled` | `CANCELLED`, muted |

### Idle meter (signature)
The expanded tile's claim row ends with a meter (10 cells at 44+ inner columns, 8 at 36+, 6 at 28+, 4 below), sized against the largest open claim's idle time in the tree, floored at 15 minutes, and the claim's exact delay after the bar. Only open claims draw a bar; its length is how long that claim has gone without movement (lease heartbeat or document update, whichever is later), so a long bar is a task that has gone quiet. Teal while in motion, coral while held. Done, cancelled, and unassigned records show no bar. Every bar keeps two cells, so a claim made seconds ago still reads as a mark. The meter is static — length carries the comparison, never movement.

### Case-file card
The inspector. A stamp row — the status chip, then `PARTIAL n%` in amber when delivery is partial — then one blank row, `CLAIM` (claim state plus `[SELF-REPORTED]` indented beneath it when leased), `WINDOW` (`claimed 42m ago · moved 6m ago`), `PARENT` when present, `RELEASE` when present, one hairline, and the sections. `DESCRIPTION` comes first and renders the task's Markdown with the same stylesheet as the form preview at the card's content width; then `PATH SCOPES`, `ACCEPTANCE CRITERIA`, `DEPENDS ON`, `DECISIONS`, and `OPEN QUESTIONS` anchored to this task. Empty sections disappear; the session ID never renders. The record's identity lives in the card's top edge, not in a heading row. The rendered description is cached by text and width, so scrolling the case file never re-renders it. The rendered case file is cached until the record, detail, width, or styles change, and for at most a minute so relative times stay honest; scroll ticks slice the visible window instead of rebuilding every section.

### Task modal
`space t n` opens `NEW TASK`; `space t e` opens `EDIT TSK-n`. The card is centred over the live deck, which fades behind it: `width-4` wide below 80 columns and `width-12` at 80 and over, clamped to `50..84`, and as tall as its fields need while leaving deck rows above and below where possible. The header and footer stay put. While the modal owns the keyboard, both deck cards behind it render rounded and muted; their names never compete with the form's amber edge. Fields are boxed in document order: `TITLE` (single-line, `REQUIRED` set into its right edge), `PARENT` (single-select), `SCOPES` (multi-select), `CRITERIA`, and `DESC` (textareas, one criterion per line). `CRITERIA` behaves like a checklist: the first typed character seeds `[ ] `, `Enter` starts the next unchecked item, `Ctrl+T` toggles the item on the caret's line, and `Backspace` on a lone item removes it; empty items never save. `DESC` expands to the card rows the other boxes leave, up to eight, so it is always the tallest field; `CRITERIA` keeps at most three rows and the inter-field gaps yield first. The focused box is double-ruled and its value sits in an inset well with a one-cell amber caret; unfocused boxes are rounded, muted, and truncate with `...`. `Tab` / `Shift+Tab` move, and the card scrolls to keep the focused box, or the open dropdown, in view; the top edge reports `position/total` while it scrolls. `Enter` saves from a textbox or select; in a textarea it adds a line and `Ctrl+S` (or `Ctrl+Enter`) saves. `Esc` cancels. Errors appear first as `! message` in coral and wrap to the card.

`Ctrl+P` swaps the form for a read-only glamour rendering of the current description inside the same card. The edge reports `MARKDOWN` and, when the document scrolls, `MARKDOWN n/m`; `j` / `k`, `g` / `G`, and `PgUp` / `PgDn` scroll it, `Ctrl+P` returns to the draft with the caret intact, `Ctrl+S` saves from either mode, and `Esc` cancels. Headings render bold and amber without their `#` prefixes — the same stylesheet renders Markdown in place in the case file and the decision, question, and release details — strong is bold, inline code and links are underlined, and only colour changes with the ground: amber headings on dark or light, no hues under `NO_COLOR`. Rendering is cached by source, width, colour profile, and ground, so scrolling a detail never re-renders. The preview card settles to its content with a four-row floor, so a short description leaves the desk visible. An empty description renders `nothing to preview yet`.

### Parent sheet
`Space` opens the sheet under the `PARENT` field; typing opens it with the typed filter. It is the same dropdown as `SCOPES` with single-choice semantics: a filter row on the inset ground, at most five option rows, and `[x]` / `[ ]` marks. Options are the project's tasks as `ID  title`, excluding the task being edited and its descendants, so the picker cannot propose a cycle; a `no parent` row clears the field and is pinned first only while the filter is empty. Typing matches IDs and titles; `↑` / `↓` move, `Enter` selects and closes, and `Esc` closes without changing the field. The highlighted row is filled and, inside the sheet, carries the tab. The sheet may use the modal's content height, so five options stay visible at the 60x12 floor; the defensive flat inset below four content rows keeps the fill only.

### Scope sheet
`Space` opens the sheet under the `SCOPES` field; typing opens it with the typed filter. It is a card in its own right, with a filter row on the inset ground, at most five option rows, `[x]` / `[ ]` marks, and a synthesized `add "query"` row for a scope the ledger does not know yet. Options are unique path scopes from the project's tasks, decisions, and questions plus the current selection; task rows never appear. The highlighted row is filled and, inside the sheet, carries the tab. `↑` / `↓` move, `Enter` toggles or adds, `Esc` closes. The sheet may use the modal's content height, so five options stay visible at the 60x12 floor while the modal scrolls behind it; the defensive flat inset below four content rows keeps the fill only.

### Status picker
`space t s` opens `STATUS TSK-n`: `CURRENT` with the status stamp, `MOVE TO` with only the transitions the domain allows, then the `SUMMARY` field. The chosen transition is a filled row carrying the tab while the list owns the keyboard, and underlined while the summary does. A terminal transition (`done`, `cancelled`) arms on the first `Enter` and states the warning in coral; the second `Enter` applies it. Below ten content rows the picker drops its spacer rows, so the warning and the summary still fit at the 60x12 floor.

### Delete card
`space t d` opens `DELETE TSK-n` in the inspector: `TASK` with the title, then either `! this permanently removes the task` and a filled `delete` row, or `! N child tasks remain` with `move or delete them first` and no action. On a leaf the first `Enter` arms the deletion and replaces the warning with `! press enter again to delete`; the second calls the task service. `Esc` closes without writing. The footer swaps `enter delete` for `enter confirm`, and a blocked card shows only `esc close`. A service failure stays in the card as `! message`.

### Record and attachment drawers
`space d` opens `DECISIONS`; `Q` opens the `QUESTIONS` page; `space f t` opens `ATTACHMENTS` for the selected task. The questions page lists open questions only, in `PRIORITY` ordering (critical to low, newest first within each priority), split list+detail at 80+ columns mirroring Decisions; `Enter` opens the detail, and `Enter` there jumps to the anchored task. Resolving stays on the CLI. Decisions open with `ALL` and `LIFECYCLE` ordering (proposed, accepted, rejected, superseded; newest first within each status). The drawer header shows the active filter, sort, and count. `f` opens the filter picker and `s` opens the sort picker; `j` / `k` choose, `Enter` applies, and `Esc` returns to the list. Decisions can filter by each status or all and sort by lifecycle, newest, or oldest. Rows are `ID`, a stamp, and the title or filename; the selected row is filled and carries the tab in the focused card, underlined otherwise. One hairline separates the list from the detail half (`STATUS`, `CONTEXT`, `DECISION`, `OPTIONS`, `CONSEQS`, `SCOPES` for decisions; `PRIORITY`, `STATUS`, `TASK`, `CONTEXT`, `SCOPES` for questions; `TYPE`, `SIZE`, `PREVIEW`, `OPEN`, `CAPTION`, `URI`, `PATH` for attachments). `j` / `k` move, `g` / `G` jump to the ends, `PgUp` / `PgDn` scroll the detail. An empty attachment list names the selected task and prints the exact `dyad attachment add TSK-n PATH` command instead of a generic empty line.

### Attachment reader
`Enter` on a text or Markdown attachment replaces the drawer with the reader; the card edge becomes `ATT-n  filename` and the right label reports `TEXT nL`, `MARKDOWN n/m`, `TOC n/m`, or `!`. Markdown renders through the same glamour stylesheet as the description. At 60+ content cells a ToC rail sits left of the body, indented by heading level and separated by one border-grey rule; below that the body keeps the full width and `t` opens a full-width `TOC` mode whose selected row carries the tab and `Enter` returns to the body. The body is the whole document rendered in order: each heading owns its own paragraph and child headings are separate ToC entries, so the rail never repeats a parent's subtree. `h` / `l` move the section, `j` / `k` scroll, `g` / `G` jump, `PgUp` / `PgDn` page, `t` toggles the contents, and `Esc` returns to the list before closing the drawer. The ToC selection follows the section at the top of the body as it scrolls.

Plain text and code wrap with a five-cell muted line-number gutter; indentation is preserved and long lines hard-wrap. A preview reads 256 KiB, labels the edge `PARTIAL`, and ends with a muted truncation line that names the full size and points to `o`. An empty file reads `empty file`; a read failure stays in the card as `! message`.

`o` opens the selected attachment's containing folder in the system file manager. For images the reader previews them inline when the terminal carries Kitty graphics; `Enter` falls back to the same system action on terminals that cannot, and for every other non-text file. The file manager is `xdg-open` on Linux, `open -R` on macOS, and `explorer /select,` on Windows. A launch failure stays above the list or reader as `! message`.

### Image reader
`Enter` on a PNG, JPEG, GIF, or WebP attachment replaces the drawer with the image reader when the terminal implements the Kitty graphics Unicode placeholder form (Kitty or Ghostty) and the colour profile can address a 256-colour image id. The card edge becomes `ATT-n  filename` and the right label reads `IMAGE WxH`; the image is centered in the card content and aspect-fit on a 2:1 cell grid, with a blank row above and below where the height allows. The placeholder block is ordinary text cells carrying `U+10EEEE`, so it moves with the card on scroll, resize, wraps in tmux passthrough, and leaves the terminal's ground unpainted. A metadata line sits directly under the image and reads `PNG · 47 KiB` in muted ink when six content rows remain; it drops before the image may shrink. A load failure stays in the card as `! message`, `o` remains the system action, and `Esc` returns to the list and frees the uploaded image. Terminals without verified placeholder support, a 16-colour or `NO_COLOR` profile, SVG and other non-raster files, and images outside the 4096-pixel source or four-megapixel preview caps never fake a preview: `Enter` keeps the system file manager.

### Glance band header, overview rail, and health
`GLANCE` is the dashboard header card: the proportional band and its worded legend, full width. The band's legend drops zero counts first, then `DONE`, then `OPEN`, when the counts do not fit. `OVERVIEW` is the rail card beneath it: `ATTENTION`, the remaining `OPEN QUESTIONS`, and the `ACTIVITY` tally as headed sections, with the health strip pinned to the card's bottom rows. Both cards' edges are their headings; no extra title rows. Below 80 columns the band header sits over one `OVERVIEW` card with the ready queue first, then the same sections in reading order; at the floor, attention keeps its rows while health yields, and ready rows are protected ahead of both. The rail panels are assembled once into the dashboard model on load, resize, and background-colour change; rendering never re-derives them.

### Glance attention
Blocked tasks render with the `!` state mark and `BLOCKED` stamp, critical questions with their `[critical]` line, and actionable faults as held rows naming their recovery key (`i`, `c`/`R`). Zones cap rows to their budget and count hidden rows in the heading (`ATTENTION · +N more`); a section with room for only its heading still renders, counting every row as hidden. Resolved questions never appear.

### Glance activity tally
`ACTIVITY` is the only chart. Fourteen columns, oldest left, today right; bottom-aligned bars on the block ramp scaled to the window's peak day; no gridlines, animation, or legend beyond the caption. Bars encode `created_at` counts only, over the local calendar day from the injected clock. The caption reads `14D +N · peak P/day` in muted ink and today's bar is bold. Below the rail's other sections it renders whole or not at all; in the narrow stack it appears only when the height budget covers it after attention, and never at the 60x12 floor. A zero window reads `nothing new in 14 days`.

### Ready queue
`READY TASKS` is the hero card: one line per ready task (ID, title, right-aligned stamp) in the same grammar as the Docket rows, windowed around the focused task, with the focused row filled and carrying the tab. Its bottom row counts `N ready · M total` in muted ink. `j` / `k` move within the queue and `Enter` opens the focused task; no other queue competes for the cursor. An empty queue reads `No tasks ready to claim.` with a muted pointer to blocked and in-progress work in the Docket.

### Profile modal
`space p` opens `DESCRIBE` over the dimmed page. `DESC` is a double-ruled Markdown field box; `Ctrl+P` swaps it for `MARKDOWN`, a rendered preview inside the same box, and `Ctrl+P` returns to the draft with the caret intact. `Ctrl+S` saves from either mode; `Esc` cancels. Errors stay in the card above the field. The card width matches the task modal and the height settles inside the deck.

### Project file picker
`space f a` opens `ADD FILE`: a `PATH` field box, a `MATCHES` sheet under it while completing, and a `CAPTION` field when the sheet closes. Typing queries one directory at a time; `↑` / `↓` move, `Tab` or `Enter` completes (a directory appends `/`, a file fills the path and moves focus to the caption), `Esc` closes the sheet then the card, and `Ctrl+S` saves. Ignored and dot entries stay out of the sheet unless the typed segment names them. Errors stay in the card.

### Project file reader
`Enter` on a project-owned file opens a centered `ATTACHMENTS` card over Glance, listing the project-owned files with the chosen row selected. The card carries the same list, detail, reader, and system-open grammar as the task drawer: `TYPE`, `SIZE`, `PREVIEW`, `OPEN`, `CAPTION`, `URI`, and `PATH`; `Enter` opens the text, Markdown, or raster reader; `o` opens the stored file in the system file manager; `Esc` returns from the reader and closes the card. Task-owned files still open the task's attachment drawer in the Docket.

### Release page
`3` opens `RELEASES` from any page. Planned milestones sort before cut ones. The register rows read `REL-n`, the name (and version when the card has room), and a `PLANNED`, `BLOCKED`, or `CUT` stamp. The detail card is named `REL-n  name` and leads with `STATUS` and version, then the cut line: `Ready. Enter cuts.`, `Blocked. Enter arms a forced cut.`, `Forced cut armed. Enter again to cut.`, or `Cut recorded.` Blockers, the assigned task IDs with their statuses, and passive `COMMIT`, `TAG`, `REMOTE`, and `CUT` values follow. `Tab` moves between register and detail; `Enter` cuts a clean planned release or arms a blocked one; moving the selection disarms; `Esc` returns to the page it was opened from. Below 80 columns, one card is shown and `Tab` toggles it.

### Search page
`/` opens `SEARCH` from any page, remembering its origin, and starts fresh on every entry. Two modes, always worded in the results line and footer: type mode takes text and backspace (arrows inert), `Enter` submits (no-op on an empty query) and enters move mode when results exist; move mode moves with `j`/`k` or arrows and opens with `Enter`. `Esc` steps move → type (query and results intact) and type → the origin page; a text key or backspace in move mode returns to type mode applying that edit, and the results line then reads `N results for "…"` so displayed hits never silently belong to another query. Rows read kind word (padded to eight cells), title, then path in muted ink when it fits; the selected row is filled with the tab in a reserved first cell and expands instantly to the hit's full wrapped snippet (plus its path when the heading had to drop it, and `SEALED` when marked). `Enter` opens task, decision, question, and release details; context, artifact, invalid, and ID-less hits stay and name their path in the footer. An empty query teaches the covered kinds; searching replaces the list with `Searching current workspace…`; no matches reads `No matches for "…".`; a failure replaces the list with a coral `! SEARCH UNAVAILABLE`, the wrapped error, and — when the index is stale — the truth that old hits are withheld and the refresh key lives outside search. Overflow is counted in the results line (`+N above` / `+N below`), never cut silently.

### Find card (specified, not yet built)
`Ctrl+F` opens `FIND` in the inspector across every registered project. The first content row is an inset query strip with `>` in amber, the query, and the caret. Results are ranked by FTS and read `KIND`, project name, record ID, then title; `TASK`, `ADR`, `ASK`, and `FILE` are quiet chips, because the family is a category, not a state. The selected row is filled and carries the tab. One hairline separates the list from `PROJECT`, `MATCH`, `TITLE`, and `KIND`; `MATCH` comes first so the bracketed snippet survives at the 60x12 floor. `↑` / `↓` move, `PgUp` / `PgDn` scroll the detail, `Enter` opens a task from the current project, and `Esc` closes. A task from another project states that project and stays put; other record families are inspectable but read-only here. While the query is empty the card teaches what it covers; while it waits it reads `searching` in the edge; a failure replaces the list with a coral `! message`.

### Search strip (specified, not yet built)
`/` gives the tree card a first content row on the inset ground: `/` in amber, the query, and the caret. Matching task IDs and titles stay with their ancestors, and collapsed rows expand while the filter is active. `Enter` applies, `Esc` clears, and text keys go to the query instead of the shell.

### Filter card and filter strip
`space v f` replaces the tree's tiles with the `FILTER` card named in its edge, its right label reporting `matched/total`. One row per facet — `STATUS`, `OWNER`, `RELEASE`, `CRITERIA` — with the selected row filled and carrying the tab. Values read in words: `active, review`, `mine`, `REL-2`, or `all` in muted ink when the facet is unset. `Enter` or `l` opens the facet as a nested sheet named after it, with the same checkbox grammar as the scope sheet: at most five option rows, `[x]` / `[ ]` marks, a right-aligned live count per option, and the selected row filled. `Space` or `Enter` toggles an option, `j`/`k` move, `x` clears the open facet, `h`/`Esc` returns to the facet list, and `Esc` closes the card. Within a facet the chosen values are OR; across facets they are AND; the text query and the facet filters also AND. Counts follow the other facets and the query, so a row never promises results another row removes. Matching tasks keep their ancestors, and every branch expands while any filter is active.

With the card closed and filters applied, one plain state row sits above the tiles: `FILTER` in amber, then the active values joined by ` · ` (`status active, review · owner mine`), then the muted `matched/total` at the right edge. The row is not an inset; it reports state rather than accepting input. `esc` on the tree clears the filters and returns to the full ledger.

### Key index

`Space` replaces the footer hint row with the pending level: `KEYS  t task · f files · d decisions · q questions · r releases` with `esc close` right-aligned. The key is amber, the group name muted, and one-cell separators use ` · `. Actions that do not fit drop from the end; `esc close` never does. `t`, `f`, and `v` replace the row with their actions and a `TASK` / `FILES` / `VIEW` prefix; `d`, `q`, `r`, and `p` run immediately. `h` or left returns one level, `Esc` closes, and `Space` or `?` opens the full reference. The index is contextual: Glance omits task editing, Releases offers only `r c` and `p`, and a drawer offers its three switches.

`?` opens `KEYS · ALL` as the one centred card, over the dimmed deck: GLOBAL, MOVE, TASK, FILES, CONTEXT, VIEW, GLANCE, RELEASES, FORMS, and DRAWERS, with every chord written the way it is pressed. One column below 88 content cells, two at 88-95, three at 96 and over; `j`/`k` and `PgUp`/`PgDn` scroll, `g`/`G` jump, and `Esc` closes. The full reference, the leader row, and the footer hints all read from one binding registry.

### Footer
Plain ground, no band. The footer is short help, or the pending key index while a leader key is held. The tree shows `space keys`, `? all keys`, `/ search`, `tab pane`, `q quit`; the inspector swaps in `j/k scroll`; Glance uses `enter open` and `tab queue`; Releases adds `enter cut` and `esc back`; a question or decision drawer shows `space keys`, `f filter`, `s sort`, `j/k move`, `esc close`; its picker shows `j/k move`, `enter apply`, `esc back`. Attachments retain `space keys`, `j/k move`, `g/G ends`, `pgup/dn detail`, `esc close`; the attachment list swaps in `enter preview` or `enter open` and `o system`; the reader shows `j/k scroll`, `h/l section`, `t contents`, `o system`, `esc back`, and the ToC mode shows `j/k section`, `enter read`, `esc back`. The full reference shows `j/k scroll`, `pgup/dn page`, `esc close`. Forms, search, filter facets, and FIND keep their own field hints. Hints are `keys` in amber bold and descriptions muted, joined by two spaces after one leading space, dropped from the end to fit.

### Too-small frame
Below 60x12 the deck is replaced by three centred lines: `terminal too small: need 60x12`, the current size, and `resize the window, or press q to quit`. No card fragments survive.

### Web case file and demonstration

The browser case file uses a double amber rule, edge labels, a filled selected record, and status stamps that name their state. The perspective demonstration uses labeled tabs with visible selection and keyboard navigation; without JavaScript both illustrative panels remain readable. Terminal examples use a dark inset and monospaced text. Links and buttons expose an amber focus outline, and reduced-motion preference disables smooth scrolling.

## Do's and Don'ts

### Do:
- **Do** give every panel a frame and a name in its top edge; the edge is the heading, not a separate row. Task tiles follow the same rule at row scale.
- **Do** keep Glance next-action-first: ready work owns the height, proportions are drawn in the band, and health stays a quiet strip.
- **Do** keep every band segment worded: counts in the legend and a distinct glyph per state, so proportions survive `NO_COLOR` and light terminals.
- **Do** stack rail and queue below 80 columns in reading order and protect the band and first ready rows at the floor; never scroll a card sideways or hide a queue behind a menu.
- **Do** keep the release register as the only release surface; the task page keeps the `REL-n` reference without a drawer.
- **Do** keep the project profile and file picker in the same centred modal grammar as the task form, with one field box per value and the sheet nested under its field.
- **Do** make focus structural: double frame and amber name for the card in hand. Exactly one thing owns the keyboard: while the task modal is open, no deck card behind it keeps the focused frame.
- **Do** render every state as words first, then as a filled stamp; colour is reinforcement.
- **Do** keep the header bar the one painted band, and keep every card body and unselected tile transparent; only the selected tile is filled.
- **Do** use the inset ground for wells and chips; border grey for the meter track; and the selection fill for the selected tile.
- **Do** derive durations from the injected clock and claim timestamps, so goldens and screenshots stay truthful.
- **Do** keep the meter to open claims; done records never draw a bar.
- **Do** fill the folio row only with fields the record actually carries, and right-align `MOVED` so recency survives truncation; drop the row at the floor instead of losing a tile.
- **Do** keep every tile separator at one height, and let the next record peek below the stack when its top edge and title fit, so the rhythm never alternates and the card's bottom edge is met.
- **Do** make filters legible as data: one facet per row, chosen values in words, live counts in the sheet, and a state row that names what is active.
- **Do** keep the desk visible while a drawer browses; the task modal floats over it, fades the deck behind, and opens and closes as one deliberate act.
- **Do** cap option lists at five rows, show the position when they scroll, and keep them searchable; scope options are unique path scopes, while parent options are task rows that exclude the edited task and its descendants.
- **Do** keep every write explicit: a form with `Enter` (or `Ctrl+S` from a textarea) to save, `Esc` to cancel, and the error left in place.
- **Do** keep deletion behind its own card and a second `Enter`; show the child blocker before the user commits, and never delete from a bare key.
- **Do** keep release cuts explicit: `Enter` cuts a clean planned release, a blocked one arms a forced cut on the first `Enter` and records it on the second, and moving the selection disarms it.
- **Do** keep the FIND card read-only except for opening a current-project task; name the owning project when a result belongs elsewhere.
- **Do** teach the recovery in an empty state: name the task and print the exact attachment command.
- **Do** let the attachment reader own the inspector card: name the file in the edge, keep the ToC rail only when it earns 60 content cells, preview raster images only where the terminal carries Kitty graphics, and send everything else to the system file manager instead of faking a preview.

### Don't:
- **Don't** paint the terminal background or assume a dark one; the bar and the insets are the only grounds.
- **Don't** add series colours, gridlines, tooltips, or a second chart; the band encodes current proportions and the tally measures intake — neither is a score.
- **Don't** show more than one selection on Glance or Releases; only the focused queue or card carries a filled row.
- **Don't** put a heading row inside the cover or a tab strip inside a card that already has a name in its edge.
- **Don't** add a second frame weight, an icon set, or a decorative glyph family; rounded, double, `▌`, `━`, `·`, `?`, `!`, `▸`, `▾`, `▴` are the whole vocabulary.
- **Don't** put a heading row inside a card that already has a name in its edge.
- **Don't** encode state in colour alone; `NO_COLOR` must keep every distinction through text, weight, reverse video, underline, and the double frame.
- **Don't** number sections or add eyebrows; uppercase labels carry the structure.
- **Don't** draw an image on a terminal that cannot carry it, or imitate one with ASCII or block glyphs; fall back to the system file manager.
- **Don't** switch projects implicitly from a find result or treat a cross-project record as editable here.
