package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/task"
)

// action is a footer hint or keyboard command the shell can run.
type action int

const (
	actionNone action = iota
	actionQuit
	actionPane
	actionRefresh
)

type hint struct {
	keys, desc string
	action     action
}

// hintSpan is the cell range a footer hint occupies, [start, end).
type hintSpan struct {
	start, end int
	action     action
}

// labelWidth is the masthead's label column; stateWidth is the narrow tree's
// right-aligned state column.
const (
	labelWidth = 8
	stateWidth = 9
)

// render assembles a full frame of exactly m.height lines: one header bar, the
// card deck, and one hint line.
func (m Model) render() string {
	if m.width == 0 {
		return "loading..."
	}
	if m.tooSmall() {
		return frame(m.tooSmallLines(), m.width, m.height)
	}
	lines := []string{m.header()}
	lines = append(lines, m.bodyLines()...)
	lines = append(lines, m.footer())
	return frame(lines, m.width, m.height)
}

// frame truncates, pads, and joins lines into exactly height rows of exactly
// width cells.
func frame(lines []string, width, height int) string {
	out := make([]string, 0, height)
	for i := range min(height, len(lines)) {
		out = append(out, padRight(ansi.Truncate(lines[i], width, "..."), width))
	}
	for len(out) < height {
		out = append(out, strings.Repeat(" ", width))
	}
	return strings.Join(out, "\n")
}

func (m Model) tooSmallLines() []string {
	lines := []string{
		fmt.Sprintf("terminal too small: need %dx%d", minWidth, minHeight),
		fmt.Sprintf("current: %dx%d", m.width, m.height),
		"",
		"resize the window, or press q to quit",
	}
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if line == "" {
			out = append(out, "")
			continue
		}
		pad := max(0, (m.width-lipgloss.Width(line))/2)
		out = append(out, strings.Repeat(" ", pad)+line)
	}
	return out
}

// header is the docket desk's one painted bar: identity on the left, live state
// as stamps on the right. Trailing stamps drop before the bar loses its gap.
func (m Model) header() string {
	if m.width <= 0 {
		return ""
	}
	left := m.styles.Header.Render(" ") + m.styles.HeaderName.Render("Dyad")
	if m.project.ID.Valid() {
		left += m.styles.Header.Render("  ") + m.styles.HeaderInk.Render(m.project.Name)
	}

	separator := m.styles.Header.Render("  ")
	segments := m.headerSegments()
	for {
		right := strings.Join(segments, separator)
		room := m.width - lipgloss.Width(left) - lipgloss.Width(right)
		if room >= 2 {
			return left + m.styles.Header.Render(strings.Repeat(" ", room)) + right
		}
		if len(segments) > 1 {
			segments = segments[:len(segments)-1]
			continue
		}
		// The last state segment stays, truncated to what the bar can hold: a
		// load error must not vanish just because the terminal is narrow.
		if space := m.width - lipgloss.Width(left) - 2; space >= 4 {
			truncated := ansi.Truncate(right, space, "...")
			return left + separator + truncated +
				m.styles.Header.Render(strings.Repeat(" ", max(0, space-lipgloss.Width(truncated))))
		}
		truncated := ansi.Truncate(left, m.width, "...")
		return truncated + m.styles.Header.Render(strings.Repeat(" ", max(0, m.width-lipgloss.Width(truncated))))
	}
}

// headerSegments lists the header's right-hand state, most important first.
func (m Model) headerSegments() []string {
	switch {
	case m.loadErr != nil:
		return []string{chip("! "+m.loadErr.Error(), m.styles.ChipHeld).render()}
	case !m.loaded:
		return []string{m.styles.HeaderMuted.Render("loading")}
	case m.refreshing:
		if m.options.Motion && m.spinnerFrame >= 2 {
			return []string{m.styles.HeaderInk.Render(spinnerFrames[m.spinnerFrame%len(spinnerFrames)]) +
				m.styles.HeaderMuted.Render(" loading")}
		}
		return []string{m.styles.HeaderMuted.Render("loading")}
	}

	segments := make([]string, 0, 5)
	if fresh := m.freshness(); fresh != "" {
		segments = append(segments, m.styles.HeaderMuted.Render(fresh))
	}
	segments = append(segments,
		m.countChip(m.inFlight(), "in flight", m.styles.ChipMotion),
		m.countChip(m.held(), "held", m.styles.ChipHeld),
	)
	if m.width >= narrowWidth {
		segments = append(segments, chip(fmt.Sprintf("%d records", len(m.tasks)), m.styles.ChipMuted).render())
	}
	if !m.options.Color {
		segments = append(segments, m.styles.HeaderMuted.Render("mono"))
	}
	return segments
}

// bodyLines renders the card deck: two cards side by side, or the one card the
// narrow layout can show.
func (m Model) bodyLines() []string {
	if m.narrow() {
		spec, content := m.narrowCard()
		return m.cardLines(spec, content)
	}

	leftSpec, leftContent := m.treeCard()
	rightSpec, rightContent := m.inspectorCard()
	left := m.cardLines(leftSpec, leftContent)
	right := m.cardLines(rightSpec, rightContent)
	lines := make([]string, 0, m.bodyHeight())
	for i := range len(left) {
		lines = append(lines, padRight(left[i], leftSpec.width)+" "+right[i])
	}
	return lines
}

// treeCard is the task file: rows on the left, the idle meter on the right.
func (m Model) treeCard() (cardSpec, []string) {
	spec := cardSpec{
		title:   "TASKS",
		focused: m.focus == FocusTree,
		width:   m.treeWidth,
		height:  m.bodyHeight(),
		marker:  m.treeMarker(),
	}
	if m.railWidth() > 0 {
		spec.right = "IDLE 0 \u00b7 " + formatSpan(m.railSpan())
	}
	return spec, m.treeLines(m.treeContentWidth(), m.paneRows)
}

// inspectorCard is the case file for the selected record, or the form or drawer
// that has taken its place.
func (m Model) inspectorCard() (cardSpec, []string) {
	spec := cardSpec{
		focused: m.focus == FocusInspector,
		width:   m.inspectorWidth(),
		height:  m.bodyHeight(),
		marker:  -1,
	}
	width := m.inspectorContentWidth()
	switch {
	case m.form.kind != formNone:
		spec.title = m.formTitle()
		spec.marker = m.formMarker(width)
		return spec, m.formLines(width, m.paneRows)
	case m.drawer != drawerNone:
		spec.title = m.drawerTitle()
		spec.marker = m.drawerMarker()
		if m.recordsLoaded {
			spec.right = fmt.Sprint(m.drawerLen())
		}
		return spec, m.drawerLines(width, m.paneRows)
	default:
		selected, ok := m.selectedTask()
		if ok {
			spec.title = selected.ID.String() + "  " + selected.Title
		} else {
			spec.title = "RECORD"
		}
		return spec, m.inspectorLines(width, m.paneRows)
	}
}

// narrowCard is the single card the narrow layout shows. It always follows the
// focus, so the card on screen is the card that owns the keyboard, and it is
// always the double-ruled one.
func (m Model) narrowCard() (cardSpec, []string) {
	spec, content := m.inspectorCard()
	if m.focus == FocusTree {
		spec, content = m.treeCard()
	}
	spec.width = m.width
	spec.focused = true
	return spec, content
}

func (m Model) formTitle() string {
	switch m.form.kind {
	case formNewTask:
		return "NEW TASK"
	case formEditTask:
		return "EDIT " + m.form.taskID.String()
	case formStatus:
		return "STATUS " + m.form.taskID.String()
	default:
		return "RECORD"
	}
}

func (m Model) drawerTitle() string {
	switch m.drawer {
	case drawerDecisions:
		return "DECISIONS"
	case drawerQuestions:
		return "QUESTIONS"
	default:
		return "RECORD"
	}
}

// treeMarker is the content row carrying the selected tile's tab, or -1 when
// the selected tile is not on screen or the card is unfocused.
func (m Model) treeMarker() int {
	if m.focus != FocusTree || m.selected < 0 {
		return -1
	}
	visible, pitch := m.treeTiles()
	if m.selected < m.treeOffset || m.selected >= m.treeOffset+visible {
		return -1
	}
	if offset, _ := tileDepth(m.rows[m.selected].Depth, m.treeContentWidth()); offset > 0 {
		// A nested tile draws the tab in its own indent, next to the frame.
		return -1
	}
	row := m.treeStripRows() + (m.selected-m.treeOffset)*pitch + 1
	if row >= m.paneRows {
		return -1
	}
	return row
}

// formMarker is the content row carrying the status picker's chosen transition.
func (m Model) formMarker(width int) int {
	if m.form.kind != formStatus || m.form.focus != 0 {
		return -1
	}
	offset := 0
	if m.form.err != "" {
		offset = len(wrapText("! "+m.form.err, max(1, width)))
	}
	return offset + m.statusChoiceRow() + m.form.choice
}

// statusChoiceRow is the content row of the status picker's first transition.
func (m Model) statusChoiceRow() int {
	if m.paneRows < compactFormRows {
		return 2
	}
	return 3
}

// treeLines renders the search strip and the visible task tiles as card
// content.
func (m Model) treeLines(width, rows int) []string {
	lines := make([]string, 0, rows)
	if m.treeStripRows() > 0 {
		lines = append(lines, m.searchStrip(width))
	}

	switch {
	case !m.loaded:
		lines = append(lines, "loading...")
	case m.loadErr != nil && len(m.rows) == 0:
		lines = append(lines,
			m.styles.Held.Render("! "+m.loadErr.Error()),
			"",
			m.styles.Muted.Render("r retry"),
		)
	case len(m.rows) == 0:
		if m.query != "" {
			lines = append(lines,
				m.styles.Muted.Render("No tasks match /"+m.query+"."),
				"",
				m.styles.Muted.Render("esc clears the filter"),
			)
			break
		}
		lines = append(lines,
			"No tasks in this project.",
			"",
			m.styles.Muted.Render(`Create one with: dyad task add "Title"`),
		)
	default:
		visible, pitch := m.treeTiles()
		end := min(len(m.rows), m.treeOffset+visible)
		for i := m.treeOffset; i < end; i++ {
			if i > m.treeOffset && pitch > taskTileRows {
				lines = append(lines, "")
			}
			lines = append(lines, m.treeTile(i, width)...)
		}
	}
	for len(lines) < rows {
		lines = append(lines, "")
	}
	return lines[:min(len(lines), rows)]
}

// searchStrip is the tree card's first content row while a query is live.
func (m Model) searchStrip(width int) string {
	spans := []span{{text: "/", style: m.styles.Accent}}
	spans = append(spans, m.inputSpans(m.query, len([]rune(m.query)), max(1, width-1), m.searchEditing)...)
	return renderSpans(width, m.styles.Inset, spans...)
}

// treeTile draws one task as an outlined card: the ID and the self-reported
// claim mark sit in the top edge, the title shares a row with the state stamp,
// and the claimant shares a row with the idle meter. Nested tasks step their
// whole tile in from the left, so depth keeps the right edge and the meters
// aligned.
func (m Model) treeTile(index, width int) []string {
	r := m.rows[index]
	offset, content := tileDepth(r.Depth, width)
	tileWidth := max(1, width-offset)
	base, edge, id, title := m.tileStyles(index)
	lines := []string{
		m.tileTop(tileWidth, base, edge, id, r.Task),
		m.tileTitle(index, tileWidth, content, base, edge, title),
		m.tileClaim(index, tileWidth, content, base, edge),
		m.tileBottom(tileWidth, base, edge),
	}
	prefix := strings.Repeat(" ", offset)
	for i := range lines {
		lines[i] = prefix + lines[i]
	}
	if offset > 0 && index == m.selected && m.focus == FocusTree {
		// The tab sits in the last indent cell, joined to the tile's title row.
		lines[1] = strings.Repeat(" ", offset-1) + m.styles.Marker.Render("\u258c") + lines[1][offset:]
	}
	return lines
}

