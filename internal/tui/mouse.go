package tui

import tea "charm.land/bubbletea/v2"

// handleMouseClick selects tree rows, toggles their markers, focuses the
// inspector, and runs footer hints. Clicks elsewhere are inert.
func (m Model) handleMouseClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	if !m.options.Mouse || m.tooSmall() || msg.Button != tea.MouseLeft {
		return m, nil
	}

	if m.height > 0 && msg.Y == m.height-1 {
		_, spans := m.footerLayout()
		for _, span := range spans {
			if msg.X >= span.start && msg.X < span.end {
				cmd := m.applyAction(span.action)
				return m, cmd
			}
		}
		return m, nil
	}

	if index, ok := m.treeRowAt(msg.X, msg.Y); ok {
		m.focus = FocusTree
		m.selected = index
		m.selectedID = m.rows[index].Task.ID
		m.inspectorOffset = 0
		m.scrollTarget = 0
		m.ensureTreeVisible()
		if msg.X == 2*m.rows[index].Depth && m.rows[index].HasChildren {
			m.toggle()
		}
		cmd := m.detailCmd()
		return m, cmd
	}

	if m.inspectorContains(msg.X, msg.Y) {
		m.focus = FocusInspector
		m.relayout()
		return m, nil
	}

	return m, nil
}

// handleMouseWheel moves the tree selection or scrolls the inspector.
func (m Model) handleMouseWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	if !m.options.Mouse || m.tooSmall() {
		return m, nil
	}

	switch msg.Button {
	case tea.MouseWheelDown:
		if m.treeContains(msg.X, msg.Y) {
			cmd := m.move(1)
			return m, cmd
		}
		if m.inspectorContains(msg.X, msg.Y) {
			m.scrollInspector(3)
			cmd := m.startTicks()
			return m, cmd
		}
	case tea.MouseWheelUp:
		if m.treeContains(msg.X, msg.Y) {
			cmd := m.move(-1)
			return m, cmd
		}
		if m.inspectorContains(msg.X, msg.Y) {
			m.scrollInspector(-3)
			cmd := m.startTicks()
			return m, cmd
		}
	}

	return m, nil
}

// treeRowAt maps a screen cell to the visible row index it belongs to.
func (m Model) treeRowAt(x, y int) (int, bool) {
	if !m.treeContains(x, y) {
		return 0, false
	}
	if y < 3 {
		return 0, false
	}
	index := m.treeOffset + (y - 3)
	if index < 0 || index >= len(m.rows) {
		return 0, false
	}
	return index, true
}

func (m Model) treeContains(x, y int) bool {
	if !m.treeVisible() {
		return false
	}
	if y < 2 || y >= 2+m.paneRows {
		return false
	}
	return x >= 0 && x < m.visibleTreeWidth()
}

func (m Model) inspectorContains(x, y int) bool {
	if y < 2 || y >= 2+m.paneRows {
		return false
	}
	if m.narrow() {
		return m.focus == FocusInspector && x >= 0 && x < m.width
	}
	return x >= m.treeWidth+2 && x < m.width
}

func (m Model) treeVisible() bool {
	return !m.narrow() || m.focus == FocusTree
}

func (m Model) visibleTreeWidth() int {
	if m.narrow() {
		return m.width
	}
	return m.treeWidth
}
