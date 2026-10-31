package tui

import (
	"context"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/task"
)

// Focus identifies the pane that owns navigation keys.
type Focus int

const (
	// FocusTree gives navigation keys to the task tree.
	FocusTree Focus = iota
	// FocusInspector gives navigation keys to the task inspector.
	FocusInspector
)

const (
	// minWidth and minHeight are the smallest terminal the shell renders.
	minWidth  = 60
	minHeight = 12

	// narrowWidth is the width below which the panes collapse to one.
	narrowWidth = 80

	// railMinWidth is the width at which the claim rail earns its cells, and
	// railCells is how many it takes.
	railMinWidth = 88
	railCells    = 16
	railNarrow   = 10
	railFloor    = 15 * time.Minute

	// tickInterval is the animation frame interval.
	tickInterval = 80 * time.Millisecond
)

// tickMsg advances the spinner and eased scrolling.
type tickMsg struct{}

type loadedMsg struct {
	project project.Project
	tasks   []task.Task
	err     error
}

type detailMsg struct {
	taskID core.TaskID
	detail bundle.Bundle
	err    error
}

// spinnerFrames is the Braille spinner shown while a refresh is in flight.
var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// idleSpan is how long an open claim has gone without movement, drawn on the
// shared rail as a delay.
type idleSpan struct {
	start  time.Time
	end    time.Time
	status task.Status
}

// Model is the root Bubble Tea model.
type Model struct {
	ctx     context.Context
	loader  Loader
	options Options
	keys    KeyMap
	styles  Styles
	now     func() time.Time
	light   bool

	width, height int
	treeWidth     int
	paneRows      int

	project project.Project
	tasks   []task.Task
	rows    []row

	selected   int
	selectedID core.TaskID
	collapsed  map[core.TaskID]bool
	treeOffset int

	detail          bundle.Bundle
	detailErr       error
	inspectorOffset int

	focus   Focus
	loaded  bool
	loadErr error

	refreshing   bool
	spinnerFrame int
	scrollTarget int
	animating    bool
}

// New builds the root model. The caller sends it to tea.NewProgram or drives
// Update directly in tests.
func New(ctx context.Context, loader Loader, options Options) Model {
	now := options.Now
	if now == nil {
		now = time.Now
	}
	return Model{
		ctx:        ctx,
		loader:     loader,
		options:    options,
		keys:       defaultKeyMap(),
		styles:     newStyles(options.Color, false),
		now:        now,
		collapsed:  make(map[core.TaskID]bool),
		selected:   -1,
		refreshing: true,
	}
}

// Init loads the project, arms the animation ticks, and asks the terminal for
// its background so the palette can adapt.
func (m Model) Init() tea.Cmd {
	load := m.loadCmd()
	tickCmd := m.startTicks()
	return tea.Batch(load, tickCmd, tea.RequestBackgroundColor)
}

// Update is a pure state transition.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.relayout()
		return m, nil
	case tea.BackgroundColorMsg:
		m.light = !msg.IsDark()
		m.styles = newStyles(m.options.Color, m.light)
		return m, nil
	case loadedMsg:
		cmd := m.applyLoaded(msg)
		return m, cmd
	case detailMsg:
		if msg.taskID != m.selectedID {
			return m, nil
		}
		m.detail = msg.detail
		m.detailErr = msg.err
		m.inspectorOffset = 0
		m.scrollTarget = 0
		return m, nil
	case tea.MouseClickMsg:
		return m.handleMouseClick(msg)
	case tea.MouseWheelMsg:
		return m.handleMouseWheel(msg)
	case tickMsg:
		cmd := m.handleTick()
		return m, cmd
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	default:
		return m, nil
	}
}

// View renders the shell.
func (m Model) View() tea.View {
	view := tea.View{
		Content:     m.render(),
		AltScreen:   true,
		WindowTitle: "dyad",
	}
	if m.options.Mouse {
		view.MouseMode = tea.MouseModeCellMotion
	}
	return view
}

func (m *Model) applyLoaded(msg loadedMsg) tea.Cmd {
	m.loaded = true
	m.refreshing = false
	if msg.err != nil {
		m.loadErr = msg.err
		return nil
	}
	m.loadErr = nil
	m.project = msg.project
	m.tasks = msg.tasks
	m.rows = flattenTasks(m.tasks, m.collapsed)
	m.selected = selectRow(m.rows, m.selectedID, m.selected)
	if m.selected >= 0 {
		m.selectedID = m.rows[m.selected].Task.ID
	} else {
		m.selectedID = 0
	}
	m.relayout()
	return m.detailCmd()
}

