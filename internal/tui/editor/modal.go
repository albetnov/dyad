package editor

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/tui/render"
)

// Modal reports whether the open form is the task create/edit card that floats
// over the desk instead of occupying the inspector.
func (m *Model) Modal() bool {
	return m.kind == KindNew || m.kind == KindEdit
}

// TextareaFocused reports whether the focused field accepts newlines. The
// footer swaps Enter for the save chord while it does.
func (m *Model) TextareaFocused() bool {
	return m.Modal() && !m.preview && m.focus >= 0 && m.focus < len(m.fields) && m.fields[m.focus].multiline
}

// ChecklistFocused reports whether the focused field is the criteria
// checklist; the footer advertises its toggle key there.
func (m *Model) ChecklistFocused() bool {
	return m.Modal() && !m.preview && m.focus >= 0 && m.focus < len(m.fields) && m.fields[m.focus].checklist
}

// ModalContentRows is the row count the form needs when given height rows for
// its body. The shell shrinks the card to this value until it settles, so a
// modal at a common terminal height leaves desk visible above and below it.
func (m *Model) ModalContentRows(height int) int {
	if !m.Modal() {
		return 0
	}
	height = max(1, height)
	if m.preview {
		return clamp(len(m.previewSourceLines()), 4, height)
	}
	total := m.modalFieldHeight(height) + fieldGapFor(height)*max(0, len(m.fields)-1)
	if m.err != "" {
		total += len(render.Wrap("! "+m.err, max(1, m.width)))
	}
	if m.busy {
		total += 2
	}
	return total
}

// ModalRight is the modal's edge label: the scroll position while the card
// holds more rows than it can show.
func (m *Model) ModalRight() string {
	if !m.Modal() {
		return ""
	}
	if m.preview {
		return m.previewRight()
	}
	total := m.modalTotal()
	if total <= m.height {
		return ""
	}
	start := clamp(m.scroll, 0, max(0, total-m.height))
	return fmt.Sprintf("%d/%d", start+1, total)
}

// modalTotal counts the rows buildModal would produce, so the edge label does
// not build the whole form on every frame.
func (m *Model) modalTotal() int {
	total := m.ModalContentRows(m.height)
	if m.parentOpen || m.scopeOpen {
		total += m.pickerLineCount(m.height)
	}
	return total
}

// pickerLineCount is the height of the dropdown sheet, matching pickerSheet.
func (m *Model) pickerLineCount(height int) int {
	rows := m.pickerRows(height)
	if height >= 4 {
		return 3 + rows
	}
	return 1 + rows
}

// textareaRowsFor is the number of value rows the criteria textarea shows.
func textareaRowsFor(height int) int {
	switch {
	case height >= 20:
		return 3
	case height >= 14:
		return 2
	default:
		return 1
	}
}

// descRowsFor is the description viewport. DESC is the document field, so it
// takes every row the other fields and the gaps leave inside the card, up to a
// readable cap. That keeps the card whole at normal sizes instead of cutting a
// field frame off the bottom.
func descRowsFor(height int) int {
	fixed := 13 + textareaRowsFor(height) + fieldGapFor(height)*4
	return clamp(height-fixed, 2, 8)
}

// fieldGapFor is the blank row between fields. Gaps are a luxury: they appear
// only when the card can still give the description six rows, so expanding DESC
// never costs a field frame or forces a scroll at common heights.
func fieldGapFor(height int) int {
	if height >= 26 {
		return 1
	}
	return 0
}

// modalFieldHeight sums the boxed field heights for the given content height.
func (m *Model) modalFieldHeight(height int) int {
	return 3 + 3 + 3 + (2 + textareaRowsFor(height)) + (2 + descRowsFor(height))
}

// modalLayout is built content plus the ranges the scroll window follows: one
// range per field and one for an open dropdown.
type modalLayout struct {
	lines       []string
	fieldStart  []int
	fieldEnd    []int
	pickerStart int
	pickerEnd   int
}

// buildModal lays out the form body in document order: error, fields with one
// blank row between them, the open dropdown under its select, and the saving
// line.
func (m *Model) buildModal() modalLayout {
	layout := modalLayout{pickerStart: -1, pickerEnd: -1}
	if m.err != "" {
		for _, line := range render.Wrap("! "+m.err, max(1, m.width)) {
			layout.lines = append(layout.lines, m.styles.Held.Render(line))
		}
	}

	for i, field := range m.fields {
		if i > 0 && fieldGapFor(m.height) > 0 {
			layout.lines = append(layout.lines, "")
		}
		layout.fieldStart = append(layout.fieldStart, len(layout.lines))

		focused := i == m.focus && !m.pickerFor(i)
		switch i {
		case TitleField:
			layout.lines = append(layout.lines, m.titleBox(field, focused)...)
		case ParentField:
			layout.lines = append(layout.lines, m.selectBox(i, field, focused)...)
		case ScopesField:
			layout.lines = append(layout.lines, m.selectBox(i, field, focused)...)
		case CriteriaField:
			layout.lines = append(layout.lines, m.textareaBox(field, focused, textareaRowsFor(m.height))...)
		case DescriptionField:
			layout.lines = append(layout.lines, m.textareaBox(field, focused, descRowsFor(m.height))...)
		default:
			layout.lines = append(layout.lines, m.titleBox(field, focused)...)
		}
		layout.fieldEnd = append(layout.fieldEnd, len(layout.lines))

		if i == ParentField && m.parentOpen {
			layout.pickerStart = len(layout.lines)
			layout.lines = append(layout.lines, m.ParentPickerLines(m.width, m.height)...)
			layout.pickerEnd = len(layout.lines)
		}
		if i == ScopesField && m.scopeOpen {
			layout.pickerStart = len(layout.lines)
			layout.lines = append(layout.lines, m.ScopePickerLines(m.width, m.height)...)
			layout.pickerEnd = len(layout.lines)
		}
	}

	if m.busy {
		layout.lines = append(layout.lines, "", m.styles.Muted.Render("saving..."))
	}
	return layout
}

// pickerFor reports whether the open dropdown belongs to the field.
func (m *Model) pickerFor(index int) bool {
	return (index == ParentField && m.parentOpen) || (index == ScopesField && m.scopeOpen)
}

// titleBox draws the single-line title field: the required label in its edge,
// the value in a well with one amber caret while focused.
func (m *Model) titleBox(field inputField, focused bool) []string {
	inner := max(1, m.width-4)
	var row string
	if focused {
		row = render.Spans(inner, m.styles.FieldWell,
			render.InputSpans(m.styles, field.value, field.cursor, inner, true)...)
	} else {
		row = ansi.Truncate(field.value, inner, "...")
	}
	return m.fieldBox(render.CardSpec{Title: field.label, Right: "REQUIRED", Focused: focused}, []string{row})
}

// selectBox draws a searchable select: the value in its box and a chevron that
// points down while closed and up while the dropdown owns the keyboard.
func (m *Model) selectBox(index int, field inputField, focused bool) []string {
	inner := max(1, m.width-4)
	value, muted := field.value, false
	if index == ParentField {
		value, muted = m.parentFieldValue()
	} else if strings.TrimSpace(value) == "" {
		value, muted = "none", true
	}
	open := m.pickerFor(index)
	row := m.selectRow(value, muted, open, focused, inner)
	return m.fieldBox(render.CardSpec{Title: field.label, Focused: focused}, []string{row})
}

// selectRow is one select value line with its right-aligned chevron.
func (m *Model) selectRow(value string, muted, open, focused bool, width int) string {
	base := lipgloss.NewStyle()
	if focused {
		base = m.styles.FieldWell
	}
	valueStyle := lipgloss.NewStyle()
	if muted {
		valueStyle = m.styles.Muted
	}
	chevron, chevronStyle := "\u25be", m.styles.Muted
	if open {
		chevron, chevronStyle = "\u25b4", m.styles.Accent
	}
	text := ansi.Truncate(value, max(0, width-2), "...")
	return render.Spans(width, base,
		render.Span{Text: text, Style: valueStyle},
		render.Span{Text: strings.Repeat(" ", max(0, width-lipgloss.Width(text)-2))},
		render.Span{Text: " " + chevron, Style: chevronStyle},
	)
}

