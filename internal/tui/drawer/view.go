package drawer

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/tui/render"
)

// Content is the card content: the load banner, the record list above a
// hairline, and the selected record's detail below it, padded to exactly rows
// lines.
func (m *Model) Content() []string {
	return m.lines(m.width, m.rows)
}

func (m *Model) lines(width, rows int) []string {
	if rows <= 0 {
		return nil
	}
	lines := make([]string, 0, rows)
	lines = append(lines, m.banner(width)...)

	list := m.listLines(width)
	if len(list) == 0 {
		if m.loading || m.err != nil {
			return m.padLines(lines, rows)
		}
		return m.padLines(append(lines, m.emptyLines()...), rows)
	}

	start, listRows := m.window()
	for i := start; i < len(list) && i < start+listRows; i++ {
		lines = append(lines, list[i])
	}
	lines = append(lines, m.styles.Rule.Render(strings.Repeat("\u2500", max(1, width))))

	detail := m.detailLines(width)
	detailRows := m.detailRows()
	detailStart := clamp(m.detail, 0, max(0, len(detail)-detailRows))
	for i := detailStart; i < len(detail) && i-detailStart < detailRows; i++ {
		lines = append(lines, detail[i])
	}
	return m.padLines(lines, rows)
}

// Marker is the content row carrying the selected record's tab, or -1.
func (m *Model) Marker() int {
	if !m.focus || m.kind == KindNone || m.Len() == 0 {
		return -1
	}
	start, rows := m.window()
	if m.index < start || m.index >= start+rows {
		return -1
	}
	return len(m.banner(m.width)) + m.index - start
}

// Title is the name set into the card's top edge.
func (m *Model) Title() string {
	switch m.kind {
	case KindDecisions:
		return "DECISIONS"
	case KindQuestions:
		return "QUESTIONS"
	case KindAttachments:
		return "ATTACHMENTS"
	default:
		return "RECORD"
	}
}

// listRows is the number of list lines the card shows above the detail half of
// the same card.
func (m *Model) listRows() int {
	height := max(1, m.rows)
	return max(1, height-max(1, height/2)-1)
}

// detailRows is the height of the selected record's detail half.
func (m *Model) detailRows() int {
	return max(1, max(1, m.rows)/2)
}

// banner is the load or failure state above the record list.
func (m *Model) banner(width int) []string {
	var lines []string
	if m.loading && !m.loaded {
		lines = append(lines, m.styles.Muted.Render("loading..."))
	}
	if m.err != nil {
		for _, line := range render.Wrap("! "+m.err.Error(), max(1, width)) {
			lines = append(lines, m.styles.Held.Render(line))
		}
	}
	return lines
}

// window resolves the visible slice of the record list.
func (m *Model) window() (start, rows int) {
	rows = max(1, m.listRows()-len(m.banner(m.width)))
	start = clamp(m.offset, 0, max(0, m.Len()-rows))
	return start, rows
}

func (m *Model) padLines(lines []string, height int) []string {
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines[:min(len(lines), height)]
}

func (m *Model) listLines(width int) []string {
	switch m.kind {
	case KindDecisions:
		lines := make([]string, 0, len(m.decisions))
		idWidth := render.DecisionIDWidth(m.decisions)
		for i, d := range m.decisions {
			spans := []render.Span{
				{Text: fmt.Sprintf("%-*s  ", idWidth, d.Number.String()), Style: m.styles.Muted},
				render.DecisionChip(m.styles, d.Status),
				{Text: "  " + d.Title},
			}
			lines = append(lines, m.row(width, i == m.index, spans...))
		}
		return lines
	case KindQuestions:
		lines := make([]string, 0, len(m.questions))
		idWidth := render.QuestionIDWidth(m.questions)
		for i, q := range m.questions {
			spans := []render.Span{
				{Text: fmt.Sprintf("%-*s  ", idWidth, q.Number.String()), Style: m.styles.Muted},
				render.PriorityChip(m.styles, q.Priority),
				{Text: "  " + q.Question},
			}
			lines = append(lines, m.row(width, i == m.index, spans...))
		}
		return lines
	case KindAttachments:
		lines := make([]string, 0, len(m.attachments))
		for i, item := range m.attachments {
			spans := []render.Span{
				render.AttachmentChip(m.styles, item.MediaType),
				{Text: "  " + item.ID.String(), Style: m.styles.Muted},
				{Text: "  " + item.Filename},
			}
			lines = append(lines, m.row(width, i == m.index, spans...))
		}
		return lines
	default:
		return nil
	}
}

// emptyLines teaches the surface when a list holds nothing yet.
func (m *Model) emptyLines() []string {
	if m.kind != KindAttachments {
		return []string{m.styles.Muted.Render("No records yet.")}
	}
	if !m.attachmentTask.Valid() {
		return []string{m.styles.Muted.Render("No files attached.")}
	}
	lines := []string{
		m.styles.Ink.Render("No files attached to " + m.attachmentTask.String() + "."),
		"",
	}
	for _, line := range render.Wrap(
		"dyad attachment add "+m.attachmentTask.String()+" PATH",
		m.width,
	) {
		lines = append(lines, m.styles.Muted.Render(line))
	}
	return lines
}

