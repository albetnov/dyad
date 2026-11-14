package tree

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/render"
)

// Content is the card content: the search strip and the visible task tiles,
// padded to exactly height lines.
func (m *Model) Content() []string {
	return m.lines(m.width, m.height)
}

func (m *Model) lines(width, rows int) []string {
	lines := make([]string, 0, rows)
	if m.filtering {
		lines = append(lines, m.filterCard(width)...)
		for len(lines) < rows {
			lines = append(lines, "")
		}
		return lines[:min(len(lines), rows)]
	}
	if m.StripRows() > 0 {
		if m.editing || m.query != "" {
			lines = append(lines, m.searchStrip(width))
		}
		if m.filter.active() {
			lines = append(lines, m.filterStrip(width))
		}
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
		switch {
		case m.query != "" && m.filter.active():
			lines = append(lines,
				m.styles.Muted.Render("No tasks match /"+m.query+" and the filters."),
				"",
				m.styles.Muted.Render("space v f adjusts · esc clears"),
			)
		case m.query != "":
			lines = append(lines,
				m.styles.Muted.Render("No tasks match /"+m.query+"."),
				"",
				m.styles.Muted.Render("esc clears the filter"),
			)
		case m.filter.active():
			lines = append(lines,
				m.styles.Muted.Render("No tasks match."),
				"",
				m.styles.Muted.Render("space v f adjusts · esc clears"),
			)
		default:
			lines = append(lines,
				"No tasks in this project.",
				"",
				m.styles.Muted.Render(`Create one with: dyad task add "Title"`),
			)
		}
	default:
		for _, slot := range m.layout() {
			for len(lines) < slot.Top {
				lines = append(lines, "")
			}
			lines = append(lines, m.tile(slot.Index, width)...)
		}
	}
	for len(lines) < rows {
		lines = append(lines, "")
	}
	return lines[:min(len(lines), rows)]
}

// Marker is the content row carrying the selected tile's tab, or -1 when the
// selected tile is not on screen or the card is unfocused.
func (m *Model) Marker() int {
	if !m.focused {
		return -1
	}
	if m.filtering {
		if !m.facetOpen {
			return int(m.facetMode)
		}
		options := facetOptions(m.facetMode, m.tasks)
		if len(options) == 0 {
			return -1
		}
		start := facetWindow(m.facetCursor, len(options))
		return m.facetCursor - start
	}
	if m.selected < 0 {
		return -1
	}
	if offset, _ := tileDepth(m.rows[m.selected].Depth, m.width); offset > 0 {
		// A nested tile draws the tab in its own indent, next to the frame.
		return -1
	}
	for _, slot := range m.layout() {
		if slot.Index != m.selected {
			continue
		}
		row := m.StripRows() + slot.Top + 1
		if row >= m.height {
			return -1
		}
		return row
	}
	return -1
}

// RailLabel is the card's right-edge label for the idle meter, or empty when
// the rail has no cells.
func (m *Model) RailLabel() string {
	if m.railWidth <= 0 {
		return ""
	}
	return "IDLE 0 \u00b7 " + render.FormatSpan(m.railSpan())
}

// StripRows is the number of task rows the search and filter strips take.
func (m *Model) StripRows() int {
	if m.filtering {
		return 0
	}
	rows := 0
	if m.editing || m.query != "" {
		rows++
	}
	if m.filter.active() {
		rows++
	}
	return rows
}

// TileSlot is one visible tile's top content row, after the search and filter
// strips. A partial slot is the next record peeking below the last complete
// tile so an overflowing list reaches the card's bottom edge.
type TileSlot struct {
	Index   int
	Top     int
	Partial bool
}

