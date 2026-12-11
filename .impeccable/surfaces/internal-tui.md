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

### Docket (redesign, confirmed shape brief)

Scope of this contract: the project-local Docket page only (`docketBody`, task tiles, inspector preview in `internal/tui/view.go`). It realizes the tile grammar DESIGN.md already specifies, amended for accordion density. Glance, Decisions, Releases, modals, and all other surfaces are untouched.

THESIS: Scan first. The tree itself — not a detail page — answers what is ready, claimed, stale, blocked, or nearly done, with the selected task expanding into the full rich tile while the rest stay compact; the inspector beside it reads as a case file, not a label dump.

OWN-WORLD: Docket Desk unchanged — amber/teal/coral stamps, double-ruled focused card, rounded tiles, terminal ground, one painted header band. Tiles use ▸/▾ disclosure, !/?/· state marks, ━ idle meter, folio facts in tile-muted ink.

STORY: The developer opens the Docket, reads hierarchy and claim/idle/folio state in the list at a glance, watches the selected tile expand to the full case tile, reads the case-file preview, and acts (claim/status) from the existing guarded flows without losing place.

FIRST VIEWPORT: At 80+ columns a split deck: TASKS tree (40%, clamped 30-50) of accordion tiles beside the selected task's case file (stamp row, CLAIM/WINDOW, rendered DESCRIPTION, criteria/decisions/questions sections). Below 80 one list card; Enter opens the focused detail. At 60x12 compact tiles with the folio row yielding so at least two fit.

FORM: Code-led inside the established world; split threshold lowered 88 -> 80. No tile animation: fold/unfold and accordion expand/collapse are instant state changes (the earlier spring easing was removed at the user's request as slow and purposeless); selection and inspector swaps are instant. Idle meter length encodes age statically.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance

### Open Question View (confirmed shape brief)

Scope of this contract: the project-local Questions page only. It mirrors the Decisions page grammar inside the established Docket Desk world.

THESIS: The open questions as a queue, in the TUI. Shift-Q opens them critical-first; the preview and detail pages carry the full question, its context, and its anchors, and Enter jumps to the anchored task.

OWN-WORLD: Docket Desk unchanged — priority stamps (critical coral, high amber, medium/low muted), double-ruled focused list card, worded legend-free rows, terminal ground.

STORY: The developer presses Q anywhere, scans the queue by priority, reads the full question and context in the preview, and jumps to the anchored task when the question is about live work.

FIRST VIEWPORT: At 80+ columns a split deck: QUESTIONS list (40%, clamped 30-50) with priority-stamped rows beside the selected question's case file (stamp row, QUESTION, TASK/RELEASE/CREATED facts, CONTEXT, SCOPES). Below 80 one list card; Enter opens the full-width detail. At 60x12 one list card, stamp + ID + truncated text per row.

FORM: Code-led; Q opens from any deck page (not while searching, confirming, or in help/actions) remembering its origin (Esc returns), open questions first with an `a` toggle to include resolved (open-first ordering, `QUESTIONS · ALL` title), read-only except the anchor jump. Resolving stays on the CLI. Seed: none (pinned) "Shift-Q from anywhere, open only (Recommended)".

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance

### Releases Register + Task Artifacts (confirmed shape brief)

Scope of this contract: a read-only Releases page (`pageReleases`/`pageRelease` in `internal/tui`, opened with `3`) and an `ARTIFACTS` section in the existing task case file. No release cutting, no artifact promotion/opening, no Glance queue: those stay on the CLI and arrive only with their services.

THESIS: The milestone register, browsable. Planned releases sort before cut ones; a planned release with unfinished work or an open critical question is stamped BLOCKED in words, never by colour alone.

OWN-WORLD: Docket Desk unchanged — status stamps (PLANNED muted, BLOCKED coral, CUT done, FORCED amber), double-ruled focused list card, selected row filled, terminal ground. Artifact rows carry their visibility word (`DURABLE`/`LOCAL`) so local quarantine never reads as tracked.

STORY: The developer presses 3 from any deck page, scans the register (stamp, name, version), and reads one release's case file: its facts, its work set with live task statuses, what blocks it, and its open questions — then Esc back to the list, Esc again to the page they came from.

FIRST VIEWPORT: At 80+ columns a split deck: RELEASES list (40%, clamped 30-50) beside the selected release's case file (stamp row, VERSION/CREATED/CUT/COMMIT/TAG/REMOTE facts, TASKS work set, BLOCKERS when blocked, OPEN QUESTIONS, BODY when present). Below 80 one list card; Enter opens the full-width detail. At 60x12 one list card, stamp + version + name per row (version precedes the name so it survives the narrow column at 80). Task detail gains an ARTIFACTS section (path, visibility word, caption) after PATH SCOPES, and the task tile folio gains an `N ARTIFACTS` token when refs exist, ordered ahead of the REL/SCOPES tokens so it survives folio fitting at normal widths.

FORM: Code-led; mirrors the Questions page grammar exactly (origin memory with Esc, j/k movement, instant swaps, no new motion, no writes of any kind). Read-only by construction: Enter never acts on a release. Glance itself gains no queue: a blocked planned release joins the focusable ATTENTION rows (stamp, version, name; Tab to focus, Enter opens the case file), and clean planned or cut releases never appear on Glance. Seed: none (pinned) "add read only releases browsing and artifact refs in task detail".

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance

### Search Page (confirmed shape brief)

Scope of this contract: the project-local SEARCH page only (`pageSearch`, `searchBody`/`searchKey` in `internal/tui`), opened with `/`. The DESIGN.md tree-filter strip and cross-project FIND card remain deferred and untouched, as do the index service, ranking, and result cap.

THESIS: Jump, don't browse. Search refuses the flat two-line hit dump: unselected hits are compact one-line rows you scan by kind and title, and the selected hit expands in place with its full snippet so the choice to open is made on real match text, in one keystroke. It refuses a preview pane — opening the record is the point.

OWN-WORLD: Docket Desk unchanged — double-ruled focused SEARCH card, inset query strip with amber `/` and caret, filled selected row with `▌` tab, kind words in a fixed tabular column, terminal ground, one painted header band.

STORY: The developer presses `/` anywhere, types a few words, presses Enter to move, reads the expanded snippet of the leading hit, and opens the exact record — task, decision, question, or release detail — without leaving the terminal or losing the page they came from.

FIRST VIEWPORT: One full-width SEARCH card at every size: inset query strip first, then a worded results line (count, index freshness, mode; naming the searched query when the edited query has diverged), then compact hit rows with the selected hit expanded. At 60x12 the query strip, results line, selected hit, and as many compact rows as fit remain, snippet lines yielding whole before the selected title does, overflow counted in the results line.

FORM: Code-led inside the established world; two-mode input (type: Enter submits into move; move: j/k and arrows move, Enter opens, Esc steps back to type, Esc in type returns to the remembered origin; a text key in move mode returns to editing applying that edit). Question hits open the question detail; context/artifact/no-ID hits explain their path in the footer and stay. Re-entering with `/` starts fresh. No other new keys, no new data sources. Seed: none (pinned) "Expanded selected row (Recommended)".

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance

