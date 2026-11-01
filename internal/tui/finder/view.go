package finder

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/albetnov/dyad/internal/search"
	"github.com/albetnov/dyad/internal/tui/render"
)

// Content is the card content: the query strip, the ranked list, a hairline,
// and the selected result's detail, padded to exactly the card's text area.
func (m *Model) Content() []string {
	return m.lines(m.width, m.rows)
}

func (m *Model) lines(width, rows int) []string {
	if rows <= 0 {
		return nil
	}
	lines := []string{m.queryLine(width)}

	switch {
	case m.err != nil:
		lines = append(lines, "")
		for _, line := range render.Wrap("! "+m.err.Error(), width) {
			lines = append(lines, m.styles.Held.Render(line))
		}
		lines = append(lines, "", m.styles.Muted.Render("esc closes"))
	case m.loading:
		lines = append(lines, "", m.styles.Muted.Render("searching..."))
	case len(m.results) == 0:
		lines = append(lines, m.emptyLines(width)...)
	default:
		start, listRows := m.window()
		for i := start; i < len(m.results) && i < start+listRows; i++ {
			lines = append(lines, m.row(width, i == m.index, m.results[i]))
		}
		lines = append(lines, m.styles.Rule.Render(strings.Repeat("\u2500", max(1, width))))

		detail := m.detailLines(width)
		detailRows := m.detailRows()
		detailStart := clamp(m.detail, 0, max(0, len(detail)-detailRows))
		for i := detailStart; i < len(detail) && i-detailStart < detailRows; i++ {
			lines = append(lines, detail[i])
		}
	}

	for len(lines) < rows {
		lines = append(lines, "")
	}
	return lines[:min(len(lines), rows)]
}

// Marker is the content row carrying the selected result's tab, or -1.
func (m *Model) Marker() int {
	if !m.focus || len(m.results) == 0 {
		return -1
	}
	start, rows := m.window()
	if m.index < start || m.index >= start+rows {
		return -1
	}
	return 1 + m.index - start
}

// Title is the name set into the card's top edge.
func (m *Model) Title() string {
	return "FIND"
}

// RightLabel is the result count, or the live state while it settles.
func (m *Model) RightLabel() string {
	switch {
	case m.err != nil:
		return "!"
	case m.loading:
		return "searching"
	case m.query == "":
		return "all projects"
	case len(m.results) == 1:
		return "1 result"
	default:
		return fmt.Sprintf("%d results", len(m.results))
	}
}

func (m *Model) queryLine(width int) string {
	spans := []render.Span{{Text: "> ", Style: m.styles.Accent}}
	spans = append(spans, render.InputSpans(m.styles, m.query, len([]rune(m.query)), max(1, width-2), true)...)
	return render.Spans(width, m.styles.Inset, spans...)
}

func (m *Model) emptyLines(width int) []string {
	if m.query != "" {
		lines := make([]string, 0, 5)
		for _, line := range render.Wrap("No matches for \""+m.query+"\".", width) {
			lines = append(lines, m.styles.Ink.Render(line))
		}
		lines = append(lines, "")
		for _, line := range render.Wrap("try fewer words, another ID, or esc to close", width) {
			lines = append(lines, m.styles.Muted.Render(line))
		}
		return lines
	}
	lines := []string{
		m.styles.Ink.Render("Search every registered project."),
	}
	for _, line := range render.Wrap("Tasks, decisions, questions, and attachments all come back here.", width) {
		lines = append(lines, m.styles.Muted.Render(line))
	}
	lines = append(lines, "", m.styles.Muted.Render("type a word or an ID"))
	return lines
}

// row is one result line: the selected result carries the fill in the focused
// card and an underline in the unfocused one.
func (m *Model) row(width int, selected bool, result search.Result) string {
	base := lipgloss.NewStyle()
	if selected {
		base = m.styles.UnfocusedRow
		if m.focus {
			base = m.styles.SelectedRow
		}
	}
	return render.Spans(width, base,
		render.SearchChip(m.styles, result.Kind),
		render.Span{Text: "  " + projectLabel(result), Style: m.styles.Muted},
		render.Span{Text: "  " + result.ID, Style: m.styles.Muted},
		render.Span{Text: "  " + result.Title},
	)
}

func kindLabel(kind search.Kind) string {
	switch kind {
	case search.KindTask:
		return "TASK"
	case search.KindDecision:
		return "ADR"
	case search.KindQuestion:
		return "ASK"
	case search.KindAttachment:
		return "FILE"
	default:
		return strings.ToUpper(string(kind))
	}
}

func projectLabel(result search.Result) string {
	name := strings.TrimSpace(result.ProjectName)
	if name == "" {
		return result.ProjectID.String()
	}
	return name
}

func (m *Model) detailLines(width int) []string {
	result, ok := m.Selected()
	if !ok {
		return nil
	}

	lines := []string{}
	if m.notice != "" {
		for _, line := range render.Wrap(m.notice, width) {
			lines = append(lines, m.styles.Muted.Render(line))
		}
		lines = append(lines, "")
	}
	lines = append(lines,
		render.MastheadRow(m.styles, "PROJECT", projectLabel(result)+"  "+result.ProjectID.String()),
	)
	lines = append(lines, m.detailText("MATCH", result.Snippet, width)...)
	lines = append(lines, m.detailText("TITLE", result.Title, width)...)
	lines = append(lines, render.MastheadRow(m.styles, "KIND", kindLabel(result.Kind)))
	return lines
}

// detailText wraps a labelled value into the card's label column.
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