// layout places the visible tiles in the card's content rows. Every separator
// carries the same number of rows, at most one, so the stack keeps one pitch
// while it scrolls. When the list continues and at least a tile's top edge and
// title still fit below the last complete tile, that next record peeks through
// instead of leaving the rows empty.
func (m *Model) layout() []TileSlot {
	height := m.tileRows()
	rows := max(0, m.height-m.StripRows())
	remaining := len(m.rows) - m.offset
	if rows <= 0 || remaining <= 0 {
		return nil
	}
	count := rows / height
	if count == 0 {
		count = 1
	}
	count = min(count, remaining)
	slack := max(0, rows-count*height)
	gaps := count - 1
	// A separator takes a blank row only when the slack covers every separator.
	// Dealing a partial slack out unevenly would alternate tight and wide gaps.
	extra := 0
	if gaps > 0 && slack >= gaps {
		extra = 1
	}
	slots := make([]TileSlot, 0, count+1)
	top := 0
	for i := range count {
		slots = append(slots, TileSlot{Index: m.offset + i, Top: top})
		if i < gaps {
			top += height + extra
		}
	}
	if m.offset+count < len(m.rows) {
		peek := top + height + extra
		if rows-peek >= 2 {
			slots = append(slots, TileSlot{Index: m.offset + count, Top: peek, Partial: true})
		}
	}
	return slots
}

// Tiles reports how many complete tiles the card shows and the pitch between
// the first two. Separators share one height, so the pitch is constant while
// the list scrolls; the peeking record is not counted.
func (m *Model) Tiles() (count, pitch int) {
	slots := m.layout()
	if len(slots) == 0 {
		return 1, m.tileRows()
	}
	count = len(slots)
	if slots[count-1].Partial {
		count--
	}
	if count == 0 {
		count = 1
	}
	pitch = m.tileRows()
	if len(slots) >= 2 {
		pitch = slots[1].Top - slots[0].Top
	}
	return count, pitch
}

// TitleLine is the content row of a visible tile's title row.
func (m *Model) TitleLine(index int) (int, bool) {
	for _, slot := range m.layout() {
		if slot.Index == index {
			return m.StripRows() + slot.Top + 1, true
		}
	}
	return 0, false
}

// RowAt maps content-relative cells to the task tile they belong to. Clicks on
// the gap between tiles belong to no row.
func (m *Model) RowAt(_, y int) (int, bool) {
	if m.filtering {
		return 0, false
	}
	line := y - m.StripRows()
	if line < 0 {
		return 0, false
	}
	height := m.tileRows()
	for _, slot := range m.layout() {
		if line >= slot.Top && line < slot.Top+height {
			return slot.Index, true
		}
	}
	return 0, false
}

// HasOpenClaims reports whether any record carries a claim window worth
// metering.
func (m *Model) HasOpenClaims() bool {
	return len(m.idleSpans()) > 0
}

// searchStrip is the tree card's first content row while a query is live.
func (m *Model) searchStrip(width int) string {
	spans := []render.Span{{Text: "/", Style: m.styles.Accent}}
	spans = append(spans, render.InputSpans(m.styles, m.query, len([]rune(m.query)), max(1, width-1), m.editing)...)
	return render.Spans(width, m.styles.Inset, spans...)
}

// tile draws one task as an outlined card: the ID and the self-reported claim
// mark sit in the top edge, the title shares a row with the state stamp, and
// the claimant shares a row with the idle meter. Nested tasks step their whole
// tile in from the left, so depth keeps the right edge and the meters aligned.
func (m *Model) tile(index, width int) []string {
	r := m.rows[index]
	offset, content := tileDepth(r.Depth, width)
	tileWidth := max(1, width-offset)
	base, edge, id, title := m.tileStyles(index)
	lines := []string{
		m.tileTop(tileWidth, base, edge, id, r.Task),
		m.tileTitle(index, tileWidth, content, base, edge, title),
		m.tileClaim(index, tileWidth, content, base, edge),
	}
	if m.tileRows() == tileFolioRows {
		lines = append(lines, m.tileFolio(index, tileWidth, content, base, edge))
	}
	lines = append(lines, m.tileBottom(tileWidth, base, edge))
	prefix := strings.Repeat(" ", offset)
	for i := range lines {
		lines[i] = prefix + lines[i]
	}
	if offset > 0 && index == m.selected && m.focused {
		// The tab sits in the last indent cell, joined to the tile's title row.
		lines[1] = strings.Repeat(" ", offset-1) + m.styles.Marker.Render("\u258c") + lines[1][offset:]
	}
	return lines
}