// textareaBox draws a multiline field: soft-wrapped value rows in a well while
// focused, scrolled to keep the caret visible.
func (m *Model) textareaBox(field inputField, focused bool, rows int) []string {
	inner := max(1, m.width-4)
	wrapped := wrapField(field.value, inner)
	caret, _ := caretLine(wrapped, field.cursor)
	offset := 0
	if focused && caret >= rows {
		offset = caret - rows + 1
	}

	base := lipgloss.NewStyle()
	if focused {
		base = m.styles.FieldWell
	}

	content := make([]string, 0, rows)
	for i := range rows {
		index := offset + i
		if index >= len(wrapped.lines) {
			content = append(content, base.Render(strings.Repeat(" ", inner)))
			continue
		}
		line := wrapped.lines[index]
		if focused && index == caret {
			content = append(content, m.caretLine(line, field.cursor-wrapped.starts[index], inner, base))
			continue
		}
		content = append(content, render.Spans(inner, base, render.Span{Text: ansi.Truncate(line, inner, "")}))
	}

	if field.value == "" {
		placeholder := "[ ] one criterion per line"
		if field.label == "DESC" {
			placeholder = "context an agent should read"
		}
		spans := make([]render.Span, 0, 2)
		if focused {
			spans = append(spans, render.Span{Text: " ", Style: m.styles.Caret.Underline(false)})
		}
		spans = append(spans, render.Span{Text: placeholder, Style: m.styles.Muted})
		content[0] = render.Spans(inner, base, spans...)
	}

	return m.fieldBox(render.CardSpec{Title: field.label, Focused: focused}, content)
}

// caretLine draws one textarea line with the caret at col.
func (m *Model) caretLine(line string, col, width int, base lipgloss.Style) string {
	runes := []rune(line)
	col = clamp(col, 0, len(runes))
	prefix := string(runes[:min(col, max(0, width-1))])
	spans := []render.Span{
		{Text: prefix},
		{Text: " ", Style: m.styles.Caret.Underline(false)},
	}
	if col < len(runes) {
		if room := width - lipgloss.Width(prefix) - 1; room > 0 {
			spans = append(spans, render.Span{Text: ansi.Truncate(string(runes[col:]), room, "")})
		}
	}
	return render.Spans(width, base, spans...)
}

// fieldBox frames one field at the modal's content width.
func (m *Model) fieldBox(spec render.CardSpec, content []string) []string {
	spec.Width = m.width
	spec.Height = len(content) + 2
	spec.Marker = -1
	return render.CardLines(m.styles, spec, content)
}

// syncScroll keeps the focused field, or the open dropdown, inside the modal's
// scroll window.
func (m *Model) syncScroll() {
	if !m.Modal() {
		m.scroll = 0
		return
	}
	layout := m.buildModal()
	total := len(layout.lines)
	start, end := 0, 0
	if m.pickerStart(layout) {
		start, end = layout.pickerStart, layout.pickerEnd
	} else if m.focus >= 0 && m.focus < len(layout.fieldStart) {
		start, end = layout.fieldStart[m.focus], layout.fieldEnd[m.focus]
	}
	switch {
	case end-start >= m.height:
		m.scroll = start
	case start < m.scroll:
		m.scroll = start
	case end > m.scroll+m.height:
		m.scroll = end - m.height
	}
	m.scroll = clamp(m.scroll, 0, max(0, total-m.height))
}

// pickerStart reports whether the open dropdown defines the scroll target.
func (m *Model) pickerStart(layout modalLayout) bool {
	return (m.parentOpen || m.scopeOpen) && layout.pickerStart >= 0
}
