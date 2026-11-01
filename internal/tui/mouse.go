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

	if m.form.Open() || m.tree.Editing() || m.finder.IsOpen() {
		return m, nil
	}

	if index, ok := m.treeRowAt(msg.X, msg.Y); ok {
		m.focus = FocusTree
		m.tree.Select(index)
		rows := m.tree.Rows()
		_, pitch := m.tree.Tiles()
		line := msg.Y - 2 - m.tree.StripRows()
		markX := 4 + 2*rows[index].Depth
		if line%pitch == 1 && (msg.X == markX || msg.X == markX+1) && rows[index].HasChildren {
			m.tree.Toggle()
		}
		m.trackSelection(true)
		m.inspect.ResetScroll()
		m.inspect.SetActionError("")
		return m, m.detailCmd()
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
	if !m.options.Mouse || m.tooSmall() || m.form.Open() || m.tree.Editing() {
		return m, nil
	}

	if m.finder.IsOpen() {
		if !m.inspectorContains(msg.X, msg.Y) {
			return m, nil
		}
		switch msg.Button {
		case tea.MouseWheelDown:
			m.finder.Move(1)
		case tea.MouseWheelUp:
			m.finder.Move(-1)
		}
		return m, nil
	}

	switch msg.Button {
	case tea.MouseWheelDown:
		if m.treeContains(msg.X, msg.Y) {
			before := m.tree.SelectedID()
			m.tree.Move(1)
			return m, m.afterTree(before, true)
		}
		if m.inspectorContains(msg.X, msg.Y) {
			if m.drawer.Open() {
				m.drawer.Move(1)
				return m, nil
			}
			m.inspect.Scroll(3)
			cmd := m.startTicks()
			return m, cmd
		}
	case tea.MouseWheelUp:
		if m.treeContains(msg.X, msg.Y) {
			before := m.tree.SelectedID()
			m.tree.Move(-1)
			return m, m.afterTree(before, true)
		}
		if m.inspectorContains(msg.X, msg.Y) {
			if m.drawer.Open() {
				m.drawer.Move(-1)
				return m, nil
			}
			m.inspect.Scroll(-3)
			cmd := m.startTicks()
			return m, cmd
		}
	}

	return m, nil
}

// treeRowAt maps a screen cell to the task tile it belongs to. The card top
// edge is row 1 and the first content row is row 2, so the tree reads
// content-relative cells; clicks on the gap between tiles belong to no row.
func (m Model) treeRowAt(x, y int) (int, bool) {
	if !m.treeContains(x, y) {
		return 0, false
	}
	return m.tree.RowAt(x-2, y-2)
}

func (m Model) treeContains(x, y int) bool {
	if !m.treeVisible() {
		return false
	}
	if y < 2 || y >= 2+m.paneRows {
		return false
	}
	return x >= 2 && x < 2+m.visibleTreeWidth()
}

func (m Model) inspectorContains(x, y int) bool {
	if y < 2 || y >= 2+m.paneRows {
		return false
	}
	if m.narrow() {
		return m.focus == FocusInspector && x >= 2 && x < 2+m.inspectorContentWidth()
	}
	return x >= m.treeWidth+3 && x < m.treeWidth+3+m.inspectorContentWidth()
}

func (m Model) treeVisible() bool {
	return !m.narrow() || m.focus == FocusTree
}

// visibleTreeWidth is the tree card's text area, where a click means a row.
func (m Model) visibleTreeWidth() int {
	return m.treeContentWidth()
}