// tileDepth splits a task's depth into the tile's frame offset and the indent
// that stays inside the tile. The frame steps in two cells per level, stops at
// maxTileInset, and never narrows the tile below minTileWidth; deeper levels
// continue the indent inside the tile.
func tileDepth(depth, width int) (offset, content int) {
	offset = min(2*depth, maxTileInset, max(0, width-minTileWidth))
	offset -= offset % 2
	return offset, 2*depth - offset
}

// tileStyles resolves the tile ground and frame. Tiles are outlined on the
// terminal's own ground; only the selected tile is filled and amber-framed
// while the tree owns the keyboard. Otherwise it underlines its title.
func (m *Model) tileStyles(index int) (base, edge, id, title lipgloss.Style) {
	base = lipgloss.NewStyle()
	edge = m.styles.TileEdge
	id = m.styles.CardTitle
	title = lipgloss.NewStyle()
	if index != m.selected {
		return base, edge, id, title
	}
	if m.focused {
		return m.styles.SelectedRow, m.styles.FocusBorder, m.styles.FocusTitle, title
	}
	return base, edge, id, m.styles.UnfocusedRow
}

// tileTop draws the tile's top edge with the task ID and, when the task carries
// claim metadata, the self-reported mark.
func (m *Model) tileTop(width int, base, edge, id lipgloss.Style, t task.Task) string {
	label := t.Number.String()
	claim := hasClaim(t) && tileMarkFits(width, lipgloss.Width(label))
	fill := max(1, width-5-lipgloss.Width(label))
	if claim {
		fill = max(0, width-20-lipgloss.Width(label))
	}
	spans := []render.Span{
		{Text: "\u256d\u2500 ", Style: edge},
		{Text: label, Style: id},
	}
	if claim {
		middle := " "
		if fill > 0 {
			middle = " " + strings.Repeat("\u2500", fill) + " "
		}
		spans = append(spans,
			render.Span{Text: middle, Style: edge},
			render.Span{Text: "SELF-REPORTED", Style: m.styles.TileMuted},
			render.Span{Text: " \u256e", Style: edge},
		)
	} else {
		spans = append(spans,
			render.Span{Text: " " + strings.Repeat("\u2500", fill), Style: edge},
			render.Span{Text: "\u256e", Style: edge},
		)
	}
	return render.Spans(width, base, spans...)
}

// tileMarkFits reports whether a tile edge can carry its ID and claim mark.
func tileMarkFits(width, idWidth int) bool {
	return width >= 19+idWidth
}

// tileTitle draws the state mark and title beside the status stamp. A parent
// carries a disclosure triangle before its state mark so expansion is visible.
func (m *Model) tileTitle(index, width, indentWidth int, base, edge, title lipgloss.Style) string {
	r := m.rows[index]
	inner := max(1, width-4)
	indent := strings.Repeat(" ", indentWidth)
	disclosure := " "
	if r.HasChildren && !m.editing && m.query == "" && !m.filter.active() {
		disclosure = "\u25be"
		if m.collapsedNow(r.Task) {
			disclosure = "\u25b8"
		}
	}
	stamp := render.StatusChip(m.styles, r.Task.Status)
	budget := inner - len(indent) - 3 - lipgloss.Width(stamp.Text)
	titleText := ""
	if budget >= 4 {
		titleText = ansi.Truncate(r.Task.Title, budget, "...")
	}
	pad := max(0, inner-len(indent)-3-lipgloss.Width(titleText)-lipgloss.Width(stamp.Text))
	body := render.Spans(inner, base,
		render.Span{Text: indent},
		render.Span{Text: disclosure, Style: m.styles.Muted},
		render.Span{Text: stateMark(r.Task.Status), Style: m.stateStyle(r.Task.Status)},
		render.Span{Text: " " + titleText, Style: title},
		render.Span{Text: strings.Repeat(" ", pad)},
		render.Span{Text: stamp.Text, Style: stamp.Style},
	)
	return m.tileFrame(width, base, edge, body)
}

