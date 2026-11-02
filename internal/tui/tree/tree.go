// Package tree renders and drives the task tree: its rows, selection,
// collapse state, live search filter, and the idle-claim rail.
package tree

import (
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/theme"
)

const (
	// tileCompactRows is a tile without the folio row: top edge, title, claim,
	// bottom edge. tileFolioRows adds the folio row with the record's fields.
	// maxTileInset caps how far a nested tile steps in, and minTileWidth stops
	// the frame before the ID and claim mark lose their room.
	tileCompactRows = 4
	tileFolioRows   = 5
	maxTileInset    = 8
	minTileWidth    = 24

	// railFloor is the shortest delay the idle meter normalises against.
	railFloor = 15 * time.Minute
)

// Row is one visible line in the task tree.
type Row struct {
	Task        task.Task
	Depth       int
	HasChildren bool
}

// Idle is how long one open claim has gone without movement, drawn on the
// shared rail as a delay.
type Idle struct {
	Start  time.Time
	End    time.Time
	Status task.Status
}

// Model is the task tree component: it owns the visible rows, the selection,
// the collapse markers, and the search filter.
type Model struct {
	styles theme.Styles
	keys   keys.Map
	now    func() time.Time

	tasks     []task.Task
	rows      []Row
	collapsed map[core.TaskID]bool
	expanded  map[core.TaskID]bool

	filter      filterSet
	filtering   bool
	facetMode   facet
	facetOpen   bool
	facetCursor int
	matched     int
	self        string

	selected int
	offset   int
	query    string
	editing  bool

	width     int
	height    int
	railWidth int

	focused bool
	loaded  bool
	loadErr error
}

// New builds an empty tree.
func New(styles theme.Styles, binds keys.Map, now func() time.Time) Model {
	return Model{
		styles:    styles,
		keys:      binds,
		now:       now,
		collapsed: make(map[core.TaskID]bool),
		expanded:  make(map[core.TaskID]bool),
		selected:  -1,
	}
}

// SetStyles swaps the style tokens after the terminal reported its ground.
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
}

// SetLoadState records whether the ledger load finished and whether it failed.
func (m *Model) SetLoadState(loaded bool, err error) {
	m.loaded = loaded
	m.loadErr = err
}

// SetTasks replaces the ledger snapshot and rebuilds the visible rows, keeping
// the selected task when it is still visible.
func (m *Model) SetTasks(tasks []task.Task) {
	m.tasks = tasks
	m.pruneFilters()
	m.rebuild()
}

// pruneFilters drops release values the ledger no longer offers, so a deleted
// milestone cannot leave the tree filtered to nothing.
func (m *Model) pruneFilters() {
	if len(m.filter.releases) == 0 {
		return
	}
	offered := make(map[string]bool, len(m.filter.releases))
	for _, option := range facetOptions(facetRelease, m.tasks) {
		offered[option.key] = true
	}
	for key := range m.filter.releases {
		if !offered[key] {
			delete(m.filter.releases, key)
		}
	}
	if len(m.filter.releases) == 0 {
		m.filter.releases = nil
	}
}

// SetFocus records whether the tree owns the keyboard.
func (m *Model) SetFocus(focused bool) {
	m.focused = focused
}

// SetGeometry sets the card's text area and the rail's width.
func (m *Model) SetGeometry(contentWidth, rows, railWidth int) {
	m.width = contentWidth
	m.height = rows
	m.railWidth = railWidth
	m.ensureVisible()
}

// tileRows is the height of one tile at the current card size. The folio row
// yields when keeping it would cost the floor its two-tile view.
func (m *Model) tileRows() int {
	if max(0, m.height-m.StripRows()) >= 2*tileFolioRows {
		return tileFolioRows
	}
	return tileCompactRows
}

// Rows returns the visible rows in depth-first order.
func (m *Model) Rows() []Row {
	return m.rows
}

// Len is the number of visible rows.
func (m *Model) Len() int {
	return len(m.rows)
}

// Selected returns the selected task.
func (m *Model) Selected() (task.Task, bool) {
	if m.selected < 0 || m.selected >= len(m.rows) {
		return task.Task{}, false
	}
	return m.rows[m.selected].Task, true
}

// SelectedIndex is the row index of the selection, or -1.
func (m *Model) SelectedIndex() int {
	return m.selected
}

// SelectedID is the ID of the selected task, or zero.
func (m *Model) SelectedID() core.TaskID {
	if m.selected < 0 || m.selected >= len(m.rows) {
		return 0
	}
	return m.rows[m.selected].Task.ID
}

// Collapsed reports whether a task's children are hidden.
func (m *Model) Collapsed(id core.TaskID) bool {
	for _, t := range m.tasks {
		if t.ID == id {
			return m.collapsedNow(t)
		}
	}
	return m.collapsed[id]
}

// collapsedNow reports whether a task's children are hidden. A finished task
// starts folded so a completed subtree does not crowd the open work; an
// explicit expansion reopens it until the user folds it again.
func (m *Model) collapsedNow(t task.Task) bool {
	if m.collapsed[t.ID] {
		return true
	}
	return defaultCollapsed(t) && !m.expanded[t.ID]
}

