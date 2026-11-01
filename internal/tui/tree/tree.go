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
	// tileRows is the height of one task tile: top edge, title, claim, bottom
	// edge. tileGap separates consecutive tiles, and yields when it would cost
	// a whole tile. maxTileInset caps how far a nested tile steps in, and
	// minTileWidth stops the frame before the ID and claim mark lose their
	// room.
	tileRows     = 4
	tileGap      = 1
	maxTileInset = 8
	minTileWidth = 24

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
	m.rebuild()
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
	return m.collapsed[id]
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
	m.collapsed[current.Task.ID] = !m.collapsed[current.Task.ID]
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
	if current.HasChildren && !m.collapsed[current.Task.ID] {
		m.collapsed[current.Task.ID] = true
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
	if current.HasChildren && m.collapsed[current.Task.ID] {
		delete(m.collapsed, current.Task.ID)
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
		delete(m.collapsed, *t.ParentID)
		id = *t.ParentID
	}
	m.rebuild()
}

// rebuild applies the active search filter and rebuilds the visible tree while
// keeping the selected task when it is still visible.
func (m *Model) rebuild() {
	previous := m.SelectedID()
	visible := m.tasks
	collapsed := m.collapsed
	if m.query != "" {
		visible = filter(m.tasks, m.query)
		collapsed = nil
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
