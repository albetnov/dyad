// Package finder owns the cross-project full-text search card: the query
// strip, the ranked result list, and the selected result's snippet.
package finder

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/search"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/theme"
)

// Model is the finder card. It performs no I/O; the root model runs the search
// command and hands the results back.
type Model struct {
	styles theme.Styles
	keys   keys.Map

	open bool

	query   string
	results []search.Result
	index   int
	offset  int
	detail  int

	loading bool
	err     error
	notice  string

	focus bool

	width int
	rows  int
}

// New builds a closed finder.
func New(styles theme.Styles, binds keys.Map) Model {
	return Model{styles: styles, keys: binds, width: 1, rows: 1}
}

// SetStyles swaps the style tokens after the terminal reported its ground.
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
}

// SetFocus records whether the finder owns the keyboard.
func (m *Model) SetFocus(focused bool) {
	m.focus = focused
}

// SetGeometry sets the card's text area.
func (m *Model) SetGeometry(width, rows int) {
	m.width = max(1, width)
	m.rows = max(1, rows)
	m.clampWindows()
}

// Open clears the previous session and shows the card.
func (m *Model) Open() {
	m.open = true
	m.query = ""
	m.results = nil
	m.index = 0
	m.offset = 0
	m.detail = 0
	m.loading = false
	m.err = nil
	m.notice = ""
}

// Close hides the card but keeps the typed query for a quick reopen.
func (m *Model) Close() {
	m.open = false
	m.loading = false
	m.err = nil
	m.notice = ""
}

// IsOpen reports whether the finder occupies the inspector.
func (m *Model) IsOpen() bool {
	return m.open
}

// Query is the text currently typed into the finder.
func (m *Model) Query() string {
	return m.query
}

// SetLoading clears the previous result set while a new query is in flight.
func (m *Model) SetLoading() {
	m.loading = true
	m.err = nil
	m.notice = ""
	m.results = nil
	m.index = 0
	m.offset = 0
	m.detail = 0
	m.clampWindows()
}

// SetResults replaces the result list after a successful query.
func (m *Model) SetResults(results []search.Result) {
	m.loading = false
	m.err = nil
	m.results = results
	m.index = 0
	m.offset = 0
	m.detail = 0
	m.clampWindows()
}

// SetError records a failed query.
func (m *Model) SetError(err error) {
	m.loading = false
	m.err = err
	m.results = nil
	m.index = 0
	m.offset = 0
	m.detail = 0
	m.clampWindows()
}

// SetNotice records why the selected result did not open.
func (m *Model) SetNotice(text string) {
	m.notice = text
}

// Insert appends pasted text and reports whether the query changed.
func (m *Model) Insert(text string) bool {
	text = strings.NewReplacer("\r", " ", "\n", " ").Replace(text)
	if text == "" {
		return false
	}
	m.query += text
	m.notice = ""
	return true
}

// Notice is the explanation shown when a result could not open.
func (m *Model) Notice() string {
	return m.notice
}

// Reset clears the result list when the query becomes empty.
func (m *Model) Reset() {
	m.loading = false
	m.err = nil
	m.notice = ""
	m.results = nil
	m.index = 0
	m.offset = 0
	m.detail = 0
}

// Len is the number of results held.
func (m *Model) Len() int {
	return len(m.results)
}

// Selected returns the result under the selection.
func (m *Model) Selected() (search.Result, bool) {
	if m.index < 0 || m.index >= len(m.results) {
		return search.Result{}, false
	}
	return m.results[m.index], true
}

// Move selects the result delta places away from the current one.
func (m *Model) Move(delta int) {
	if len(m.results) == 0 {
		return
	}
	next := clamp(m.index+delta, 0, len(m.results)-1)
	if next != m.index {
		m.detail = 0
	}
	m.index = next
	m.ensureVisible()
}

// ScrollDetail moves the selected result's detail independently.
func (m *Model) ScrollDetail(delta int) {
	height := m.detailRows()
	content := len(m.detailLines(m.width))
	m.detail = clamp(m.detail+delta, 0, max(0, content-height))
}

// Update edits the query or moves the result selection. It reports whether the
// query changed so the root can run the search command.
func (m *Model) Update(msg tea.Msg) (bool, tea.Cmd) {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return false, nil
	}
	switch press.Code {
	case tea.KeyBackspace:
		runes := []rune(m.query)
		if len(runes) == 0 {
			return false, nil
		}
		m.query = string(runes[:len(runes)-1])
		m.notice = ""
		return true, nil
	case tea.KeyUp:
		m.Move(-1)
		return false, nil
	case tea.KeyDown:
		m.Move(1)
		return false, nil
	case tea.KeyPgUp:
		m.ScrollDetail(-3)
		return false, nil
	case tea.KeyPgDown:
		m.ScrollDetail(3)
		return false, nil
	case tea.KeySpace:
		m.appendQuery(" ")
		return true, nil
	}
	if press.Mod&(tea.ModCtrl|tea.ModAlt) != 0 {
		return false, nil
	}
	if press.Text == "" {
		return false, nil
	}
	m.appendQuery(press.Text)
	return true, nil
}

func (m *Model) appendQuery(text string) {
	text = strings.NewReplacer("\r", " ", "\n", " ").Replace(text)
	m.query += text
	m.notice = ""
}

func (m *Model) ensureVisible() {
	_, rows := m.window()
	if m.index < m.offset {
		m.offset = m.index
	}
	if m.index >= m.offset+rows {
		m.offset = m.index - rows + 1
	}
	m.offset = clamp(m.offset, 0, max(0, len(m.results)-rows))
}

func (m *Model) clampWindows() {
	_, rows := m.window()
	m.offset = clamp(m.offset, 0, max(0, len(m.results)-rows))
	m.index = clamp(m.index, 0, max(0, len(m.results)-1))
	m.detail = clamp(m.detail, 0, max(0, len(m.detailLines(m.width))-m.detailRows()))
}

// window resolves the visible slice of the result list. The card spends one
// row on the query strip, one on the hairline, and splits the rest between the
// list and the detail.
func (m *Model) window() (start, rows int) {
	rows = max(1, max(1, m.rows-2)/2)
	start = clamp(m.offset, 0, max(0, len(m.results)-rows))
	return start, rows
}

func (m *Model) detailRows() int {
	return max(1, m.rows-2-max(1, max(1, m.rows-2)/2))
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
