package editor

import (
	"fmt"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/tui/render"
)

// Content is the card content: errors, fields, the inline picker sheets, and
// the saving state, padded to exactly height lines. The card's top edge carries
// the form's identity.
func (m *Model) Content() []string {
	if m.preview {
		return m.previewView()
	}
	if m.Modal() {
		return m.modalView()
	}
	return m.lines(m.width, m.height)
}

// modalView returns the visible window of the modal's built content, padded to
// the card's text height.
func (m *Model) modalView() []string {
	if m.height <= 0 {
		return nil
	}
	layout := m.buildModal()
	total := len(layout.lines)
	start := clamp(m.scroll, 0, max(0, total-m.height))
	lines := make([]string, 0, m.height)
	for i := range m.height {
		if index := start + i; index < total {
			lines = append(lines, layout.lines[index])
		} else {
			lines = append(lines, "")
		}
	}
	return lines
}

func (m *Model) lines(width, height int) []string {
	if height <= 0 {
		return nil
	}
	lines := make([]string, 0, height)
	if m.err != "" {
		for _, line := range render.Wrap("! "+m.err, width) {
			lines = append(lines, m.styles.Held.Render(line))
		}
	}

	switch m.kind {
	case KindStatus:
		lines = append(lines, m.statusLines(width)...)
	case KindDelete:
		lines = append(lines, m.deleteLines(width)...)
	default:
		for i, field := range m.fields {
			focused := i == m.focus &&
				!(m.parentOpen && i == ParentField) &&
				!(m.scopeOpen && i == ScopesField)
			lines = append(lines, m.fieldLine(i, field, width, focused))
			if m.parentOpen && i == ParentField {
				lines = append(lines, m.ParentPickerLines(width, height)...)
			}
			if m.scopeOpen && i == ScopesField {
				lines = append(lines, m.ScopePickerLines(width, height)...)
			}
		}
	}

	if m.busy {
		lines = append(lines, "", m.styles.Muted.Render("saving..."))
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines[:min(len(lines), height)]
}

// fieldLine is one label-and-value row. The focused value sits in a well so the
// field owns a visible surface, not just a caret. PARENT renders the chosen
// task as ID and title and reads as a select.
func (m *Model) fieldLine(index int, field inputField, width int, focused bool) string {
	label := m.styles.Muted.Render(fmt.Sprintf("%-*s", render.LabelWidth, field.label)) + "  "
	valueWidth := max(1, width-render.LabelWidth-2)

	value, muted := field.value, false
	if index == ParentField {
		value, muted = m.parentFieldValue()
	}
	if !focused {
		if muted {
			return label + m.styles.Muted.Render(ansi.Truncate(value, valueWidth, "..."))
		}
		return label + ansi.Truncate(value, valueWidth, "...")
	}
	if index == ParentField {
		spans := []render.Span{{Text: ansi.Truncate(value, max(0, valueWidth-1), "...")}}
		if muted {
			spans[0].Style = m.styles.Muted
		}
		spans = append(spans, render.Span{Text: " ", Style: m.styles.Caret.Underline(false)})
		return label + render.Spans(valueWidth, m.styles.FieldWell, spans...)
	}
	spans := render.InputSpans(m.styles, field.value, field.cursor, valueWidth, true)
	return label + render.Spans(valueWidth, m.styles.FieldWell, spans...)
}

// deleteLines renders the leaf-task deletion confirmation: the task, the
// child blocker or the permanent warning, and the selected delete action.
func (m *Model) deleteLines(width int) []string {
	lines := []string{render.MastheadRow(m.styles, "TASK", m.original.Title)}
	if m.children > 0 {
		noun := "child tasks"
		if m.children == 1 {
			noun = "child task"
		}
		lines = append(lines, m.styles.Held.Render(fmt.Sprintf("! %d %s remain", m.children, noun)))
		lines = append(lines, m.styles.Muted.Render("move or delete them first"))
		return lines
	}
	if m.busy {
		lines = append(lines, m.styles.Muted.Render("deleting..."))
		return lines
	}
	if m.confirm {
		lines = append(lines, m.styles.Held.Render("! press enter again to delete"))
	} else {
		lines = append(lines, m.styles.Held.Render("! this permanently removes the task"))
	}
	lines = append(lines, "")
	lines = append(lines, render.Spans(width, m.styles.SelectedRow, render.Span{Text: "  delete"}))
	return lines
}

// statusLines renders the transition picker, its confirmation, and the summary
// field.
func (m *Model) statusLines(width int) []string {
	compact := m.height < compactFormRows
	lines := []string{render.MastheadRow(m.styles, "CURRENT", render.StatusChip(m.styles, m.original.Status).Render())}
	if !compact {
		lines = append(lines, "")
	}
	lines = append(lines, render.SectionLabel(m.styles, "MOVE TO"))
	for i, status := range m.choices {
		base := lipgloss.NewStyle()
		switch {
		case i == m.choice && m.focus == 0:
			base = m.styles.SelectedRow
		case i == m.choice:
			base = m.styles.UnfocusedRow
		}
		lines = append(lines, render.Spans(width, base, render.Span{Text: "  " + status.String()}))
	}
	if !compact {
		lines = append(lines, "")
	}
	if m.confirm && m.choice >= 0 && m.choice < len(m.choices) {
		message := fmt.Sprintf("! press enter again to mark %s %s", m.taskID, m.choices[m.choice])
		for _, line := range render.Wrap(message, width) {
			lines = append(lines, m.styles.Held.Render(line))
		}
	}
	field := m.fields[0]
	return append(lines, m.fieldLine(-1, field, width, m.focus == 1))
}

// statusChoiceRow is the content row of the status picker's first transition.
func (m *Model) statusChoiceRow() int {
	if m.height < compactFormRows {
		return 2
	}
	return 3
}

// parentFieldValue renders the field's value as ID and title; an empty parent
// reads as "none". The boolean reports that the value is muted.
func (m *Model) parentFieldValue() (string, bool) {
	id, ok := m.currentParent()
	if !ok {
		return "none", true
	}
	for _, t := range m.tasks {
		if t.ID == id {
			return id.String() + "  " + t.Title, false
		}
	}
	return id.String(), false
}

// idWidth is the width shared by task IDs in the picker.
func (m *Model) idWidth() int {
	width := 0
	for _, t := range m.tasks {
		width = max(width, lipgloss.Width(t.Number.String()))
	}
	return clamp(width, 5, 7)
}
