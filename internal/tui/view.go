package tui

import (
	"fmt"
	"strconv"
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

// render assembles a full frame of exactly m.height lines.
func (m Model) render() string {
	if m.width == 0 {
		return "loading..."
	}
	if m.tooSmall() {
		return frame(m.tooSmallLines(), m.width, m.height)
	}
	lines := []string{m.band(), m.ruleLine()}
	lines = append(lines, m.bodyLines()...)
	lines = append(lines, m.ruleLine(), m.footer())
	return frame(lines, m.width, m.height)
}

// frame truncates, pads, and joins lines into exactly height rows of width
// cells.
func frame(lines []string, width, height int) string {
	out := make([]string, 0, height)
	for i := range min(height, len(lines)) {
		out = append(out, ansi.Truncate(lines[i], width, "..."))
	}
	for len(out) < height {
		out = append(out, "")
	}
	return strings.Join(out, "\n")
}

func (m Model) tooSmallLines() []string {
	return []string{
		fmt.Sprintf("terminal too small: need %dx%d", minWidth, minHeight),
		fmt.Sprintf("current: %dx%d", m.width, m.height),
		"",
		"resize the window, or press q to quit",
	}
}

// ruleLine is a hairline that owns the width of the frame.
func (m Model) ruleLine() string {
	return m.styles.Rule.Render(strings.Repeat("─", m.width))
}

// band is the signal-board header: identity on the left, live state on the
// right, and a fixed dark slab whatever the terminal ground. Trailing state
// segments drop before the band loses its gap.
func (m Model) band() string {
	left := m.styles.Band.Render("Dyad")
	if m.project.ID.Valid() {
		left += m.styles.BandMuted.Render("  " + m.project.Name)
	}

	segments := m.bandSegments()
	for {
		right := strings.Join(segments, m.styles.BandMuted.Render("  \u00b7  "))
		padding := m.width - lipgloss.Width(left) - lipgloss.Width(right)
		if len(segments) == 0 || padding >= 2 {
			if right == "" || padding < 2 {
				truncated := ansi.Truncate(left, m.width, "...")
				return m.fillBand(truncated, m.width-lipgloss.Width(truncated))
			}
			return left + m.styles.Band.Render(strings.Repeat(" ", padding)) + right
		}
		segments = segments[:len(segments)-1]
	}
}

// bandSegments lists the band's right-hand state, most important first.
func (m Model) bandSegments() []string {
	switch {
	case m.loadErr != nil:
		return []string{m.styles.BandDelay.Render("! " + m.loadErr.Error())}
	case !m.loaded:
		return []string{m.styles.BandMuted.Render("loading")}
	case m.refreshing:
		if m.options.Motion && m.spinnerFrame >= 2 {
			return []string{m.styles.Band.Render(spinnerFrames[m.spinnerFrame%len(spinnerFrames)]) +
				m.styles.BandMuted.Render(" loading")}
		}
		return []string{m.styles.BandMuted.Render("loading")}
	}

	held := m.styles.Band.Render(strconv.Itoa(m.held()))
	if m.held() > 0 {
		held = m.styles.BandDelay.Render(strconv.Itoa(m.held()))
	}
	segments := []string{}
	if fresh := m.freshness(); fresh != "" {
		segments = append(segments, m.styles.BandMuted.Render(fresh))
	}
	segments = append(segments,
		m.styles.Band.Render(strconv.Itoa(m.inFlight()))+m.styles.BandMuted.Render(" in flight"),
		held+m.styles.BandMuted.Render(" held"),
	)
	if m.width >= narrowWidth {
		segments = append(segments, m.styles.BandMuted.Render(strconv.Itoa(len(m.tasks))+" records"))
	}
	if !m.options.Color {
		segments = append(segments, m.styles.BandMuted.Render("mono"))
	}
	return segments
}

// fillBand pads a rendered band segment to width with the band's own ground.
func (m Model) fillBand(rendered string, gap int) string {
	if gap <= 0 {
		return rendered
	}
	return rendered + m.styles.Band.Render(strings.Repeat(" ", gap))
}

func (m Model) bodyLines() []string {
	if m.narrow() {
		if m.focus == FocusTree {
			return m.treeLines(m.width, m.paneRows)
		}
		return m.inspectorLines(m.width, m.paneRows)
	}

	left := m.treeLines(m.treeWidth, m.paneRows)
	right := m.inspectorLines(m.inspectorWidth(), m.paneRows)
	lines := make([]string, 0, m.paneRows)
	for i := range m.paneRows {
		lines = append(lines, padRight(left[i], m.treeWidth)+"  "+right[i])
	}
	return lines
}

// treeLines renders the scale header and the visible task rows.
func (m Model) treeLines(width, height int) []string {
	lines := make([]string, 0, height)
	lines = append(lines, m.treeHeader(width))

	switch {
	case !m.loaded:
		lines = append(lines, "loading...")
	case m.loadErr != nil && len(m.rows) == 0:
		lines = append(lines,
			m.styles.Delay.Render("! "+m.loadErr.Error()),
			"",
			m.styles.Muted.Render("r retry"),
		)
	case len(m.rows) == 0:
		lines = append(lines,
			"No tasks in this project.",
			"",
			m.styles.Muted.Render(`Create one with: dyad task add "Title"`),
		)
	default:
		idWidth := m.idWidth()
		end := min(len(m.rows), m.treeOffset+m.treeRows())
		for i := m.treeOffset; i < end; i++ {
			lines = append(lines, m.treeRowLine(i, width, idWidth))
		}
	}
	for len(lines) < height {
		lines = append(lines, m.emptyTreeLine(width))
	}
	return lines[:min(len(lines), height)]
}

// emptyTreeLine keeps the rail's column rule continuous below the last row.
func (m Model) emptyTreeLine(width int) string {
	rail := m.railWidth()
	if rail == 0 {
		return ""
	}
	textWidth := width - rail - 2
	return strings.Repeat(" ", textWidth) + " " + m.styles.Rule.Render("\u2502") + strings.Repeat(" ", rail)
}

// treeHeader carries the pane label and the claim rail's scale.
func (m Model) treeHeader(width int) string {
	rail := m.railWidth()
	line := m.styles.Muted.Render("TASKS")
	if rail == 0 {
		return line
	}

	span := m.railSpan()
	scale := "0"
	if label := formatSpan(span); lipgloss.Width(scale)+lipgloss.Width(label)+1 <= rail {
		scale += strings.Repeat(" ", rail-lipgloss.Width(scale)-lipgloss.Width(label)) + label
	} else {
		scale = ansi.Truncate(label, rail, "")
	}
	hint := m.styles.Muted.Render("IDLE")
	textWidth := width - rail - 2
	labelWidth := lipgloss.Width("TASKS") + lipgloss.Width("IDLE")
	gap := textWidth - labelWidth
	if gap < 1 {
		hint = ""
		gap = max(0, textWidth-lipgloss.Width("TASKS"))
	}
	return line + strings.Repeat(" ", gap) + hint + " " + m.styles.Rule.Render("\u2502") +
		m.styles.Muted.Render(padLeft(scale, rail))
}

// treeRowLine draws one task: state mark, indent, ID, title, state word, or
// claim bar depending on the width.
func (m Model) treeRowLine(index, width, idWidth int) string {
	r := m.rows[index]
	rail := m.railWidth()
	textWidth := width
	if rail > 0 {
		textWidth = width - rail - 2
	}
	if m.narrow() {
		textWidth -= stateWidth + 2
	}

	base := strings.Repeat("  ", r.Depth) + m.stateMark(r.Task.Status) + " " +
		fmt.Sprintf("%-*s", idWidth, r.Task.ID.String()) + "  "
	line := base
	if titleWidth := textWidth - lipgloss.Width(base); titleWidth >= 4 {
		line += ansi.Truncate(r.Task.Title, titleWidth, "...")
	}
	text := padRight(strings.TrimRight(line, " "), textWidth)

	if index == m.selected {
		if m.focus == FocusTree {
			text = m.styles.Selected.Render(text)
		} else {
			text = m.styles.Unfocused.Render(text)
		}
	}

	switch {
	case m.narrow():
		word := padLeft(stateWord(r.Task.Status), stateWidth)
		if index == m.selected {
			return text + "  " + word
		}
		return text + "  " + m.styles.Muted.Render(word)
	case rail > 0:
		return text + " " + m.styles.Rule.Render("\u2502") + m.railBar(r, rail)
	default:
		return text
	}
}

// stateMark is the tree's one-cell state vocabulary.
func (m Model) stateMark(status task.Status) string {
	switch status {
	case task.StatusBlocked:
		return m.styles.Delay.Render("!")
	case task.StatusAwaitingReview:
		return m.styles.Delay.Render("?")
	case task.StatusInProgress:
		return m.styles.Signal.Render("\u00b7")
	default:
		return " "
	}
}

// stateWord is the narrow tree's right-aligned state, so no state hides
// behind the pane toggle.
func stateWord(status task.Status) string {
	switch status {
	case task.StatusUnassigned:
		return "open"
	case task.StatusInProgress:
		return "active"
	case task.StatusAwaitingReview:
		return "review"
	case task.StatusBlocked:
		return "blocked"
	case task.StatusDone:
		return "done"
	case task.StatusCancelled:
		return "cancelled"
	default:
		return ""
	}
}

// railBar places one claim window on the shared scale. Colors draw the bar in
// color mode; ASCII rules keep it in a monochrome terminal.
func (m Model) railBar(r row, cells int) string {
	idle, ok := m.idleSpans()[r.Task.ID]
	if !ok {
		return strings.Repeat(" ", cells)
	}
	span := m.railSpan()
	width := int(int64(cells) * int64(idle.end.Sub(idle.start)) / int64(span))
	width = clamp(width, 2, cells)

	bar := ""
	style := m.styles.BarMuted
	switch idle.status {
	case task.StatusInProgress:
		style = m.styles.BarSignal
	case task.StatusBlocked, task.StatusAwaitingReview:
		style = m.styles.BarDelay
	}
	bar += style.Render(strings.Repeat("\u2501", width))
	return bar + strings.Repeat(" ", cells-width)
}

// inspectorLines renders the pinned record heading above the scrollable
// movement card.
func (m Model) inspectorLines(width, height int) []string {
	if height <= 0 {
		return nil
	}
	lines := make([]string, 0, height)
	lines = append(lines, m.inspectorHeading())

	content := m.inspectorContent(width)
	for i := m.inspectorOffset; i < len(content) && len(lines) < height; i++ {
		lines = append(lines, ansi.Truncate(content[i], width, "..."))
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines
}

func (m Model) inspectorHeading() string {
	if !m.loaded {
		return ""
	}
	if m.selected < 0 || m.selected >= len(m.rows) {
		return m.styles.Muted.Render("No task selected.")
	}
	selected := m.rows[m.selected].Task
	return m.styles.Heading.Render(selected.ID.String()) + "  " + selected.Title
}

// inspectorContent returns the unpinned movement card, unscrolled.
func (m Model) inspectorContent(width int) []string {
	if !m.loaded {
		return []string{m.styles.Muted.Render("loading...")}
	}
	if m.selected < 0 || m.selected >= len(m.rows) {
		return nil
	}

	selected := m.rows[m.selected].Task
	lines := []string{}
	if m.detailErr != nil {
		lines = append(lines, m.styles.Delay.Render("! "+m.detailErr.Error()))
	}
	if m.detail.Task.ID != m.selectedID {
		return append(lines, m.styles.Muted.Render("loading..."))
	}

	lines = append(lines, m.mastheadRow("STATUS", selected.Status.String()))
	if selected.CompletionRatio != nil {
		value := fmt.Sprintf("%.0f%%", *selected.CompletionRatio*100)
		if selected.PartialReasonDecisionID != nil {
			value += " · reason " + selected.PartialReasonDecisionID.String()
		}
		lines = append(lines, m.mastheadRow("PARTIAL", value))
	}

	claimed := selected.ClaimedBy != nil
	if claimed {
		claim := *selected.ClaimedBy
		if meta := joinNonEmpty(" · ", derefString(selected.ClaimedByHarness), derefString(selected.ClaimedByModel)); meta != "" {
			claim += " · " + meta
		}
		lines = append(lines, m.mastheadRow("CLAIM", claim))
		lines = append(lines, strings.Repeat(" ", labelWidth+2)+m.styles.Muted.Render("[SELF-REPORTED]"))
	}
	lines = append(lines, m.mastheadRow("WINDOW", m.windowLine(selected)))

	if parent := m.detail.Parent; parent != nil {
		lines = append(lines, m.mastheadRow("PARENT", parent.ID.String()+"  "+parent.Title))
	}

	lines = append(lines, "", m.styles.Rule.Render(strings.Repeat("─", max(1, width))), "")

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
				priority = m.styles.Delay.Render(q.Priority.String())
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

// mastheadRow is one label-and-value line of the movement card.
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
	return "claimed " + claimed + " ago · moved " + moved + " ago"
}

func (m Model) footer() string {
	line, _ := m.footerLayout()
	if len(line) == 0 {
		return ""
	}
	rendered := m.footerRendered()
	return rendered + m.styles.Band.Render(strings.Repeat(" ", max(0, m.width-lipgloss.Width(rendered))))
}

// footerRendered draws the fitted hint line with keys on the band's ink and
// labels muted.
func (m Model) footerRendered() string {
	hints := m.fittedHints()
	var builder strings.Builder
	for i, h := range hints {
		if i > 0 {
			builder.WriteString(m.styles.BandMuted.Render(" | "))
		}
		builder.WriteString(m.styles.Band.Render(h.keys))
		builder.WriteString(m.styles.BandMuted.Render(" " + h.desc))
	}
	return builder.String()
}

// footerHints returns the hints for the current state. Hints are dropped from
// the end when the line does not fit, so the pane toggle stays visible at the
// narrow widths.
func (m Model) footerHints() []hint {
	if !m.loaded || (m.loadErr != nil && len(m.rows) == 0) {
		return []hint{
			{keys: "q", desc: "quit", action: actionQuit},
			{keys: "r", desc: "refresh", action: actionRefresh},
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
		{keys: "j/k", desc: "move"},
		{keys: "h/l", desc: "fold"},
		{keys: "enter", desc: "toggle"},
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
// actionable hints.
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
		offset  int
	)
	for i, h := range hints {
		if i > 0 {
			builder.WriteString(" | ")
			offset += 3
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

// formatSpan renders a rail scale in the shortest honest unit.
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
