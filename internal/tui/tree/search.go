package tree

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

// StartSearch gives the query line the keyboard. The previous query is kept so
// / can refine an applied filter.
func (m *Model) StartSearch() {
	m.editing = true
}

// StopSearch releases the query line without touching the applied filter.
func (m *Model) StopSearch() {
	m.editing = false
}

// ResetSearch drops the filter and returns the tree to the full ledger.
func (m *Model) ResetSearch() {
	m.editing = false
	m.query = ""
	m.rebuild()
}

// Editing reports whether the query line owns the keyboard.
func (m *Model) Editing() bool {
	return m.editing
}

// Query is the filter currently applied to the tree.
func (m *Model) Query() string {
	return m.query
}

// searchKey edits the query and applies it to the tree on every key.
func (m *Model) searchKey(msg tea.KeyPressMsg) {
	switch msg.Code {
	case tea.KeyEscape:
		m.ResetSearch()
		return
	case tea.KeyEnter:
		m.editing = false
		m.query = strings.TrimSpace(m.query)
		m.rebuild()
		return
	case tea.KeyBackspace:
		runes := []rune(m.query)
		if len(runes) > 0 {
			m.query = string(runes[:len(runes)-1])
		}
		m.rebuild()
		return
	case tea.KeySpace:
		m.appendQuery(" ")
		m.rebuild()
		return
	}
	if msg.Text == "" || msg.Mod&(tea.ModCtrl|tea.ModAlt) != 0 {
		return
	}
	m.appendQuery(msg.Text)
	m.rebuild()
}

func (m *Model) appendQuery(text string) {
	text = strings.NewReplacer("\r", " ", "\n", " ").Replace(text)
	m.query += text
}

// filter keeps tasks whose ID or title contains the query, plus the ancestors
// needed to place them in the tree. The original order is preserved.
func filter(tasks []task.Task, query string) []task.Task {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return tasks
	}

	keep := make(map[core.TaskID]bool, len(tasks))
	for _, t := range tasks {
		matches := strings.Contains(strings.ToLower(t.Number.String()), query) ||
			strings.Contains(strings.ToLower(t.Title), query)
		if matches {
			keep[t.ID] = true
		}
	}
	return withAncestors(tasks, keep)
}

// withAncestors adds the ancestors of every kept task so a match still sits in
// its branch, and returns the tasks in their original order.
func withAncestors(tasks []task.Task, keep map[core.TaskID]bool) []task.Task {
	if len(keep) == 0 {
		return nil
	}
	byID := make(map[core.TaskID]task.Task, len(tasks))
	for _, t := range tasks {
		byID[t.ID] = t
	}
	for _, t := range tasks {
		if !keep[t.ID] {
			continue
		}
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