// row is one record line: the selected record carries the fill in the focused
// card and an underline in the unfocused one.
func (m *Model) row(width int, selected bool, spans ...render.Span) string {
	base := lipgloss.NewStyle()
	if selected {
		base = m.styles.UnfocusedRow
		if m.focus {
			base = m.styles.SelectedRow
		}
	}
	return render.Spans(width, base, spans...)
}

func (m *Model) detailLines(width int) []string {
	switch m.kind {
	case KindDecisions:
		if m.index < 0 || m.index >= len(m.decisions) {
			return nil
		}
		return m.decisionDetail(m.decisions[m.index], width)
	case KindQuestions:
		if m.index < 0 || m.index >= len(m.questions) {
			return nil
		}
		return m.questionDetail(m.questions[m.index], width)
	case KindAttachments:
		if m.index < 0 || m.index >= len(m.attachments) {
			return nil
		}
		return m.attachmentDetail(m.attachments[m.index], width)
	default:
		return nil
	}
}

func (m *Model) decisionDetail(d decision.Decision, width int) []string {
	lines := []string{m.styles.Ink.Render(d.Number.String() + "  " + d.Title), ""}
	lines = append(lines, m.detailText("STATUS", d.Status.String(), width)...)
	lines = append(lines, m.detailText("CONTEXT", d.Context, width)...)
	lines = append(lines, m.detailText("DECISION", d.Decision, width)...)
	lines = append(lines, m.detailList("OPTIONS", d.OptionsConsidered, width)...)
	lines = append(lines, m.detailText("CONSEQS", d.Consequences, width)...)
	lines = append(lines, m.detailText("SCOPES", strings.Join(d.PathScopes, "  "), width)...)
	return lines
}

func (m *Model) questionDetail(q question.Question, width int) []string {
	lines := []string{m.styles.Ink.Render(q.Number.String() + "  " + q.Question), ""}
	lines = append(lines, m.detailText("PRIORITY", q.Priority.String(), width)...)
	lines = append(lines, m.detailText("STATUS", q.Status.String(), width)...)
	if q.TaskID != nil {
		lines = append(lines, m.detailText("TASK", q.TaskID.String(), width)...)
	}
	lines = append(lines, m.detailText("CONTEXT", q.Context, width)...)
	lines = append(lines, m.detailText("SCOPES", strings.Join(q.PathScopes, "  "), width)...)
	return lines
}

func (m *Model) attachmentDetail(a attachment.Attachment, width int) []string {
	lines := []string{m.styles.Ink.Render(a.ID.String() + "  " + a.Filename), ""}
	lines = append(lines, m.detailText("TYPE", a.MediaType, width)...)
	lines = append(lines, m.detailText("SIZE", render.FormatBytes(a.Size), width)...)
	lines = append(lines, m.detailText("CAPTION", a.Caption, width)...)
	lines = append(lines, m.detailText("URI", a.URI(), width)...)
	lines = append(lines, m.detailText("PATH", a.Path, width)...)
	return lines
}

// detailStamp renders a labelled chip in the detail half.
func (m *Model) detailStamp(label string, chip render.Span) string {
	return m.styles.Muted.Render(fmt.Sprintf("%-*s", render.LabelWidth, label)) + "  " + chip.Render()
}

// detailStampValue renders a labelled chip followed by a muted value.
func (m *Model) detailStampValue(label string, chip render.Span, value string) string {
	line := m.detailStamp(label, chip)
	if strings.TrimSpace(value) == "" {
		return line
	}
	return line + "  " + m.styles.Muted.Render(value)
}

// detailText wraps a labelled value into the drawer's label column.
func (m *Model) detailText(label, value string, width int) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	valueWidth := max(1, width-render.LabelWidth-2)
	wrapped := render.Wrap(value, valueWidth)
	lines := make([]string, 0, len(wrapped))
	for i, line := range wrapped {
		if i == 0 {
			lines = append(lines, m.styles.Muted.Render(fmt.Sprintf("%-*s", render.LabelWidth, label))+"  "+line)
			continue
		}
		lines = append(lines, strings.Repeat(" ", render.LabelWidth+2)+line)
	}
	return lines
}

func (m *Model) detailList(label string, values []string, width int) []string {
	if len(values) == 0 {
		return nil
	}
	lines := []string{m.styles.Muted.Render(label)}
	indent := "  "
	valueWidth := max(1, width-lipgloss.Width(indent))
	for _, value := range values {
		for _, line := range render.Wrap(value, valueWidth) {
			lines = append(lines, indent+line)
		}
	}
	return lines
}