func (m Model) loadCmd() tea.Cmd {
	loader, ctx := m.loader, m.ctx
	return func() tea.Msg {
		proj, tasks, err := loader.Load(ctx)
		return loadedMsg{project: proj, tasks: tasks, err: err}
	}
}

func (m Model) detailCmd() tea.Cmd {
	if !m.selectedID.Valid() {
		return nil
	}
	loader, ctx, id := m.loader, m.ctx, m.selectedID
	return func() tea.Msg {
		detail, err := loader.Detail(ctx, id)
		return detailMsg{taskID: id, detail: detail, err: err}
	}
}

func (m *Model) startTicks() tea.Cmd {
	if !m.options.Motion || m.animating || !m.needsTicks() {
		return nil
	}
	m.animating = true
	return tick()
}

func tick() tea.Cmd {
	return tea.Tick(tickInterval, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m Model) needsTicks() bool {
	return m.refreshing || m.scrollTarget != m.inspectorOffset
}

func (m *Model) handleTick() tea.Cmd {
	m.spinnerFrame++
	if m.scrollTarget != m.inspectorOffset {
		delta := m.scrollTarget - m.inspectorOffset
		step := max(1, abs(delta)/3)
		if delta > 0 {
			m.inspectorOffset = min(m.scrollTarget, m.inspectorOffset+step)
		} else {
			m.inspectorOffset = max(m.scrollTarget, m.inspectorOffset-step)
		}
	}
	m.animating = false
	return m.startTicks()
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.keys.Quit):
		cmd := m.applyAction(actionQuit)
		return m, cmd
	case key.Matches(msg, m.keys.Refresh):
		cmd := m.applyAction(actionRefresh)
		return m, cmd
	case key.Matches(msg, m.keys.Pane):
		cmd := m.applyAction(actionPane)
		return m, cmd
	case key.Matches(msg, m.keys.Back):
		if m.narrow() && m.focus == FocusInspector {
			m.focus = FocusTree
			m.relayout()
		}
		return m, nil
	}

	if m.focus == FocusInspector {
		switch {
		case key.Matches(msg, m.keys.Up):
			m.scrollInspector(-1)
		case key.Matches(msg, m.keys.Down):
			m.scrollInspector(1)
		case key.Matches(msg, m.keys.PageUp):
			m.scrollInspector(-m.paneRows)
		case key.Matches(msg, m.keys.PageDown):
			m.scrollInspector(m.paneRows)
		case key.Matches(msg, m.keys.Top):
			m.scrollInspector(-m.maxInspectorOffset())
		case key.Matches(msg, m.keys.Bottom):
			m.scrollInspector(m.maxInspectorOffset())
		default:
			return m, nil
		}
		tickCmd := m.startTicks()
		return m, tickCmd
	}

	var cmd tea.Cmd
	switch {
	case key.Matches(msg, m.keys.Up):
		cmd = m.move(-1)
	case key.Matches(msg, m.keys.Down):
		cmd = m.move(1)
	case key.Matches(msg, m.keys.Fold):
		cmd = m.fold()
	case key.Matches(msg, m.keys.Unfold):
		cmd = m.unfold()
	case key.Matches(msg, m.keys.Toggle):
		cmd = m.toggle()
	case key.Matches(msg, m.keys.Top):
		cmd = m.moveTo(0)
	case key.Matches(msg, m.keys.Bottom):
		cmd = m.moveTo(len(m.rows) - 1)
	}
	return m, cmd
}

// move selects the row delta places away from the current one.
func (m *Model) move(delta int) tea.Cmd {
	if m.selected < 0 || len(m.rows) == 0 {
		return nil
	}
	if !m.selectIndex(m.selected + delta) {
		return nil
	}
	return m.detailCmd()
}

// moveTo selects the row at index, clamped into range.
func (m *Model) moveTo(index int) tea.Cmd {
	if m.selected < 0 || len(m.rows) == 0 {
		return nil
	}
	if !m.selectIndex(index) {
		return nil
	}
	return m.detailCmd()
}