// tileDepth splits a task's depth into the tile's frame offset and the indent
// that stays inside the tile. The frame steps in two cells per level, stops at
// maxTaskTileInset, and never narrows the tile below minTaskTileWidth; deeper
// levels continue the indent inside the tile.
func tileDepth(depth, width int) (offset, content int) {
	offset = min(2*depth, maxTaskTileInset, max(0, width-minTaskTileWidth))
	offset -= offset % 2
	return offset, 2*depth - offset
}

// tileStyles resolves the tile ground and frame. Tiles are outlined on the
// terminal's own ground; only the selected tile is filled and amber-framed
// while the tree owns the keyboard. Otherwise it underlines its title.
func (m Model) tileStyles(index int) (base, edge, id, title lipgloss.Style) {
	base = lipgloss.NewStyle()
	edge = m.styles.TileEdge
	id = m.styles.CardTitle
	title = lipgloss.NewStyle()
	if index != m.selected {
		return base, edge, id, title
	}
	if m.focus == FocusTree {
		return m.styles.SelectedRow, m.styles.FocusBorder, m.styles.FocusTitle, title
	}
	return base, edge, id, m.styles.UnfocusedRow
}

// tileTop draws the tile's top edge with the task ID and, when the task carries
// claim metadata, the self-reported mark.
func (m Model) tileTop(width int, base, edge, id lipgloss.Style, t task.Task) string {
	label := t.ID.String()
	claim := hasClaim(t) && tileMarkFits(width, lipgloss.Width(label))
	fill := max(1, width-5-lipgloss.Width(label))
	if claim {
		fill = max(0, width-20-lipgloss.Width(label))
	}
	spans := []span{
		{text: "\u256d\u2500 ", style: edge},
		{text: label, style: id},
	}
	if claim {
		middle := " "
		if fill > 0 {
			middle = " " + strings.Repeat("\u2500", fill) + " "
		}
		spans = append(spans,
			span{text: middle, style: edge},
			span{text: "SELF-REPORTED", style: m.styles.TileMuted},
			span{text: " \u256e", style: edge},
		)
	} else {
		spans = append(spans,
			span{text: " " + strings.Repeat("\u2500", fill), style: edge},
			span{text: "\u256e", style: edge},
		)
	}
	return renderSpans(width, base, spans...)
}

// tileMarkFits reports whether a tile edge can carry its ID and claim mark.
func tileMarkFits(width, idWidth int) bool {
	return width >= 19+idWidth
}

// tileTitle draws the state mark and title beside the status stamp. A parent
// carries a disclosure triangle before its state mark so expansion is visible.
func (m Model) tileTitle(index, width, indentWidth int, base, edge, title lipgloss.Style) string {
	r := m.rows[index]
	inner := max(1, width-4)
	indent := strings.Repeat(" ", indentWidth)
	disclosure := " "
	if r.HasChildren {
		disclosure = "\u25be"
		if m.collapsed[r.Task.ID] {
			disclosure = "\u25b8"
		}
	}
	stamp := m.statusChip(r.Task.Status)
	budget := inner - len(indent) - 3 - lipgloss.Width(stamp.text)
	titleText := ""
	if budget >= 4 {
		titleText = ansi.Truncate(r.Task.Title, budget, "...")
	}
	pad := max(0, inner-len(indent)-3-lipgloss.Width(titleText)-lipgloss.Width(stamp.text))
	body := renderSpans(inner, base,
		span{text: indent},
		span{text: disclosure, style: m.styles.Muted},
		span{text: stateMark(r.Task.Status), style: m.stateMarkStyle(r.Task.Status)},
		span{text: " " + titleText, style: title},
		span{text: strings.Repeat(" ", pad)},
		span{text: stamp.text, style: stamp.style},
	)
	return m.tileFrame(width, base, edge, body)
}

