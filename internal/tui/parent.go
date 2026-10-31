package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

// parentCandidates lists the tasks that can become the form's parent. Editing
// excludes the task itself and its descendants, which the service would reject
// as a cycle anyway.
func (m Model) parentCandidates() []task.Task {
	excluded := make(map[core.TaskID]bool)
	if m.form.kind == formEditTask {
		children := make(map[core.TaskID][]core.TaskID)
		for _, t := range m.tasks {
			if t.ParentID != nil {
				children[*t.ParentID] = append(children[*t.ParentID], t.ID)
			}
		}
		var walk func(core.TaskID)
		walk = func(id core.TaskID) {
			if excluded[id] {
				return
			}
			excluded[id] = true
			for _, child := range children[id] {
				walk(child)
			}
		}
		walk(m.form.taskID)
	}

	candidates := make([]task.Task, 0, len(m.tasks))
	for _, t := range m.tasks {
		if excluded[t.ID] {
			continue
		}
		candidates = append(candidates, t)
	}
	return candidates
}

// filteredParents matches the typed filter against task IDs and titles, so
// "TSK-2", "2", and "oauth" all find the same parent.
func (m Model) filteredParents() []task.Task {
	all := m.parentCandidates()
	query := strings.ToLower(strings.TrimSpace(m.form.parentQuery))
	if query == "" {
		return all
	}
	filtered := make([]task.Task, 0, len(all))
	for _, t := range all {
		if strings.Contains(strings.ToLower(t.ID.String()), query) ||
			strings.Contains(strings.ToLower(t.Title), query) {
			filtered = append(filtered, t)
		}
	}
	return filtered
}

// parentClearVisible pins the clear row above the tasks only while no filter is
// typed, so the first result row is always a task when searching.
func (m Model) parentClearVisible() bool {
	return strings.TrimSpace(m.form.parentQuery) == ""
}

// parentTotal counts the options the dropdown can highlight.
func (m Model) parentTotal() int {
	total := len(m.filteredParents())
	if m.parentClearVisible() {
		total++
	}
	return total
}

// currentParent reads the parent task the field holds, if it still parses.
func (m Model) currentParent() (core.TaskID, bool) {
	if m.form.kind == formStatus || len(m.form.fields) <= fieldParent {
		return 0, false
	}
	value := strings.TrimSpace(m.form.fields[fieldParent].value)
	if value == "" {
		return 0, false
	}
	id, err := core.ParseTaskID(value)
	if err != nil || !id.Valid() {
		return 0, false
	}
	return id, true
}

// openParentPicker opens the dropdown under PARENT. A typed seed starts the
// filter; an empty seed starts on the current parent, or on "no parent".
func (m *Model) openParentPicker(seed string) {
	m.form.parentOpen = true
	m.form.parentQuery = strings.NewReplacer("\r", " ", "\n", " ").Replace(seed)
	m.form.parentOffset = 0
	m.form.parentIndex = 0
	if strings.TrimSpace(m.form.parentQuery) == "" {
		m.form.parentIndex = m.currentParentIndex()
	}
	m.ensureParentVisible()
}

func (m *Model) closeParentPicker() {
	m.form.parentOpen = false
	m.form.parentQuery = ""
	m.form.parentIndex = 0
	m.form.parentOffset = 0
}

// currentParentIndex is the highlighted row of the current parent in the
// unfiltered list.
func (m Model) currentParentIndex() int {
	id, ok := m.currentParent()
	if !ok {
		return 0
	}
	options := m.filteredParents()
	offset := 0
	if m.parentClearVisible() {
		offset = 1
	}
	for i, t := range options {
		if t.ID == id {
			return i + offset
		}
	}
	return 0
}

// handleParentKey routes keys to the open parent dropdown. Unlike SCOPES the
// choice is single, so Enter selects and closes.
func (m *Model) handleParentKey(msg tea.KeyPressMsg) {
	switch msg.Code {
	case tea.KeyEscape:
		m.closeParentPicker()
		return
	case tea.KeyEnter:
		m.chooseParent()
		return
	case tea.KeyUp:
		m.moveParent(-1)
		return
	case tea.KeyDown:
		m.moveParent(1)
		return
	case tea.KeyPgUp:
		m.moveParent(-m.pickerRows(m.paneRows))
		return
	case tea.KeyPgDown:
		m.moveParent(m.pickerRows(m.paneRows))
		return
	case tea.KeyBackspace:
		runes := []rune(m.form.parentQuery)
		if len(runes) > 0 {
			m.form.parentQuery = string(runes[:len(runes)-1])
			m.resetParentFilter()
		}
		return
	case tea.KeySpace:
		m.appendParentQuery(" ")
		return
	}
	if msg.Code == 'u' && msg.Mod.Contains(tea.ModCtrl) {
		m.form.parentQuery = ""
		m.resetParentFilter()
		return
	}
	if msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
		m.appendParentQuery(msg.Text)
	}
}

func (m *Model) appendParentQuery(text string) {
	text = strings.NewReplacer("\r", " ", "\n", " ").Replace(text)
	if text == "" {
		return
	}
	m.form.parentQuery += text
	m.resetParentFilter()
}

func (m *Model) resetParentFilter() {
	m.form.parentIndex = 0
	m.form.parentOffset = 0
}

func (m *Model) moveParent(delta int) {
	total := m.parentTotal()
	if total == 0 {
		m.form.parentIndex = 0
		m.form.parentOffset = 0
		return
	}
	m.form.parentIndex = clamp(m.form.parentIndex+delta, 0, total-1)
	m.ensureParentVisible()
}

// chooseParent writes the highlighted task ID into the field. The clear row
// erases it.
func (m *Model) chooseParent() {
	options := m.filteredParents()
	index := m.form.parentIndex
	if m.parentClearVisible() {
		if index == 0 {
			m.setParent(0)
			m.closeParentPicker()
			return
		}
		index--
	}
	if index < 0 || index >= len(options) {
		return
	}
	m.setParent(options[index].ID)
	m.closeParentPicker()
}

func (m *Model) setParent(id core.TaskID) {
	field := &m.form.fields[fieldParent]
	if id.Valid() {
		field.value = id.String()
	} else {
		field.value = ""
	}
	field.cursor = len([]rune(field.value))
}

func (m *Model) ensureParentVisible() {
	total := m.parentTotal()
	rows := m.pickerRows(m.paneRows)
	if m.form.parentIndex < m.form.parentOffset {
		m.form.parentOffset = m.form.parentIndex
	}
	if m.form.parentIndex >= m.form.parentOffset+rows {
		m.form.parentOffset = m.form.parentIndex - rows + 1
	}
	m.form.parentOffset = clamp(m.form.parentOffset, 0, max(0, total-rows))
}

// parentFieldValue renders the field's value as ID and title; an empty parent
// reads as "none". The boolean reports that the value is muted.
func (m Model) parentFieldValue() (string, bool) {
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

// parentLayout resolves the filtered rows, scroll offset, and row budget.
func (m Model) parentLayout(width, height int, indent string) pickerLayout {
	total := m.parentTotal()
	rows := m.pickerRows(height)
	return pickerLayout{
		width:  width,
		indent: indent,
		rows:   rows,
		start:  clamp(m.form.parentOffset, 0, max(0, total-rows)),
		total:  total,
		status: pickerStatus(m.form.parentIndex, total, rows),
	}
}

// parentPickerLines renders the searchable parent dropdown as a nested sheet or
// the flat inset the 60x12 floor needs.
func (m Model) parentPickerLines(width, height int) []string {
	winWidth, indent := width, ""
	if height >= 16 {
		winWidth = max(1, width-4)
	} else {
		indent = strings.Repeat(" ", labelWidth+2)
	}
	win := m.parentLayout(winWidth, height, indent)
	return m.pickerSheet(width, height, "PARENT", m.form.parentQuery, win, m.form.parentIndex, m.parentEntries(win))
}

// parentEntries renders the clear row and the matching tasks. IDs stay muted so
// titles compare down the list.
func (m Model) parentEntries(win pickerLayout) []string {
	options := m.filteredParents()
	clear := m.parentClearVisible()
	offset := 0
	if clear {
		offset = 1
	}
	if win.total == 0 {
		return []string{win.indent + m.styles.Muted.Render("no matching tasks")}
	}

	current, hasCurrent := m.currentParent()
	idWidth := m.idWidth()
	end := min(win.total, win.start+win.rows)
	lines := make([]string, 0, win.rows)
	for i := win.start; i < end; i++ {
		base := lipgloss.NewStyle()
		if i == m.form.parentIndex {
			base = m.styles.SelectedRow
		}
		if clear && i == 0 {
			mark := "[ ]"
			if !hasCurrent {
				mark = "[x]"
			}
			lines = append(lines, renderSpans(win.width, base,
				span{text: win.indent + mark + " ", style: m.styles.Muted},
				span{text: "no parent", style: m.styles.Muted},
			))
			continue
		}
		t := options[i-offset]
		mark := "[ ]"
		if hasCurrent && t.ID == current {
			mark = "[x]"
		}
		lines = append(lines, renderSpans(win.width, base,
			span{text: win.indent + mark + " ", style: m.styles.Muted},
			span{text: t.ID.String() + strings.Repeat(" ", max(0, idWidth-lipgloss.Width(t.ID.String()))) + "  ", style: m.styles.Muted},
			span{text: t.Title},
		))
	}
	return lines
}