// selectIndex selects index and reports whether the selected task changed.
func (m *Model) selectIndex(index int) bool {
	if len(m.rows) == 0 {
		m.selected = -1
		return false
	}
	index = clamp(index, 0, len(m.rows)-1)
	changed := index != m.selected
	m.selected = index
	m.selectedID = m.rows[index].Task.ID
	if changed {
		m.inspectorOffset = 0
		m.scrollTarget = 0
	}
	m.ensureTreeVisible()
	return changed
}

// toggle flips the collapse state of the selected row when it has children.
func (m *Model) toggle() tea.Cmd {
	if m.selected < 0 || len(m.rows) == 0 {
		return nil
	}
	current := m.rows[m.selected]
	if !current.HasChildren {
		return nil
	}
	m.collapsed[current.Task.ID] = !m.collapsed[current.Task.ID]
	m.reflatten()
	return nil
}

// fold collapses the selected row, or selects its parent when it is already a
// leaf or collapsed.
func (m *Model) fold() tea.Cmd {
	if m.selected < 0 || len(m.rows) == 0 {
		return nil
	}
	current := m.rows[m.selected]
	if current.HasChildren && !m.collapsed[current.Task.ID] {
		m.collapsed[current.Task.ID] = true
		m.reflatten()
		return nil
	}
	if current.Depth == 0 {
		return nil
	}
	for i := m.selected - 1; i >= 0; i-- {
		if m.rows[i].Depth == current.Depth-1 {
			m.selectIndex(i)
			return nil
		}
	}
	return nil
}

// unfold expands the selected row, or selects its first child when it is
// already a leaf or expanded.
func (m *Model) unfold() tea.Cmd {
	if m.selected < 0 || len(m.rows) == 0 {
		return nil
	}
	current := m.rows[m.selected]
	if current.HasChildren && m.collapsed[current.Task.ID] {
		delete(m.collapsed, current.Task.ID)
		m.reflatten()
		return nil
	}
	next := m.selected + 1
	if next < len(m.rows) && m.rows[next].Depth == current.Depth+1 {
		m.selectIndex(next)
	}
	return nil
}

// reflatten rebuilds the visible rows after a tree mutation, keeping the
// selected task when it is still visible.
func (m *Model) reflatten() {
	m.rows = flattenTasks(m.tasks, m.collapsed)
	m.selected = selectRow(m.rows, m.selectedID, m.selected)
	if m.selected >= 0 {
		m.selectedID = m.rows[m.selected].Task.ID
	}
	m.ensureTreeVisible()
}

func (m *Model) scrollInspector(delta int) {
	m.scrollTarget = clamp(m.scrollTarget+delta, 0, m.maxInspectorOffset())
	if !m.options.Motion {
		m.inspectorOffset = m.scrollTarget
	}
}

func (m *Model) relayout() {
	m.paneRows = max(1, m.height-4)
	if m.railWidth() > 0 {
		m.treeWidth = clamp(m.width*45/100, 44, 64)
	} else {
		m.treeWidth = clamp(m.width*2/5, 28, 40)
	}
	m.ensureTreeVisible()
	m.inspectorOffset = clamp(m.inspectorOffset, 0, m.maxInspectorOffset())
}

func (m Model) narrow() bool {
	return m.width < narrowWidth
}

// tooSmall reports whether the terminal cannot hold the smallest usable shell.
func (m Model) tooSmall() bool {
	return m.width < minWidth || m.height < minHeight
}

func (m Model) inspectorWidth() int {
	return m.width - m.treeWidth - 2
}

// railWidth is the claim rail's share of the tree pane; it disappears before
// titles lose their room, and when no open claim is waiting.
func (m Model) railWidth() int {
	if m.narrow() || m.width < railMinWidth || len(m.idleSpans()) == 0 {
		return 0
	}
	if m.width >= 100 {
		return railCells
	}
	return railNarrow
}

func (m Model) maxInspectorOffset() int {
	return max(0, len(m.inspectorContent(m.inspectorWidth()))-m.inspectorRows())
}

// inspectorRows is the number of scrollable inspector lines; the record
// heading stays pinned above them.
func (m Model) inspectorRows() int {
	return max(1, m.paneRows-1)
}

// treeRows is the number of task rows the tree pane can show below its scale
// header.
func (m Model) treeRows() int {
	return max(1, m.paneRows-1)
}