// tileClaim draws the claimant beside the idle meter and its exact delay. When
// the edge cannot hold the claim mark, the row carries it instead.
func (m Model) tileClaim(index, width, indentWidth int, base, edge lipgloss.Style) string {
	r := m.rows[index]
	inner := max(1, width-4)
	indent := strings.Repeat(" ", indentWidth)
	mark := ""
	if hasClaim(r.Task) && !tileMarkFits(width, lipgloss.Width(r.Task.ID.String())) {
		mark = "SELF-REPORTED "
	}
	block, blockWidth := m.tileMeter(r, m.railWidth(), base)
	gap := 0
	if blockWidth > 0 {
		gap = 1
	}
	leftWidth := max(0, inner-blockWidth-gap)
	text := claimIdentity(r.Task)
	if available := leftWidth - len(indent) - len(mark); available < 3 {
		text = ""
	} else {
		text = ansi.Truncate(text, available, "...")
	}
	left := renderSpans(leftWidth, base,
		span{text: indent},
		span{text: mark, style: m.styles.TileMuted},
		span{text: text, style: m.styles.TileMuted},
	)
	return m.tileFrame(width, base, edge, left+base.Render(strings.Repeat(" ", gap))+block)
}

// tileMeter draws the claim window on the shared idle rail and returns the
// block's exact width. Claims outside the rail window keep it empty.
func (m Model) tileMeter(r row, cells int, base lipgloss.Style) (string, int) {
	if cells <= 0 {
		return "", 0
	}
	block := m.railBar(r, cells)
	width := cells
	if idle, ok := m.idleSpans()[r.Task.ID]; ok {
		delay := formatSpan(idle.end.Sub(idle.start))
		block += base.Render(" ") + m.styles.TileMuted.Inherit(base).Render(delay)
		width += 1 + lipgloss.Width(delay)
	}
	return block, width
}

// tileBottom closes the tile frame.
func (m Model) tileBottom(width int, base, edge lipgloss.Style) string {
	return renderSpans(width, base, span{
		text:  "\u2570" + strings.Repeat("\u2500", max(0, width-2)) + "\u256f",
		style: edge,
	})
}

// tileFrame joins one content row between the tile's side edges.
func (m Model) tileFrame(width int, base, edge lipgloss.Style, body string) string {
	frame := edge.Inherit(base)
	return frame.Render("\u2502") + base.Render(" ") + body + base.Render(" ") + frame.Render("\u2502")
}

// hasClaim reports whether a task carries self-reported claim metadata.
func hasClaim(t task.Task) bool {
	return t.ClaimedBy != nil || t.ClaimedAt != nil ||
		t.ClaimedByHarness != nil || t.ClaimedByModel != nil
}

// claimIdentity names the claimant without the mark, which the tile's top edge
// carries.
func claimIdentity(t task.Task) string {
	if !hasClaim(t) {
		return "unclaimed"
	}
	label := "unknown"
	if t.ClaimedBy != nil && strings.TrimSpace(*t.ClaimedBy) != "" {
		label = *t.ClaimedBy
	}
	if meta := joinNonEmpty(" \u00b7 ", derefString(t.ClaimedByHarness), derefString(t.ClaimedByModel)); meta != "" {
		label += " \u00b7 " + meta
	}
	return label
}

// stateMark is the tree's one-cell state vocabulary.
func stateMark(status task.Status) string {
	switch status {
	case task.StatusBlocked:
		return "!"
	case task.StatusAwaitingReview:
		return "?"
	case task.StatusInProgress:
		return "\u00b7"
	default:
		return " "
	}
}

// stateMarkStyle colours a state mark; the glyph carries the state without it.
func (m Model) stateMarkStyle(status task.Status) lipgloss.Style {
	switch status {
	case task.StatusBlocked, task.StatusAwaitingReview:
		return m.styles.Held
	case task.StatusInProgress:
		return m.styles.Motion
	}
	return lipgloss.NewStyle()
}

