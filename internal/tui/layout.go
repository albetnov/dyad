package tui

const (
	// minWidth and minHeight are the smallest terminal the shell renders.
	minWidth  = 60
	minHeight = 12

	// narrowWidth is the width below which the panes collapse to one.
	narrowWidth = 80

	// railMinWidth is the width at which the idle meter earns its cells,
	// railCells is its full width, and railNarrow is its reduced width.
	railMinWidth = 88
	railCells    = 10
	railNarrow   = 8
)

func (m *Model) relayout() {
	m.paneRows = max(1, m.height-4)
	if m.narrow() {
		m.treeWidth = m.width
	} else {
		m.treeWidth = clamp(m.width*40/100, 30, 50)
	}
	m.tree.SetGeometry(m.treeContentWidth(), m.paneRows, m.railWidth())
	m.tree.SetFocus(m.focus == FocusTree)
	m.inspect.SetGeometry(m.inspectorContentWidth(), m.paneRows)
	m.form.SetGeometry(m.inspectorContentWidth(), m.paneRows)
	m.drawer.SetGeometry(m.inspectorContentWidth(), m.paneRows)
	m.drawer.SetFocus(m.focus == FocusInspector)
}

func (m Model) narrow() bool {
	return m.width < narrowWidth
}

// tooSmall reports whether the terminal cannot hold the smallest usable shell.
func (m Model) tooSmall() bool {
	return m.width < minWidth || m.height < minHeight
}

// bodyHeight is the row budget of the card deck between the header bar and the
// footer hints.
func (m Model) bodyHeight() int {
	return m.paneRows + 2
}

func (m Model) inspectorWidth() int {
	if m.narrow() {
		return m.width
	}
	return m.width - m.treeWidth - 1
}

// treeContentWidth is the text area inside the tree card.
func (m Model) treeContentWidth() int {
	return max(1, m.treeWidth-4)
}

// inspectorContentWidth is the text area inside the inspector card.
func (m Model) inspectorContentWidth() int {
	return max(1, m.inspectorWidth()-4)
}

// railWidth is the idle meter's share of the tree card; it disappears before
// titles lose their room, and when no open claim is waiting.
func (m Model) railWidth() int {
	if m.narrow() || m.width < railMinWidth || !m.tree.HasOpenClaims() {
		return 0
	}
	if m.width >= 100 {
		return railCells
	}
	return railNarrow
}
