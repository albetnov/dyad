// Package drawer renders the decision, question, attachment, and release
// drawers: the record list above a hairline and the selected record's detail
// below it.
package drawer

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/theme"
)

// Kind identifies the record list occupying the inspector.
type Kind int

const (
	// KindNone means no drawer is open.
	KindNone Kind = iota
	// KindDecisions lists the project's architectural decisions.
	KindDecisions
	// KindQuestions lists the project's open questions.
	KindQuestions
	// KindAttachments lists the selected task's stored files.
	KindAttachments
	// KindReleases lists the project's release milestones.
	KindReleases
)

// Model is the drawer component: it owns the open kind, the record snapshot it
// lists, the selection, and both scroll windows.
type Model struct {
	styles theme.Styles
	keys   keys.Map

	kind           Kind
	decisions      []decision.Decision
	questions      []question.Question
	attachments    []attachment.Attachment
	attachmentTask core.TaskID
	releases       []release.Detail
	tasks          []task.Task

	// armed marks a forced cut waiting for its confirming Enter.
	armed bool

	index  int
	offset int
	detail int

	loaded  bool
	loading bool
	err     error

	focus bool

	width int
	rows  int
}

// New builds a closed drawer.
func New(styles theme.Styles, binds keys.Map) Model {
	return Model{styles: styles, keys: binds, width: 1, rows: 1}
}

// SetStyles swaps the style tokens after the terminal reported its ground.
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
}

// SetFocus records whether the drawer owns the keyboard.
func (m *Model) SetFocus(focused bool) {
	m.focus = focused
}

// SetGeometry sets the card's text area.
func (m *Model) SetGeometry(width, rows int) {
	m.width = max(1, width)
	m.rows = max(1, rows)
}

// Toggle opens the drawer on kind, or closes it when it already shows that
// kind. It reports whether the drawer is now open.
func (m *Model) Toggle(kind Kind) bool {
	if m.kind == kind {
		m.Close()
		return false
	}
	m.kind = kind
	m.index = 0
	m.offset = 0
	m.detail = 0
	m.err = nil
	m.loading = false
	m.armed = false
	if kind != KindAttachments {
		m.attachments = nil
		m.attachmentTask = 0
	}
	return true
}

// Close drops the drawer, keeping the loaded records.
func (m *Model) Close() {
	m.kind = KindNone
	m.index = 0
	m.offset = 0
	m.detail = 0
	m.err = nil
	m.loading = false
	m.armed = false
}

// Open reports whether a drawer occupies the inspector.
func (m *Model) Open() bool {
	return m.kind != KindNone
}

// Kind is the record list currently open.
func (m *Model) Kind() Kind {
	return m.kind
}

// SetRecords replaces the listed records.
func (m *Model) SetRecords(decisions []decision.Decision, questions []question.Question) {
	m.loading = false
	m.err = nil
	m.loaded = true
	m.decisions = decisions
	m.questions = questions
	m.detail = 0
	m.index = clamp(m.index, 0, max(0, m.Len()-1))
	m.ensureVisible()
}

// SetAttachments replaces the file list for a selected task.
func (m *Model) SetAttachments(taskID core.TaskID, attachments []attachment.Attachment) {
	m.attachmentTask = taskID
	m.attachments = attachments
	m.loading = false
	m.err = nil
	m.loaded = true
	m.detail = 0
	m.index = clamp(m.index, 0, max(0, m.Len()-1))
	m.ensureVisible()
}

// SetAttachmentsLoading marks a task's files as waiting for its bundle.
func (m *Model) SetAttachmentsLoading(taskID core.TaskID) {
	m.attachmentTask = taskID
	m.attachments = nil
	m.loading = true
	m.loaded = false
	m.err = nil
	m.index = 0
	m.offset = 0
	m.detail = 0
}