// railBar places one claim window on the shared meter scale. Bars are glyphs in
// every mode, so the strip survives copy, grep, and terminals without the
// inset ground.
func (m Model) railBar(r row, cells int) string {
	idle, ok := m.idleSpans()[r.Task.ID]
	if !ok {
		return m.styles.Track.Render(strings.Repeat(" ", cells))
	}
	span := m.railSpan()
	width := int(int64(cells) * int64(idle.end.Sub(idle.start)) / int64(span))
	width = clamp(width, 2, cells)

	style := m.styles.BarMotion
	if idle.status == task.StatusBlocked || idle.status == task.StatusAwaitingReview {
		style = m.styles.BarHeld
	}
	return style.Render(strings.Repeat("\u2501", width)) +
		m.styles.Track.Render(strings.Repeat(" ", cells-width))
}

// inspectorLines renders the visible window of the case file.
func (m Model) inspectorLines(width, rows int) []string {
	if rows <= 0 {
		return nil
	}
	content := m.inspectorContent(width)
	lines := make([]string, 0, rows)
	for i := m.inspectorOffset; i < len(content) && len(lines) < rows; i++ {
		lines = append(lines, ansi.Truncate(content[i], width, "..."))
	}
	for len(lines) < rows {
		lines = append(lines, "")
	}
	return lines
}

