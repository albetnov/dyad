// Package inspector renders the selected record's case file and owns its eased
// scrolling.
package inspector

import (
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/theme"
)

// Model is the inspector component: it owns the loaded detail, the selection
// snapshot, the scroll window, and the action error line.
type Model struct {
	styles theme.Styles
	keys   keys.Map
	now    func() time.Time
	motion bool

	detail    bundle.Bundle
	detailErr error

	actionErr string

	selection    task.Task
	selectedID   core.TaskID
	hasSelection bool

	offset int
	target int

	width  int
	rows   int
	loaded bool

	// desc caches the rendered description until the text, width, or styles
	// change. doc caches the whole case file so a scroll tick only renders the
	// visible window instead of rebuilding every section.
	desc     descriptionCache
	doc      []string
	docReady bool
	docAt    time.Time
}

// descriptionCache holds the Markdown lines for the selected task.
type descriptionCache struct {
	text  string
	width int
	lines []string
}

// New builds an empty inspector.
func New(styles theme.Styles, binds keys.Map, motion bool, now func() time.Time) Model {
	return Model{styles: styles, keys: binds, motion: motion, now: now, rows: 1, width: 1}
}

// SetStyles swaps the style tokens after the terminal reported its ground.
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
	m.desc = descriptionCache{}
	m.invalidateDocument()
}

// SetLoaded records whether the ledger finished loading.
func (m *Model) SetLoaded(loaded bool) {
	if m.loaded == loaded {
		return
	}
	m.loaded = loaded
	m.invalidateDocument()
}

// SetSelection stores the selected record without touching the scroll window.
func (m *Model) SetSelection(t task.Task, ok bool) {
	m.selection = t
	m.hasSelection = ok
	if ok {
		m.selectedID = t.ID
	} else {
		m.selectedID = 0
	}
	m.invalidateDocument()
}

// Select stores the selected record; a different record resets the scroll
// window and the stale action error.
func (m *Model) Select(t task.Task, ok bool) {
	previous := m.selectedID
	m.SetSelection(t, ok)
	if ok && previous != t.ID {
		m.ResetScroll()
		m.actionErr = ""
	}
}

// SetDetail replaces the loaded detail and returns to the top of the case file.
func (m *Model) SetDetail(detail bundle.Bundle, err error) {
	m.detail = detail
	m.detailErr = err
	m.desc = descriptionCache{}
	m.invalidateDocument()
	m.ResetScroll()
}

// Detail is the loaded case file.
func (m *Model) Detail() bundle.Bundle {
	return m.detail
}

// SetActionError records or clears the last action failure.
func (m *Model) SetActionError(message string) {
	if m.actionErr == message {
		return
	}
	m.actionErr = message
	m.invalidateDocument()
}

// ActionError is the last action failure shown above the case file.
func (m *Model) ActionError() string {
	return m.actionErr
}

// SetGeometry sets the card's text area.
func (m *Model) SetGeometry(width, rows int) {
	width = max(1, width)
	if width != m.width {
		m.desc = descriptionCache{}
		m.invalidateDocument()
	}
	m.width = width
	m.rows = max(1, rows)
	m.offset = clamp(m.offset, 0, m.MaxOffset())
	m.target = clamp(m.target, 0, m.MaxOffset())
}

// Update applies one navigation key. It returns a command for symmetry with the
// other components; the inspector performs no I/O.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	switch {
	case key.Matches(press, m.keys.Up):
		m.Scroll(-1)
	case key.Matches(press, m.keys.Down):
		m.Scroll(1)
	case key.Matches(press, m.keys.PageUp):
		m.Scroll(-m.rows)
	case key.Matches(press, m.keys.PageDown):
		m.Scroll(m.rows)
	case key.Matches(press, m.keys.Top):
		m.Scroll(-m.MaxOffset())
	case key.Matches(press, m.keys.Bottom):
		m.Scroll(m.MaxOffset())
	}
	return nil
}

// Scroll moves the window by delta, clamped into the document. Without motion
// the window jumps; with it, the ticks ease it into place.
func (m *Model) Scroll(delta int) {
	m.target = clamp(m.target+delta, 0, m.MaxOffset())
	if !m.motion {
		m.offset = m.target
	}
}

// ResetScroll returns the window to the top of the case file.
func (m *Model) ResetScroll() {
	m.offset = 0
	m.target = 0
}

// Tick advances the eased scroll by one frame.
func (m *Model) Tick() {
	if m.target == m.offset {
		return
	}
	delta := m.target - m.offset
	step := max(1, abs(delta)/3)
	if delta > 0 {
		m.offset = min(m.target, m.offset+step)
		return
	}
	m.offset = max(m.target, m.offset-step)
}

// Scrolling reports whether the window is still easing into place.
func (m *Model) Scrolling() bool {
	return m.target != m.offset
}

// Offset is the first visible document line.
func (m *Model) Offset() int {
	return m.offset
}

// Target is the document line the window is easing towards.
func (m *Model) Target() int {
	return m.target
}

// MaxOffset is the largest offset the window can hold.
func (m *Model) MaxOffset() int {
	return max(0, len(m.document())-m.rows)
}

// invalidateDocument drops the cached case file; the next render rebuilds it.
func (m *Model) invalidateDocument() {
	m.docReady = false
}

func (m *Model) nowTime() time.Time {
	if m.now == nil {
		return time.Now()
	}
	return m.now()
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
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