// SetReleases replaces the release list, keeping the selected release when it
// is still present after sorting.
func (m *Model) SetReleases(releases []release.Detail) {
	selected := core.ReleaseID(0)
	if current, ok := m.SelectedRelease(); ok {
		selected = current.Release.ID
	}
	m.releases = releases
	m.loading = false
	m.err = nil
	m.loaded = true
	m.armed = false
	m.detail = 0
	m.index = clamp(m.index, 0, max(0, m.Len()-1))
	if selected.Valid() {
		for i, item := range releases {
			if item.Release.ID == selected {
				m.index = i
				break
			}
		}
	}
	m.ensureVisible()
}

// SetTasks replaces the task snapshot used to show a release's work set.
func (m *Model) SetTasks(tasks []task.Task) {
	m.tasks = tasks
}

// SetCutArmed marks whether a forced cut is waiting for confirmation.
func (m *Model) SetCutArmed(armed bool) {
	m.armed = armed
}

// CutArmed reports whether a forced cut is waiting for confirmation.
func (m *Model) CutArmed() bool {
	return m.armed
}

// SelectedRelease returns the selected release and its blockers.
func (m *Model) SelectedRelease() (release.Detail, bool) {
	if m.kind != KindReleases || m.index < 0 || m.index >= len(m.releases) {
		return release.Detail{}, false
	}
	return m.releases[m.index], true
}

// AttachmentTask is the task whose files the drawer lists, or zero.
func (m *Model) AttachmentTask() core.TaskID {
	return m.attachmentTask
}

// SetLoading marks the list as waiting for the catalog.
func (m *Model) SetLoading() {
	m.loading = true
	m.err = nil
}

// SetError records a catalog failure.
func (m *Model) SetError(err error) {
	m.loading = false
	m.err = err
}

// Loaded reports whether the catalog has answered once.
func (m *Model) Loaded() bool {
	return m.loaded
}

// Len is the number of records the open list holds.
func (m *Model) Len() int {
	switch m.kind {
	case KindDecisions:
		return len(m.decisions)
	case KindQuestions:
		return len(m.questions)
	case KindAttachments:
		return len(m.attachments)
	case KindReleases:
		return len(m.releases)
	default:
		return 0
	}
}

// Index is the selected record.
func (m *Model) Index() int {
	return m.index
}

// Move selects the record delta places away from the current one.
func (m *Model) Move(delta int) {
	m.moveTo(m.index + delta)
}

// Update applies one navigation key. It returns a command for symmetry with the
// other components; the drawer performs no I/O.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	switch {
	case key.Matches(press, m.keys.Up):
		m.Move(-1)
	case key.Matches(press, m.keys.Down):
		m.Move(1)
	case key.Matches(press, m.keys.PageUp):
		m.scrollDetail(-3)
	case key.Matches(press, m.keys.PageDown):
		m.scrollDetail(3)
	case key.Matches(press, m.keys.Top):
		m.moveTo(0)
	case key.Matches(press, m.keys.Bottom):
		m.moveTo(m.Len() - 1)
	}
	return nil
}

func (m *Model) moveTo(index int) {
	length := m.Len()
	if length == 0 {
		m.index = 0
		m.offset = 0
		return
	}
	next := clamp(index, 0, length-1)
	if next != m.index {
		m.detail = 0
		m.armed = false
	}
	m.index = next
	m.ensureVisible()
}

// scrollDetail moves the detail half independently of the record list.
func (m *Model) scrollDetail(delta int) {
	height := m.detailRows()
	content := len(m.detailLines(m.width))
	maximum := max(0, content-height)
	m.detail = clamp(m.detail+delta, 0, maximum)
}

func (m *Model) ensureVisible() {
	_, rows := m.window()
	if m.index < m.offset {
		m.offset = m.index
	}
	if m.index >= m.offset+rows {
		m.offset = m.index - rows + 1
	}
	m.offset = clamp(m.offset, 0, max(0, m.Len()-rows))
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