// inspectorContent returns the case file, unscrolled.
func (m Model) inspectorContent(width int) []string {
	if !m.loaded {
		return []string{m.styles.Muted.Render("loading...")}
	}
	if m.selected < 0 || m.selected >= len(m.rows) {
		return nil
	}

	selected := m.rows[m.selected].Task
	lines := []string{}
	if m.actionErr != "" {
		for _, line := range wrapText("! "+m.actionErr, width) {
			lines = append(lines, m.styles.Held.Render(line))
		}
	}
	if m.detailErr != nil {
		for _, line := range wrapText("! "+m.detailErr.Error(), width) {
			lines = append(lines, m.styles.Held.Render(line))
		}
	}
	if m.detail.Task.ID != m.selectedID {
		return append(lines, m.styles.Muted.Render("loading..."))
	}

	lines = append(lines, m.chipRow(selected), "")
	claimed := selected.ClaimedBy != nil
	if claimed {
		claim := *selected.ClaimedBy
		if meta := joinNonEmpty(" \u00b7 ", derefString(selected.ClaimedByHarness), derefString(selected.ClaimedByModel)); meta != "" {
			claim += " \u00b7 " + meta
		}
		lines = append(lines, m.mastheadRow("CLAIM", claim))
		lines = append(lines, strings.Repeat(" ", labelWidth+2)+m.styles.Muted.Render("[SELF-REPORTED]"))
	}
	lines = append(lines, m.mastheadRow("WINDOW", m.windowLine(selected)))

	if parent := m.detail.Parent; parent != nil {
		lines = append(lines, m.mastheadRow("PARENT", parent.ID.String()+"  "+parent.Title))
	}

	lines = append(lines, "", m.styles.Rule.Render(strings.Repeat("\u2500", max(1, width))), "")

	if len(selected.PathScopes) > 0 {
		lines = append(lines, m.sectionLabel("PATH SCOPES"))
		for _, scope := range selected.PathScopes {
			lines = append(lines, "  "+scope)
		}
		lines = append(lines, "")
	}
	if len(selected.AcceptanceCriteria) > 0 {
		lines = append(lines, m.sectionLabel("ACCEPTANCE CRITERIA"))
		for _, criterion := range selected.AcceptanceCriteria {
			mark := "[ ]"
			if criterion.Satisfied {
				mark = "[x]"
			}
			lines = append(lines, "  "+mark+" "+criterion.Text)
		}
		lines = append(lines, "")
	}
	if decisions := m.detail.Decisions; len(decisions) > 0 {
		idWidth := decisionIDWidth(decisions)
		lines = append(lines, m.sectionLabel("DECISIONS"))
		for _, d := range decisions {
			lines = append(lines, fmt.Sprintf("  %-*s  %s", idWidth, d.ID.String(), d.Title))
		}
		lines = append(lines, "")
	}
	if questions := m.detail.Questions; len(questions) > 0 {
		idWidth := questionIDWidth(questions)
		lines = append(lines, m.sectionLabel("OPEN QUESTIONS"))
		for _, q := range questions {
			priority := m.styles.Muted.Render(q.Priority.String())
			if q.Priority == question.PriorityHigh || q.Priority == question.PriorityCritical {
				priority = m.styles.Held.Render(q.Priority.String())
			}
			lines = append(lines, fmt.Sprintf("  %-*s  %s  %s", idWidth, q.ID.String(), q.Question, priority))
		}
		lines = append(lines, "")
	}

	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// chipRow stamps the record's state and its completion tracking.
func (m Model) chipRow(selected task.Task) string {
	row := m.statusChip(selected.Status).render()
	if selected.CompletionRatio == nil {
		return row
	}
	row += "  " + chip(fmt.Sprintf("PARTIAL %.0f%%", *selected.CompletionRatio*100), m.styles.ChipAccent).render()
	if selected.PartialReasonDecisionID != nil {
		row += "  " + m.styles.Muted.Render("reason "+selected.PartialReasonDecisionID.String())
	}
	return row
}

// mastheadRow is one label-and-value line of the case file.
func (m Model) mastheadRow(label, value string) string {
	return m.styles.Muted.Render(fmt.Sprintf("%-*s", labelWidth, label)) + "  " + value
}

// sectionLabel is a tracked uppercase section heading.
func (m Model) sectionLabel(text string) string {
	return m.styles.Muted.Render(text)
}

// windowLine states how long the record has been claimed and when it last
// moved. Claims are self-reported, so the wording stays factual.
func (m Model) windowLine(selected task.Task) string {
	if selected.ClaimedAt == nil {
		return m.styles.Muted.Render("no claim recorded")
	}
	now := m.nowTime()
	claimed := formatSpan(now.Sub(*selected.ClaimedAt))
	moved := formatSpan(now.Sub(selected.UpdatedAt))
	return "claimed " + claimed + " ago \u00b7 moved " + moved + " ago"
}

func (m Model) footer() string {
	line, _ := m.footerLayout()
	if len(line) == 0 {
		return strings.Repeat(" ", m.width)
	}
	return padRight(m.footerRendered(), m.width)
}

// footerRendered draws the fitted hint line with keycaps in accent ink and
// descriptions muted.
func (m Model) footerRendered() string {
	var builder strings.Builder
	builder.WriteString(" ")
	for i, h := range m.fittedHints() {
		if i > 0 {
			builder.WriteString("  ")
		}
		builder.WriteString(m.styles.Accent.Render(h.keys))
		builder.WriteString(" ")
		builder.WriteString(m.styles.Muted.Render(h.desc))
	}
	return builder.String()
}

// footerHints returns the hints for the current state. Hints are dropped from
// the end when the line does not fit, so the pane toggle stays visible at the
// narrow widths.
func (m Model) footerHints() []hint {
	switch {
	case m.searchEditing:
		return []hint{
			{keys: "enter", desc: "apply"},
			{keys: "esc", desc: "clear"},
		}
	case m.form.parentOpen || m.form.scopeOpen:
		return []hint{
			{keys: "type", desc: "find"},
			{keys: "\u2191/\u2193", desc: "move"},
			{keys: "enter", desc: "choose"},
			{keys: "esc", desc: "close"},
		}
	case (m.form.kind == formNewTask || m.form.kind == formEditTask) &&
		(m.form.focus == fieldParent || m.form.focus == fieldScopes):
		return []hint{
			{keys: "space", desc: "pick"},
			{keys: "tab", desc: "field"},
			{keys: "enter", desc: "save"},
			{keys: "esc", desc: "cancel"},
		}
	case m.form.kind == formNewTask || m.form.kind == formEditTask:
		return []hint{
			{keys: "tab", desc: "field"},
			{keys: "shift+tab", desc: "back"},
			{keys: "enter", desc: "save"},
			{keys: "esc", desc: "cancel"},
		}
	case m.form.kind == formStatus:
		return []hint{
			{keys: "j/k", desc: "status"},
			{keys: "tab", desc: "summary"},
			{keys: "enter", desc: "apply"},
			{keys: "esc", desc: "cancel"},
		}
	}
	if !m.loaded || (m.loadErr != nil && len(m.rows) == 0) {
		return []hint{
			{keys: "q", desc: "quit", action: actionQuit},
			{keys: "r", desc: "refresh", action: actionRefresh},
		}
	}
	if m.drawer != drawerNone && m.focus == FocusInspector {
		return []hint{
			{keys: "j/k", desc: "move"},
			{keys: "d", desc: "adrs"},
			{keys: "Q", desc: "asks"},
			{keys: "g/G", desc: "ends"},
			{keys: "pgup/dn", desc: "detail"},
			{keys: "esc", desc: "close"},
		}
	}
	paneLabel := "pane"
	if m.narrow() {
		if m.focus == FocusTree {
			paneLabel = "inspector"
		} else {
			paneLabel = "tasks"
		}
	}
	if m.focus == FocusInspector {
		return []hint{
			{keys: "q", desc: "quit", action: actionQuit},
			{keys: "tab", desc: paneLabel, action: actionPane},
			{keys: "j/k", desc: "scroll"},
			{keys: "r", desc: "refresh", action: actionRefresh},
		}
	}
	return []hint{
		{keys: "q", desc: "quit", action: actionQuit},
		{keys: "tab", desc: paneLabel, action: actionPane},
		{keys: "a", desc: "new"},
		{keys: "e", desc: "edit"},
		{keys: "s", desc: "status"},
		{keys: "c", desc: "claim"},
		{keys: "/", desc: "search"},
		{keys: "d", desc: "adrs"},
		{keys: "Q", desc: "asks"},
		{keys: "r", desc: "refresh", action: actionRefresh},
	}
}

// fittedHints drops hints from the end until the line fits the frame.
func (m Model) fittedHints() []hint {
	hints := m.footerHints()
	for len(hints) > 1 {
		line, _ := layoutHints(hints)
		if lipgloss.Width(line) <= m.width {
			return hints
		}
		hints = hints[:len(hints)-1]
	}
	return hints
}

// footerLayout returns the fitted footer line and the cell spans of its
// actionable hints. The line includes the single leading space the footer
// draws.
func (m Model) footerLayout() (string, []hintSpan) {
	line, spans := layoutHints(m.fittedHints())
	if lipgloss.Width(line) > m.width {
		return ansi.Truncate(line, m.width, ""), nil
	}
	return line, spans
}

func layoutHints(hints []hint) (string, []hintSpan) {
	var (
		builder strings.Builder
		spans   []hintSpan
		offset  = 1
	)
	builder.WriteString(" ")
	for i, h := range hints {
		if i > 0 {
			builder.WriteString("  ")
			offset += 2
		}
		text := h.keys + " " + h.desc
		start := offset
		builder.WriteString(text)
		offset += lipgloss.Width(text)
		if h.action != actionNone {
			spans = append(spans, hintSpan{start: start, end: offset, action: h.action})
		}
	}
	return builder.String(), spans
}

func decisionIDWidth(decisions []decision.Decision) int {
	width := 0
	for _, d := range decisions {
		width = max(width, lipgloss.Width(d.ID.String()))
	}
	return width
}

func questionIDWidth(questions []question.Question) int {
	width := 0
	for _, q := range questions {
		width = max(width, lipgloss.Width(q.ID.String()))
	}
	return width
}

func padRight(s string, width int) string {
	if gap := width - lipgloss.Width(s); gap > 0 {
		return s + strings.Repeat(" ", gap)
	}
	return s
}

func padLeft(s string, width int) string {
	if gap := width - lipgloss.Width(s); gap > 0 {
		return strings.Repeat(" ", gap) + s
	}
	return s
}

// joinNonEmpty drops empty values and joins the rest with separator.
func joinNonEmpty(separator string, values ...string) string {
	kept := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			kept = append(kept, value)
		}
	}
	return strings.Join(kept, separator)
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// formatSpan renders a meter scale in the shortest honest unit.
func formatSpan(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh%02d", int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%dd%02d", int(d.Hours())/24, int(d.Hours())%24)
	}
}
