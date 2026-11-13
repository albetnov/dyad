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
	if m.page == PageGlance && m.glance.Modal() {
		m.glance.FocusAtModalCell(msg.X, msg.Y-1)
		return m, nil
	}

	if m.form.Modal() {
		bodyRow := msg.Y - 1
		modalHeight := m.modalHeight()
		top := max(0, (m.bodyHeight()-modalHeight)/2)
		left := max(0, (m.width-m.modalWidth())/2)
		if msg.X >= left && msg.X < left+m.modalWidth() &&
			bodyRow > top && bodyRow < top+modalHeight-1 {
			m.form.FocusAtModalRow(bodyRow - top - 1)
		}
		return m, nil
	}
	if m.form.Open() {
		if m.inspectorContains(msg.X, msg.Y) {
			m.form.FocusAtContentRow(msg.Y - 2)
		}
		return m, nil
	}

	if m.tree.Editing() || m.tree.FilterOpen() || m.keymap.IsOpen() || m.finder.IsOpen() || m.glance.Modal() || m.projectDrawerOpen() {
		return m, nil
	}
	switch m.page {
	case PageGlance:
		return m.handleGlanceClick(msg)
	case PageReleases:
		return m.handleReleasesClick(msg)
	}

	if index, ok := m.treeRowAt(msg.X, msg.Y); ok {
		m.focus = FocusTree
		m.tree.Select(index)
		rows := m.tree.Rows()
		markX := 4 + 2*rows[index].Depth
		if title, ok := m.tree.TitleLine(index); ok &&
			msg.Y-2 == title && (msg.X == markX || msg.X == markX+1) && rows[index].HasChildren {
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
	if !m.options.Mouse || m.tooSmall() || m.form.Open() || m.tree.Editing() || m.tree.FilterOpen() || m.keymap.IsOpen() || m.glance.Modal() || m.projectDrawerOpen() {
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
	switch m.page {
	case PageGlance:
		return m.handleGlanceWheel(msg)
	case PageReleases:
		return m.handleReleasesWheel(msg)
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

// handleGlanceClick selects a queue row, switches a tab, or opens the already
// selected row.
func (m Model) handleGlanceClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	y := msg.Y - 1
	if y < 0 {
		return m, nil
	}
	kind, index, tab, ok := m.glance.Hit(msg.X, y)
	if !ok {
		return m, nil
	}
	if tab {
		m.glance.FocusKind(kind)
		m.relayout()
		return m, nil
	}
	previous := m.glance.Index(kind)
	changed := m.glance.SelectRow(kind, index)
	m.relayout()
	if !changed && previous == index {
		return m, m.openGlanceSelection()
	}
	return m, nil
}

// handleGlanceWheel moves the hovered queue's selection.
func (m Model) handleGlanceWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	y := msg.Y - 1
	if y < 0 {
		return m, nil
	}
	kind, _, tab, ok := m.glance.Hit(msg.X, y)
	if !ok || tab {
		return m, nil
	}
	if kind != m.glance.Focus() {
		m.glance.FocusKind(kind)
	}
	switch msg.Button {
	case tea.MouseWheelDown:
		m.glance.Move(1)
	case tea.MouseWheelUp:
		m.glance.Move(-1)
	}
	m.relayout()
	return m, nil
}

// handleReleasesClick focuses the register or the detail and selects a row.
func (m Model) handleReleasesClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	y := msg.Y - 1
	if y < 0 {
		return m, nil
	}
	row, list, ok := m.releases.Hit(msg.X, y)
	if !ok {
		return m, nil
	}
	if list {
		m.focus = FocusReleaseList
		m.releases.SelectIndex(row)
	} else {
		m.focus = FocusReleaseDetail
	}
	m.relayout()
	return m, nil
}

// handleReleasesWheel moves the register or scrolls the detail.
func (m Model) handleReleasesWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	y := msg.Y - 1
	if y < 0 {
		return m, nil
	}
	_, list, ok := m.releases.Hit(msg.X, y)
	if !ok {
		return m, nil
	}
	if list {
		m.focus = FocusReleaseList
		switch msg.Button {
		case tea.MouseWheelDown:
			m.releases.Move(1)
		case tea.MouseWheelUp:
			m.releases.Move(-1)
		}
	} else {
		m.focus = FocusReleaseDetail
		switch msg.Button {
		case tea.MouseWheelDown:
			m.releases.ScrollDetail(3)
		case tea.MouseWheelUp:
			m.releases.ScrollDetail(-3)
		}
	}
	m.relayout()
	return m, nil
}