// tileClaim draws the claimant beside the idle meter and its exact delay. When
// the edge cannot hold the claim mark, the row carries it instead.
func (m *Model) tileClaim(index, width, indentWidth int, base, edge lipgloss.Style) string {
	r := m.rows[index]
	inner := max(1, width-4)
	indent := strings.Repeat(" ", indentWidth)
	mark := ""
	if hasClaim(r.Task) && !tileMarkFits(width, lipgloss.Width(r.Task.Number.String())) {
		mark = "SELF-REPORTED "
	}
	block, blockWidth := m.tileMeter(r, m.railWidth, base)
	gap := 0
	if blockWidth > 0 {
		gap = 1
	}
	leftWidth := max(0, inner-blockWidth-gap)
	stale := ""
	if r.Task.StaleClaim(m.nowTime()) {
		stale = "STALE CLAIM \u00b7 "
	}
	text := claimIdentity(r.Task)
	if available := leftWidth - len(indent) - len(mark) - len(stale); available < 3 {
		text = ""
		if leftWidth-len(indent)-len(mark) < len(stale)+3 {
			stale = ""
		}
	} else {
		text = ansi.Truncate(text, available, "...")
	}
	left := render.Spans(leftWidth, base,
		render.Span{Text: indent},
		render.Span{Text: mark, Style: m.styles.TileMuted},
		render.Span{Text: stale, Style: m.styles.Held},
		render.Span{Text: text, Style: m.styles.TileMuted},
	)
	return m.tileFrame(width, base, edge, left+base.Render(strings.Repeat(" ", gap))+block)
}

// tileMeter draws the claim window on the shared idle rail and returns the
// block's exact width. Claims outside the rail window keep it empty.
func (m *Model) tileMeter(r Row, cells int, base lipgloss.Style) (string, int) {
	if cells <= 0 {
		return "", 0
	}
	block := m.railBar(r, cells)
	width := cells
	if idle, ok := m.idleSpans()[r.Task.ID]; ok {
		delay := render.FormatSpan(idle.End.Sub(idle.Start))
		block += base.Render(" ") + m.styles.TileMuted.Inherit(base).Render(delay)
		width += 1 + lipgloss.Width(delay)
	}
	return block, width
}

// tileFolio draws the record's other facts — acceptance progress, partial
// delivery, release, and scope breadth — with last movement right-aligned so
// recency survives truncation.
func (m *Model) tileFolio(index, width, indentWidth int, base, edge lipgloss.Style) string {
	t := m.rows[index].Task
	inner := max(1, width-4)
	moved := ""
	if !t.UpdatedAt.IsZero() {
		moved = "MOVED " + render.FormatSpan(max(0, m.nowTime().Sub(t.UpdatedAt)))
	}
	rightWidth := lipgloss.Width(moved)
	gap := 0
	if moved != "" {
		gap = 1
	}
	leftRoom := max(0, inner-rightWidth-gap)
	indentWidth = min(indentWidth, leftRoom)
	remaining := leftRoom - indentWidth
	spans := []render.Span{{Text: strings.Repeat(" ", indentWidth)}}
	add := func(text string, style lipgloss.Style) {
		if remaining <= 0 {
			return
		}
		if len(spans) > 1 {
			text = "\u00b7" + text
		}
		if lipgloss.Width(text) > remaining {
			return
		}
		spans = append(spans, render.Span{Text: text, Style: style})
		remaining -= lipgloss.Width(text)
	}
	if t.CompletionRatio != nil {
		add(fmt.Sprintf("PARTIAL %.0f%%", *t.CompletionRatio*100), m.styles.Accent)
	}
	if n := len(t.AcceptanceCriteria); n > 0 {
		satisfied := 0
		for _, criterion := range t.AcceptanceCriteria {
			if criterion.Satisfied {
				satisfied++
			}
		}
		add(fmt.Sprintf("ACCEPT %d/%d", satisfied, n), m.styles.TileMuted)
	}
	if t.ReleaseNumber != nil {
		add(t.ReleaseNumber.String(), m.styles.TileMuted)
	}
	if scopes := len(t.PathScopes); scopes > 0 {
		label := "SCOPES"
		if scopes == 1 {
			label = "SCOPE"
		}
		add(fmt.Sprintf("%d %s", scopes, label), m.styles.TileMuted)
	}
	left := render.Spans(leftRoom, base, spans...)
	row := left
	if moved != "" {
		row += base.Render(strings.Repeat(" ", gap)) + m.styles.TileMuted.Inherit(base).Render(moved)
	}
	return m.tileFrame(width, base, edge, row)
}