func (m *Model) ensureTreeVisible() {
	if m.selected < 0 {
		m.treeOffset = 0
		return
	}
	rows := m.treeRows()
	if m.selected < m.treeOffset {
		m.treeOffset = m.selected
	}
	if m.selected >= m.treeOffset+rows {
		m.treeOffset = m.selected - rows + 1
	}
	m.treeOffset = clamp(m.treeOffset, 0, max(0, len(m.rows)-rows))
}

// nowTime reads the injected clock.
func (m Model) nowTime() time.Time {
	if m.now == nil {
		return time.Now()
	}
	return m.now()
}

// inFlight counts tasks currently being worked.
func (m Model) inFlight() int {
	count := 0
	for _, t := range m.tasks {
		if t.Status == task.StatusInProgress {
			count++
		}
	}
	return count
}

// held counts tasks waiting on the human: blocked or awaiting review.
func (m Model) held() int {
	count := 0
	for _, t := range m.tasks {
		if t.Status == task.StatusBlocked || t.Status == task.StatusAwaitingReview {
			count++
		}
	}
	return count
}

// idleSpans returns the time each open claim has waited without movement. Done
// and cancelled records have nothing to watch, so they carry no bar.
func (m Model) idleSpans() map[core.TaskID]idleSpan {
	now := m.nowTime()
	spans := make(map[core.TaskID]idleSpan, len(m.tasks))
	for _, t := range m.tasks {
		switch t.Status {
		case task.StatusInProgress, task.StatusAwaitingReview, task.StatusBlocked:
		default:
			continue
		}
		last := t.UpdatedAt
		if t.ClaimedAt != nil && last.Before(*t.ClaimedAt) {
			last = *t.ClaimedAt
		}
		if last.IsZero() {
			last = now
		}
		if now.Before(last) {
			last = now
		}
		spans[t.ID] = idleSpan{start: last, end: now, status: t.Status}
	}
	return spans
}

// railSpan returns the longest delay the rail normalises against.
func (m Model) railSpan() time.Duration {
	span := time.Duration(0)
	for _, idle := range m.idleSpans() {
		if idle.end.Sub(idle.start) > span {
			span = idle.end.Sub(idle.start)
		}
	}
	if span < railFloor {
		span = railFloor
	}
	return span
}

// freshness is the time since the newest movement on the ledger.
func (m Model) freshness() string {
	var latest time.Time
	for _, t := range m.tasks {
		if t.UpdatedAt.After(latest) {
			latest = t.UpdatedAt
		}
	}
	if latest.IsZero() {
		return ""
	}
	age := m.nowTime().Sub(latest)
	if age < time.Minute {
		return "updated just now"
	}
	return "updated " + formatSpan(age) + " ago"
}

// applyAction runs an action shared by the keyboard and the footer hints.
func (m *Model) applyAction(a action) tea.Cmd {
	switch a {
	case actionQuit:
		return tea.Quit
	case actionPane:
		if m.focus == FocusTree {
			m.focus = FocusInspector
		} else {
			m.focus = FocusTree
		}
		m.relayout()
		return nil
	case actionRefresh:
		m.refreshing = true
		load := m.loadCmd()
		tickCmd := m.startTicks()
		return tea.Batch(load, tickCmd)
	default:
		return nil
	}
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

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// idWidth is the width shared by task IDs in the tree.
func (m Model) idWidth() int {
	width := 0
	for _, t := range m.tasks {
		width = max(width, lipgloss.Width(t.ID.String()))
	}
	return clamp(width, 5, 7)
}

// formatDuration renders a span as a timetable figure.
func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Hour:
		return fmtClock(int(d.Minutes()), int(d.Seconds())%60)
	case d < 24*time.Hour:
		return fmtHours(int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmtDays(int(d.Hours())/24, int(d.Hours())%24)
	}
}

func fmtClock(minutes, seconds int) string {
	return twoDigits(minutes) + ":" + twoDigits(seconds)
}

func fmtHours(hours, minutes int) string {
	return twoDigits(hours) + "h" + twoDigits(minutes)
}

func fmtDays(days, hours int) string {
	return twoDigits(days) + "d" + twoDigits(hours)
}

func twoDigits(value int) string {
	if value < 10 {
		return "0" + string(rune('0'+value))
	}
	return string(rune('0'+value/10)) + string(rune('0'+value%10))
}
