package tui

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
)

// drawerKind identifies the record list occupying the inspector.
type drawerKind int

const (
	drawerNone drawerKind = iota
	drawerDecisions
	drawerQuestions
)

// recordsMsg carries the project's records for the drawers.
type recordsMsg struct {
	decisions []decision.Decision
	questions []question.Question
	err       error
}

// openDrawer toggles a record drawer and asks the catalog for a fresh list.
func (m *Model) openDrawer(kind drawerKind) tea.Cmd {
	if m.drawer == kind {
		m.closeDrawer()
		m.focus = FocusTree
		m.relayout()
		return nil
	}
	m.drawer = kind
	m.drawerIndex = 0
	m.drawerOffset = 0
	m.drawerDetail = 0
	m.recordsErr = nil
	m.focus = FocusInspector
	m.searchEditing = false
	m.actionErr = ""
	m.relayout()
	if m.catalog == nil {
		m.recordsErr = errors.New("record drawers are unavailable")
		return nil
	}
	m.recordsLoading = true
	return m.recordsCmd()
}

func (m *Model) closeDrawer() {
	m.drawer = drawerNone
	m.drawerIndex = 0
	m.drawerOffset = 0
	m.drawerDetail = 0
	m.recordsErr = nil
	m.recordsLoading = false
}

func (m Model) recordsCmd() tea.Cmd {
	catalog, ctx := m.catalog, m.ctx
	if catalog == nil {
		return nil
	}
	return func() tea.Msg {
		decisions, err := catalog.Decisions(ctx)
		if err != nil {
			return recordsMsg{err: err}
		}
		questions, err := catalog.Questions(ctx)
		return recordsMsg{decisions: decisions, questions: questions, err: err}
	}
}