// tileBottom closes the tile frame.
func (m *Model) tileBottom(width int, base, edge lipgloss.Style) string {
	return render.Spans(width, base, render.Span{
		Text:  "\u2570" + strings.Repeat("\u2500", max(0, width-2)) + "\u256f",
		Style: edge,
	})
}

// tileFrame joins one content row between the tile's side edges.
func (m *Model) tileFrame(width int, base, edge lipgloss.Style, body string) string {
	frame := edge.Inherit(base)
	return frame.Render("\u2502") + base.Render(" ") + body + base.Render(" ") + frame.Render("\u2502")
}

// hasClaim reports whether a task carries self-reported claim metadata.
func hasClaim(t task.Task) bool {
	return t.HasClaim()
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
	if meta := render.JoinNonEmpty(" \u00b7 ", render.DerefString(t.ClaimedByHarness), render.DerefString(t.ClaimedByModel)); meta != "" {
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

// stateStyle colours a state mark; the glyph carries the state without it.
func (m *Model) stateStyle(status task.Status) lipgloss.Style {
	switch status {
	case task.StatusBlocked, task.StatusAwaitingReview:
		return m.styles.Held
	case task.StatusInProgress:
		return m.styles.Motion
	}
	return lipgloss.NewStyle()
}

// railBar places one claim window on the shared meter scale. Bars are glyphs in
// every mode, so the strip survives copy, grep, and terminals without the inset
// ground.
func (m *Model) railBar(r Row, cells int) string {
	idle, ok := m.idleSpans()[r.Task.ID]
	if !ok {
		return m.styles.Track.Render(strings.Repeat(" ", cells))
	}
	span := m.railSpan()
	width := int(int64(cells) * int64(idle.End.Sub(idle.Start)) / int64(span))
	width = clamp(width, 2, cells)

	style := m.styles.BarMotion
	if idle.Status == task.StatusBlocked || idle.Status == task.StatusAwaitingReview {
		style = m.styles.BarHeld
	}
	return style.Render(strings.Repeat("\u2501", width)) +
		m.styles.Track.Render(strings.Repeat(" ", cells-width))
}

// idleSpans returns the time each open claim has waited without movement. Done
// and cancelled records have nothing to watch, so they carry no bar.
func (m *Model) idleSpans() map[core.TaskID]Idle {
	now := m.nowTime()
	spans := make(map[core.TaskID]Idle, len(m.tasks))
	for _, t := range m.tasks {
		switch t.Status {
		case task.StatusInProgress, task.StatusAwaitingReview, task.StatusBlocked:
		default:
			continue
		}
		last := t.UpdatedAt
		if t.ClaimedAt != nil && last.Before(*t.ClaimedAt) {
			last = *t.ClaimedAt
		}
		if last.IsZero() {
			last = now
		}
		if now.Before(last) {
			last = now
		}
		spans[t.ID] = Idle{Start: last, End: now, Status: t.Status}
	}
	return spans
}

// railSpan returns the longest delay the rail normalises against.
func (m *Model) railSpan() time.Duration {
	span := time.Duration(0)
	for _, idle := range m.idleSpans() {
		if idle.End.Sub(idle.Start) > span {
			span = idle.End.Sub(idle.Start)
		}
	}
	if span < railFloor {
		span = railFloor
	}
	return span
}

func (m *Model) nowTime() time.Time {
	if m.now == nil {
		return time.Now()
	}
	return m.now()
}
