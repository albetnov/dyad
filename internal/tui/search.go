package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

// startSearch gives the keyboard to the tree's search line. The previous query
// is kept so / can refine an applied filter.
func (m *Model) startSearch() {
	m.closeDrawer()
	m.actionErr = ""
	m.searchEditing = true
	m.focus = FocusTree
	m.relayout()
}

// handleSearchKey edits the query and applies it to the tree on every key.
func (m *Model) handleSearchKey(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.Code {
	case tea.KeyEscape:
		m.searchEditing = false
		m.clearSearch()
		return m.searchChangedCmd()
	case tea.KeyEnter:
		m.searchEditing = false
		m.query = strings.TrimSpace(m.query)
		return m.searchChangedCmd()
	case tea.KeyBackspace:
		runes := []rune(m.query)
		if len(runes) > 0 {
			m.query = string(runes[:len(runes)-1])
		}
		return m.searchChangedCmd()
	case tea.KeySpace:
		m.appendSearch(" ")
		return m.searchChangedCmd()
	}
	if msg.Text == "" || msg.Mod&(tea.ModCtrl|tea.ModAlt) != 0 {
		return nil
	}
	m.appendSearch(msg.Text)
	return m.searchChangedCmd()
}

func (m *Model) appendSearch(text string) {
	text = strings.NewReplacer("\r", " ", "\n", " ").Replace(text)
	m.query += text
}

func (m *Model) clearSearch() {
	m.query = ""
	m.rebuildRows()
}

func (m *Model) searchChangedCmd() tea.Cmd {
	before := m.selectedID
	m.rebuildRows()
	if m.selectedID != before && m.selectedID.Valid() {
		return m.detailCmd()
	}
	return nil
}

// filterTasks keeps tasks whose ID or title contains the query, plus the
// ancestors needed to place them in the tree. The original order is preserved.
func filterTasks(tasks []task.Task, query string) []task.Task {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return tasks
	}

	byID := make(map[core.TaskID]task.Task, len(tasks))
	for _, t := range tasks {
		byID[t.ID] = t
	}

	keep := make(map[core.TaskID]bool, len(tasks))
	for _, t := range tasks {
		matches := strings.Contains(strings.ToLower(t.ID.String()), query) ||
			strings.Contains(strings.ToLower(t.Title), query)
		if !matches {
			continue
		}
		keep[t.ID] = true
		parent := t.ParentID
		for range len(tasks) {
			if parent == nil {
				break
			}
			ancestor, ok := byID[*parent]
			if !ok {
				break
			}
			keep[ancestor.ID] = true
			parent = ancestor.ParentID
		}
	}

	filtered := make([]task.Task, 0, len(keep))
	for _, t := range tasks {
		if keep[t.ID] {
			filtered = append(filtered, t)
		}
	}
	return filtered
}
