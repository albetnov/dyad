package tree

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/tui/render"
)

// facetWindow returns the first visible option index for a cursor in a
// five-row sheet.
func facetWindow(cursor, length int) int {
	const visible = 5
	if length <= visible {
		return 0
	}
	return clamp(cursor-visible+1, 0, length-visible)
}

// filterStrip reports the active filters above the tiles: the key in amber,
// the values in words, and the live match count at the right edge.
func (m *Model) filterStrip(width int) string {
	if width <= 0 {
		return ""
	}
	base := lipgloss.NewStyle()
	right := fmt.Sprintf("%d/%d", m.matched, len(m.tasks))
	leftWidth := max(0, width-lipgloss.Width(right)-1)
	if leftWidth < 8 {
		return render.Spans(width, base, render.Span{Text: right, Style: m.styles.Muted})
	}
	summary := m.filterSummary()
	summary = ansi.Truncate(summary, max(0, leftWidth-3), "\u2026")
	left := render.Spans(leftWidth, base,
		render.Span{Text: "FILTER", Style: m.styles.Accent},
		render.Span{Text: "  " + summary, Style: m.styles.Muted},
	)
	return left + base.Render(" ") + m.styles.Muted.Render(right)
}

// filterCard is the FILTER card body: one row per facet, or the open facet's
// option sheet.
func (m *Model) filterCard(width int) []string {
	if m.facetOpen {
		return m.facetSheet(width)
	}
	lines := make([]string, 0, int(facetCount))
	for which := facet(0); which < facetCount; which++ {
		lines = append(lines, m.facetRow(which, width, which == m.facetMode))
	}
	return lines
}

// FilterTitle is the name set into the tree card's edge while the filter card
// is open.
func (m *Model) FilterTitle() string {
	if m.facetOpen {
		return facetNames[m.facetMode]
	}
	return "FILTER"
}

// FilterRight is the card edge's live count while the filter card is open.
func (m *Model) FilterRight() string {
	return fmt.Sprintf("%d/%d", m.matched, len(m.tasks))
}

// facetRow draws one facet as a label and its chosen values. The selected row
// is filled and carries the card's tab through Marker.
func (m *Model) facetRow(which facet, width int, selected bool) string {
	value, active := m.facetValue(which)
	valueStyle := m.styles.Muted
	if active {
		valueStyle = m.styles.Ink
	}
	spans := []render.Span{
		{Text: fmt.Sprintf("%-*s", render.LabelWidth, facetNames[which]), Style: m.styles.Muted},
		{Text: "  " + value, Style: valueStyle},
	}
	return m.filterRow(width, selected, spans...)
}

// facetSheet lists the open facet's options as a checkbox sheet with live
// counts.
func (m *Model) facetSheet(width int) []string {
	options := facetOptions(m.facetMode, m.tasks)
	if len(options) == 0 {
		return []string{m.styles.Muted.Render("No values for this facet.")}
	}
	start := facetWindow(m.facetCursor, len(options))
	lines := make([]string, 0, min(5, len(options)))
	for i := start; i < len(options) && i < start+5; i++ {
		option := options[i]
		mark := "[ ]"
		markStyle := m.styles.Muted
		if m.filter.has(m.facetMode, option.key) {
			mark = "[x]"
			markStyle = m.styles.Accent
		}
		count := fmt.Sprintf("%d", m.optionCount(m.facetMode, option.key))
		countWidth := lipgloss.Width(count)
		labelWidth := max(0, width-4-countWidth-2)
		label := ansi.Truncate(option.label, labelWidth, "\u2026")
		spans := []render.Span{
			{Text: mark + " ", Style: markStyle},
			{Text: label, Style: m.styles.Ink},
			{Text: strings.Repeat(" ", max(0, labelWidth-lipgloss.Width(label)))},
			{Text: "  " + count, Style: m.styles.Muted},
		}
		lines = append(lines, m.filterRow(width, i == m.facetCursor, spans...))
	}
	return lines
}

// filterRow pads one filter line to the card width and fills the selection.
func (m *Model) filterRow(width int, selected bool, spans ...render.Span) string {
	base := lipgloss.NewStyle()
	if selected {
		base = m.styles.UnfocusedRow
		if m.focused {
			base = m.styles.SelectedRow
		}
	}
	return render.Spans(width, base, spans...)
}