// defaultCollapsed reports whether a task's children start hidden.
func defaultCollapsed(t task.Task) bool {
	return t.Status == task.StatusDone
}

// expand reveals the task's children.
func (m *Model) expand(t task.Task) {
	delete(m.collapsed, t.ID)
	if defaultCollapsed(t) {
		m.expanded[t.ID] = true
	}
}

// collapse hides the task's children.
func (m *Model) collapse(id core.TaskID) {
	m.collapsed[id] = true
	delete(m.expanded, id)
}

// Offset is the first visible row.
func (m *Model) Offset() int {
	return m.offset
}

// Select moves the selection to index and reports whether it changed.
func (m *Model) Select(index int) bool {
	if len(m.rows) == 0 {
		m.selected = -1
		return false
	}
	index = clamp(index, 0, len(m.rows)-1)
	changed := index != m.selected
	m.selected = index
	m.ensureVisible()
	return changed
}

// SelectID moves the selection to the task with the given ID.
func (m *Model) SelectID(id core.TaskID) bool {
	for i, r := range m.rows {
		if r.Task.ID == id {
			return m.Select(i)
		}
	}
	return false
}

// Move selects the row delta places away from the current one.
func (m *Model) Move(delta int) bool {
	if m.selected < 0 || len(m.rows) == 0 {
		return false
	}
	return m.Select(m.selected + delta)
}

// MoveTo selects the row at index, clamped into range.
func (m *Model) MoveTo(index int) bool {
	if m.selected < 0 || len(m.rows) == 0 {
		return false
	}
	return m.Select(index)
}

// Toggle flips the collapse state of the selected row when it has children.
func (m *Model) Toggle() bool {
	if m.selected < 0 || len(m.rows) == 0 {
		return false
	}
	current := m.rows[m.selected]
	if !current.HasChildren {
		return false
	}
	if m.collapsedNow(current.Task) {
		m.expand(current.Task)
	} else {
		m.collapse(current.Task.ID)
	}
	m.rebuild()
	return true
}

// Fold collapses the selected row, or selects its parent when it is already a
// leaf or collapsed.
func (m *Model) Fold() bool {
	if m.selected < 0 || len(m.rows) == 0 {
		return false
	}
	current := m.rows[m.selected]
	if current.HasChildren && !m.collapsedNow(current.Task) {
		m.collapse(current.Task.ID)
		m.rebuild()
		return true
	}
	if current.Depth == 0 {
		return false
	}
	for i := m.selected - 1; i >= 0; i-- {
		if m.rows[i].Depth == current.Depth-1 {
			return m.Select(i)
		}
	}
	return false
}

// Unfold expands the selected row, or selects its first child when it is
// already a leaf or expanded.
func (m *Model) Unfold() bool {
	if m.selected < 0 || len(m.rows) == 0 {
		return false
	}
	current := m.rows[m.selected]
	if current.HasChildren && m.collapsedNow(current.Task) {
		m.expand(current.Task)
		m.rebuild()
		return true
	}
	next := m.selected + 1
	if next < len(m.rows) && m.rows[next].Depth == current.Depth+1 {
		return m.Select(next)
	}
	return false
}

// ExpandAncestors removes collapse markers on the path to id so a newly
// created or re-parented task is visible.
func (m *Model) ExpandAncestors(id core.TaskID) {
	byID := make(map[core.TaskID]task.Task, len(m.tasks))
	for _, t := range m.tasks {
		byID[t.ID] = t
	}
	for range m.tasks {
		t, ok := byID[id]
		if !ok || t.ParentID == nil {
			break
		}
		parent, ok := byID[*t.ParentID]
		if !ok {
			break
		}
		m.expand(parent)
		id = parent.ID
	}
	m.rebuild()
}

// rebuild applies the active search filter and rebuilds the visible tree while
// keeping the selected task when it is still visible.
func (m *Model) rebuild() {
	previous := m.SelectedID()
	visible := filter(m.tasks, m.query)
	if m.filter.active() {
		visible, m.matched = filterTasks(visible, m.filter, m.self, m.nowTime())
	} else {
		m.matched = len(visible)
	}
	var collapsed func(task.Task) bool
	if m.query == "" && !m.filter.active() {
		collapsed = m.collapsedNow
	}
	m.rows = flatten(visible, collapsed)
	m.selected = selectRow(m.rows, previous, m.selected)
	m.ensureVisible()
}

// ensureVisible scrolls the window so the selected row stays on screen.
func (m *Model) ensureVisible() {
	if m.selected < 0 {
		m.offset = 0
		return
	}
	rows, _ := m.Tiles()
	if m.selected < m.offset {
		m.offset = m.selected
	}
	if m.selected >= m.offset+rows {
		m.offset = m.selected - rows + 1
	}
	m.offset = clamp(m.offset, 0, max(0, len(m.rows)-rows))
}

func clamp(value, low, high int) int {
	if high < low {
		return low
	}
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}
