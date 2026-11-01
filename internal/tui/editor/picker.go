package editor

import (
	"fmt"

	"charm.land/lipgloss/v2"

	"github.com/albetnov/dyad/internal/tui/render"
)

// pickerLayout is the shared geometry of the form's searchable dropdowns. The
// owner supplies the filtered rows; the layout owns the scroll window and the
// position report.
type pickerLayout struct {
	width  int
	indent string
	rows   int
	start  int
	total  int
	status string
}

// pickerRows is the dropdown's option budget. Inside the scrolling modal the
// sheet may use the content height, so a short terminal still shows five
// searchable rows instead of a one-row strip.
func (m *Model) pickerRows(height int) int {
	return clamp(height-3, 1, 5)
}

// pickerStatus reports the highlighted row and the option count while the list
// scrolls. A list that fits needs no report.
func pickerStatus(index, total, rows int) string {
	if total <= rows {
		return ""
	}
	return fmt.Sprintf("%d/%d", clamp(index+1, 1, total), total)
}

// markerRow is the marker row of the highlighted entry inside the sheet, or -1
// when the window scrolled past it. The filter row takes the first content row.
func (w pickerLayout) markerRow(index int) int {
	if w.total == 0 || index < w.start || index >= w.start+w.rows {
		return -1
	}
	return 1 + index - w.start
}

// pickerSheet renders a searchable dropdown as a nested sheet. The form scrolls
// behind it, so the sheet can take the whole content height; only a card too
// short for a frame and one option falls back to the flat inset.
func (m *Model) pickerSheet(width, height int, title, query string, win pickerLayout, index int, entries []string) []string {
	if height >= 4 {
		spec := render.CardSpec{
			Title:   title,
			Right:   win.status,
			Focused: true,
			Width:   width,
			Height:  3 + win.rows,
			Marker:  win.markerRow(index),
		}
		// The sheet's edge already carries the status, so the filter row keeps
		// the full content width for its inset ground.
		content := []string{m.pickerFilterRow(win, query, "")}
		return render.CardLines(m.styles, spec, append(content, entries...))
	}

	lines := []string{m.pickerFilterRow(win, query, win.status)}
	return append(lines, entries...)
}

// pickerFilterRow is the dropdown's filter line on the inset ground. A
// non-empty status is right-aligned inside the row, which is what the flat
// picker has instead of the sheet's edge label.
func (m *Model) pickerFilterRow(win pickerLayout, query, status string) string {
	prefix := win.indent + m.styles.Muted.Render("FILTER") + "  "
	reserve := 0
	if status != "" {
		reserve = lipgloss.Width(status) + 1
	}
	valueWidth := max(1, win.width-lipgloss.Width(prefix)-reserve)
	line := prefix + render.Spans(valueWidth, m.styles.Inset,
		render.InputSpans(m.styles, query, len([]rune(query)), valueWidth, true)...)
	if status == "" {
		return line
	}
	return line + m.styles.Inset.Render(" ") + m.styles.Muted.Inherit(m.styles.Inset).Render(status)
}
