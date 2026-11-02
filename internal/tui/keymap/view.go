package keymap

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/albetnov/dyad/internal/tui/render"
)

// Content is the overlay's content: the current leader level, or the full
// reference windowed to the card.
func (m *Model) Content(width, rows int) []string {
	m.width = max(1, width)
	m.rows = max(1, rows)
	var lines []string
	if m.full {
		lines = m.fullLines(m.width)
		m.scroll = clamp(m.scroll, 0, max(0, len(lines)-m.rows))
	} else {
		lines = m.menuLines(m.width)
		m.scroll = 0
	}
	start := min(m.scroll, len(lines))
	end := min(len(lines), start+m.rows)
	out := append([]string(nil), lines[start:end]...)
	for len(out) < m.rows {
		out = append(out, "")
	}
	return out
}

// DesiredRows is the number of content rows the current mode wants before the
// card clamps to the deck.
func (m *Model) DesiredRows(width int) int {
	if m.full {
		return len(m.fullLines(max(1, width)))
	}
	return len(m.Items())
}

// menuLines draws one level of the leader index.
func (m *Model) menuLines(width int) []string {
	items := m.Items()
	lines := make([]string, 0, len(items))
	for _, item := range items {
		label := fmt.Sprintf("%-2s", item.Key) + " " + item.Label
		marker := ""
		if item.Group() {
			marker = "\u25b8"
		}
		spans := []render.Span{
			{Text: label, Style: m.styles.Ink},
			{Text: strings.Repeat(" ", max(0, width-lipgloss.Width(label)-1))},
			{Text: marker, Style: m.styles.Muted},
		}
		lines = append(lines, render.Spans(width, lipgloss.NewStyle(), spans...))
	}
	return lines
}

// fullLines wraps the reference into one, two, or three columns.
func (m *Model) fullLines(width int) []string {
	cols := 1
	switch {
	case width >= 96:
		cols = 3
	case width >= 88:
		cols = 2
	}
	colWidth := max(1, (width-(cols-1))/cols)

	type block struct {
		lines []string
	}
	blocks := make([]block, 0, len(m.sections))
	for _, section := range m.sections {
		lines := []string{m.styles.Muted.Render(section.Title)}
		for _, row := range section.Rows {
			lines = append(lines, render.Spans(colWidth, lipgloss.NewStyle(),
				render.Span{Text: fmt.Sprintf("%-12s", row.Keys), Style: m.styles.Accent},
				render.Span{Text: row.Label, Style: m.styles.Ink},
			))
		}
		lines = append(lines, "")
		blocks = append(blocks, block{lines: lines})
	}

	columns := make([][]string, cols)
	used := make([]int, cols)
	col := 0
	target := balanceTarget(m.sections, cols)
	for _, block := range blocks {
		if col < cols-1 && used[col] > 0 && used[col]+len(block.lines) > target {
			col++
		}
		columns[col] = append(columns[col], block.lines...)
		used[col] += len(block.lines)
	}

	height := 0
	for _, column := range columns {
		height = max(height, len(column))
	}
	out := make([]string, 0, height)
	for i := range height {
		row := make([]string, 0, cols)
		for _, column := range columns {
			line := ""
			if i < len(column) {
				line = column[i]
			}
			row = append(row, render.PadRight(line, colWidth))
		}
		out = append(out, strings.TrimRight(strings.Join(row, " "), " "))
	}
	return out
}

// balanceTarget is the line budget for one column.
func balanceTarget(sections []Section, cols int) int {
	total := 0
	for _, section := range sections {
		total += len(section.Rows) + 2
	}
	return (total + cols - 1) / cols
}

func clamp(value, low, high int) int {
	if high < low {
		return low
	}
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

// Line renders the pending leader level as one footer row. Actions that do not
// fit are dropped from the end; the escape hint stays right-aligned.
func (m *Model) Line(width int) string {
	if width <= 0 {
		return ""
	}
	base := lipgloss.NewStyle()
	title := "KEYS"
	if len(m.stack) > 0 {
		title = strings.ToUpper(m.stack[len(m.stack)-1].Label)
	}
	items := m.Items()

	suffix := "esc close"
	suffixWidth := lipgloss.Width(suffix)
	reserve := suffixWidth + 1
	leftWidth := width
	if width > suffixWidth+12 {
		leftWidth = width - reserve
	} else {
		suffix = ""
		suffixWidth = 0
	}

	spans := []render.Span{
		{Text: " "},
		{Text: title, Style: m.styles.Muted},
		{Text: "  "},
	}
	remaining := leftWidth - lipgloss.Width(title) - 3
	for i, item := range items {
		sep := ""
		if i > 0 {
			sep = " \u00b7 "
		}
		text := sep + item.Key + " " + item.Label
		if lipgloss.Width(text) > remaining {
			break
		}
		spans = append(spans,
			render.Span{Text: sep, Style: m.styles.Muted},
			render.Span{Text: item.Key, Style: m.styles.Accent},
			render.Span{Text: " " + item.Label, Style: m.styles.Muted},
		)
		remaining -= lipgloss.Width(text)
	}
	left := render.Spans(leftWidth, base, spans...)
	if suffix == "" {
		return left
	}
	return left + base.Render(" ") + m.styles.Muted.Render(suffix)
}
