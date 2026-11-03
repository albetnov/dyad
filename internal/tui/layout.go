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
	m.tree.SetFocus(!m.form.Modal() && m.focus == FocusTree)
	m.inspect.SetGeometry(m.inspectorContentWidth(), m.paneRows)
	if m.form.Modal() {
		m.form.SetGeometry(m.modalContentWidth(), m.modalContentHeight())
	} else {
		m.form.SetGeometry(m.inspectorContentWidth(), m.paneRows)
	}
	m.drawer.SetGeometry(m.inspectorContentWidth(), m.paneRows)
	m.drawer.SetFocus(m.focus == FocusInspector)
	if m.projectDrawerOpen() {
		width, height := m.projectDrawerWidth(), m.projectDrawerHeight()
		m.drawer.SetGeometry(max(1, width-4), max(1, height-2))
		m.drawer.SetFocus(true)
	}
	m.finder.SetGeometry(m.inspectorContentWidth(), m.paneRows)
	m.finder.SetFocus(m.focus == FocusInspector)
	m.glance.SetGeometry(m.width, m.height)
	m.glance.SetActive(m.page == PageGlance && !m.form.Modal() && !m.projectDrawerOpen())
	m.releases.SetGeometry(m.width, m.bodyHeight())
	m.releases.SetFocus(m.page == PageReleases && m.focus == FocusReleaseList)
}

// maxModalWidth is the widest the task form grows; the desk stays visible
// around it instead of the form becoming a third full-width pane.
const maxModalWidth = 84

// modalWidth is the centered form card. Below 80 columns it keeps the deck's
// width for the form; above that the terminal keeps at least five cells of deck
// on each side. The card stops growing at 84 cells so long lines stay readable.
func (m Model) modalWidth() int {
	if m.narrow() {
		return clamp(m.width-4, 50, maxModalWidth)
	}
	return clamp(m.width-12, 50, maxModalWidth)
}

// modalHeight is the form card's full height, settled to what its fields
// actually use so the deck stays visible above and below at roomy sizes.
func (m Model) modalHeight() int {
	return m.modalContentHeight() + 2
}

// projectDrawerWidth is the centered attachment card over Glance. It stays
// narrower than the full page so the ledger remains visible behind it.
func (m Model) projectDrawerWidth() int {
	return clamp(m.width-8, 52, 104)
}

// projectDrawerHeight is the attachment card's height. It leaves one row of
// deck above and below and caps itself so the card never becomes the page.
func (m Model) projectDrawerHeight() int {
	return max(5, min(m.bodyHeight()-2, 28))
}

// modalContentHeight shrinks the body budget until the layout it would produce
// fits: a tall modal keeps its gaps and three-row textareas, a short one drops
// the gaps, and only a floor-sized modal scrolls.
func (m Model) modalContentHeight() int {
	budget := m.bodyHeight() - 2
	if m.bodyHeight() >= 21 {
		budget = m.bodyHeight() - 4
	}
	height := max(1, budget)
	for range 4 {
		want := m.form.ModalContentRows(height)
		if want <= 0 || want >= height {
			break
		}
		height = max(1, want)
	}
	return max(1, height)
}

// modalContentWidth is the text area inside the modal card.
func (m Model) modalContentWidth() int {
	return max(1, m.modalWidth()-4)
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