func (m *Model) applyRecords(msg recordsMsg) {
	m.recordsLoading = false
	if msg.err != nil {
		m.recordsErr = msg.err
		return
	}
	m.recordsErr = nil
	m.recordsLoaded = true
	m.decisions = msg.decisions
	m.questions = msg.questions
	m.drawerDetail = 0
	slices.SortFunc(m.decisions, func(a, b decision.Decision) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(m.questions, func(a, b question.Question) int { return cmp.Compare(a.ID, b.ID) })
	m.drawerIndex = clamp(m.drawerIndex, 0, max(0, m.drawerLen()-1))
	m.ensureDrawerVisible()
	m.clampScopePicker()
}

func (m Model) drawerLen() int {
	switch m.drawer {
	case drawerDecisions:
		return len(m.decisions)
	case drawerQuestions:
		return len(m.questions)
	default:
		return 0
	}
}

// drawerListRows is the number of list lines the card can show above the
// detail half of the same card.
func (m Model) drawerListRows() int {
	height := max(1, m.paneRows)
	return max(1, height-max(1, height/2)-1)
}

// drawerDetailRows is the height of the selected record's detail half.
func (m Model) drawerDetailRows() int {
	return max(1, max(1, m.paneRows)/2)
}

// drawerBanner is the load or failure state above the record list.
func (m Model) drawerBanner(width int) []string {
	var lines []string
	if m.recordsLoading && !m.recordsLoaded {
		lines = append(lines, m.styles.Muted.Render("loading..."))
	}
	if m.recordsErr != nil {
		for _, line := range wrapText("! "+m.recordsErr.Error(), max(1, width)) {
			lines = append(lines, m.styles.Held.Render(line))
		}
	}
	return lines
}

// drawerWindow resolves the visible slice of the record list.
func (m Model) drawerWindow() (start, rows int) {
	rows = max(1, m.drawerListRows()-len(m.drawerBanner(m.inspectorContentWidth())))
	start = clamp(m.drawerOffset, 0, max(0, m.drawerLen()-rows))
	return start, rows
}

func (m *Model) moveDrawer(delta int) {
	m.moveDrawerTo(m.drawerIndex + delta)
}

func (m *Model) moveDrawerTo(index int) {
	length := m.drawerLen()
	if length == 0 {
		m.drawerIndex = 0
		m.drawerOffset = 0
		return
	}
	next := clamp(index, 0, length-1)
	if next != m.drawerIndex {
		m.drawerDetail = 0
	}
	m.drawerIndex = next
	m.ensureDrawerVisible()
}

// scrollDrawerDetail moves the detail half independently of the record list.
func (m *Model) scrollDrawerDetail(delta int) {
	height := m.drawerDetailRows()
	content := len(m.drawerDetailLines(m.inspectorContentWidth()))
	maximum := max(0, content-height)
	m.drawerDetail = clamp(m.drawerDetail+delta, 0, maximum)
}

func (m *Model) ensureDrawerVisible() {
	_, rows := m.drawerWindow()
	if m.drawerIndex < m.drawerOffset {
		m.drawerOffset = m.drawerIndex
	}
	if m.drawerIndex >= m.drawerOffset+rows {
		m.drawerOffset = m.drawerIndex - rows + 1
	}
	m.drawerOffset = clamp(m.drawerOffset, 0, max(0, m.drawerLen()-rows))
}

// drawerMarker is the content row carrying the selected record's tab, or -1.
func (m Model) drawerMarker() int {
	if m.focus != FocusInspector || m.drawer == drawerNone || m.drawerLen() == 0 {
		return -1
	}
	start, rows := m.drawerWindow()
	if m.drawerIndex < start || m.drawerIndex >= start+rows {
		return -1
	}
	return len(m.drawerBanner(m.inspectorContentWidth())) + m.drawerIndex - start
}

// drawerLines renders the record list above a hairline and the selected
// record's detail below it, as card content.
func (m Model) drawerLines(width, rows int) []string {
	if rows <= 0 {
		return nil
	}
	lines := make([]string, 0, rows)
	lines = append(lines, m.drawerBanner(width)...)

	list := m.drawerListLines(width)
	if len(list) == 0 {
		if m.recordsLoading || m.recordsErr != nil {
			return m.padLines(lines, rows)
		}
		return m.padLines(append(lines, m.styles.Muted.Render("No records yet.")), rows)
	}

	start, listRows := m.drawerWindow()
	for i := start; i < len(list) && i < start+listRows; i++ {
		lines = append(lines, list[i])
	}
	lines = append(lines, m.styles.Rule.Render(strings.Repeat("\u2500", max(1, width))))

	detail := m.drawerDetailLines(width)
	detailRows := m.drawerDetailRows()
	detailStart := clamp(m.drawerDetail, 0, max(0, len(detail)-detailRows))
	for i := detailStart; i < len(detail) && i-detailStart < detailRows; i++ {
		lines = append(lines, detail[i])
	}
	return m.padLines(lines, rows)
}

func (m Model) padLines(lines []string, height int) []string {
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines[:min(len(lines), height)]
}

func (m Model) drawerListLines(width int) []string {
	switch m.drawer {
	case drawerDecisions:
		lines := make([]string, 0, len(m.decisions))
		idWidth := decisionIDWidth(m.decisions)
		for i, d := range m.decisions {
			spans := []span{
				{text: fmt.Sprintf("%-*s  ", idWidth, d.ID.String()), style: m.styles.Muted},
				m.decisionChip(d.Status),
				{text: "  " + d.Title},
			}
			lines = append(lines, m.drawerRow(width, i == m.drawerIndex, spans...))
		}
		return lines
	case drawerQuestions:
		lines := make([]string, 0, len(m.questions))
		idWidth := questionIDWidth(m.questions)
		for i, q := range m.questions {
			spans := []span{
				{text: fmt.Sprintf("%-*s  ", idWidth, q.ID.String()), style: m.styles.Muted},
				m.priorityChip(q.Priority),
				{text: "  " + q.Question},
			}
			lines = append(lines, m.drawerRow(width, i == m.drawerIndex, spans...))
		}
		return lines
	default:
		return nil
	}
}

// drawerRow is one record line: the selected record carries the fill in the
// focused card and an underline in the unfocused one.
func (m Model) drawerRow(width int, selected bool, spans ...span) string {
	base := lipgloss.NewStyle()
	if selected {
		base = m.styles.UnfocusedRow
		if m.focus == FocusInspector {
			base = m.styles.SelectedRow
		}
	}
	return renderSpans(width, base, spans...)
}

func (m Model) drawerDetailLines(width int) []string {
	switch m.drawer {
	case drawerDecisions:
		if m.drawerIndex < 0 || m.drawerIndex >= len(m.decisions) {
			return nil
		}
		return m.decisionDetailLines(m.decisions[m.drawerIndex], width)
	case drawerQuestions:
		if m.drawerIndex < 0 || m.drawerIndex >= len(m.questions) {
			return nil
		}
		return m.questionDetailLines(m.questions[m.drawerIndex], width)
	default:
		return nil
	}
}

func (m Model) decisionDetailLines(d decision.Decision, width int) []string {
	lines := []string{m.styles.Ink.Render(d.ID.String() + "  " + d.Title), ""}
	lines = append(lines, m.detailText("STATUS", d.Status.String(), width)...)
	lines = append(lines, m.detailText("CONTEXT", d.Context, width)...)
	lines = append(lines, m.detailText("DECISION", d.Decision, width)...)
	lines = append(lines, m.detailList("OPTIONS", d.OptionsConsidered, width)...)
	lines = append(lines, m.detailText("CONSEQS", d.Consequences, width)...)
	lines = append(lines, m.detailText("SCOPES", strings.Join(d.PathScopes, "  "), width)...)
	return lines
}

func (m Model) questionDetailLines(q question.Question, width int) []string {
	lines := []string{m.styles.Ink.Render(q.ID.String() + "  " + q.Question), ""}
	lines = append(lines, m.detailText("PRIORITY", q.Priority.String(), width)...)
	lines = append(lines, m.detailText("STATUS", q.Status.String(), width)...)
	if q.TaskID != nil {
		lines = append(lines, m.detailText("TASK", q.TaskID.String(), width)...)
	}
	lines = append(lines, m.detailText("CONTEXT", q.Context, width)...)
	lines = append(lines, m.detailText("SCOPES", strings.Join(q.PathScopes, "  "), width)...)
	return lines
}

// detailText wraps a labelled value into the drawer's label column.
func (m Model) detailText(label, value string, width int) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	valueWidth := max(1, width-labelWidth-2)
	wrapped := wrapText(value, valueWidth)
	lines := make([]string, 0, len(wrapped))
	for i, line := range wrapped {
		if i == 0 {
			lines = append(lines, m.styles.Muted.Render(fmt.Sprintf("%-*s", labelWidth, label))+"  "+line)
			continue
		}
		lines = append(lines, strings.Repeat(" ", labelWidth+2)+line)
	}
	return lines
}

func (m Model) detailList(label string, values []string, width int) []string {
	if len(values) == 0 {
		return nil
	}
	lines := []string{m.styles.Muted.Render(label)}
	indent := "  "
	valueWidth := max(1, width-lipgloss.Width(indent))
	for _, value := range values {
		for _, line := range wrapText(value, valueWidth) {
			lines = append(lines, indent+line)
		}
	}
	return lines
}

// wrapText breaks text into lines no wider than width. Paragraph breaks in the
// source become blank lines.
func wrapText(text string, width int) []string {
	width = max(1, width)
	var out []string
	for _, paragraph := range strings.Split(text, "\n") {
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range words {
			if lipgloss.Width(word) > width {
				word = ansi.Truncate(word, width, "")
			}
			switch {
			case line == "":
				line = word
			case lipgloss.Width(line)+1+lipgloss.Width(word) <= width:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		out = append(out, line)
	}
	for len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}
