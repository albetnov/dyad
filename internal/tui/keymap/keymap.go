// Package keymap renders the which-key index and the full key reference. The
// root builds the menu for the current surface and executes the returned
// action; the component performs no I/O of its own.
package keymap

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/tui/theme"
)

// Action names one command the leader can run.
type Action string

const (
	TaskNew         Action = "task.new"
	TaskEdit        Action = "task.edit"
	TaskStatus      Action = "task.status"
	TaskClaim       Action = "task.claim"
	TaskUnclaim     Action = "task.unclaim"
	TaskDelete      Action = "task.delete"
	FilesTask       Action = "files.task"
	FilesProject    Action = "files.project"
	FilesAdd        Action = "files.add"
	Decisions       Action = "drawer.decisions"
	Questions       Action = "drawer.questions"
	Releases        Action = "page.releases"
	ProjectDescribe Action = "project.describe"
	ViewFilter      Action = "view.filter"
	ViewClear       Action = "view.clear"
	ReleasesCut     Action = "release.cut"
)

// Surface selects the menu for the page or overlay that owns the keyboard.
type Surface int

const (
	SurfaceDocket Surface = iota
	SurfaceGlance
	SurfaceReleases
	SurfaceDrawer
)

// Item is one key in the leader menu. A group has children; a leaf runs its
// action.
type Item struct {
	Key      string
	Label    string
	Action   Action
	Children []Item
}

// Group reports whether the item opens another level.
func (i Item) Group() bool {
	return len(i.Children) > 0
}

// Row is one line of the full key reference. Keys is the rendered key or
// chord, and Label names the action.
type Row struct {
	Keys  string
	Label string
}

// Section groups rows under one heading in the full reference.
type Section struct {
	Title string
	Rows  []Row
}

// Menu returns the leader menu for a surface. Disabled actions and groups left
// without actions are dropped.
func Menu(surface Surface, enabled func(Action) bool) []Item {
	var items []Item
	switch surface {
	case SurfaceGlance:
		items = []Item{
			{Key: "t", Label: "task", Children: []Item{
				{Key: "n", Label: "new task", Action: TaskNew},
			}},
			{Key: "f", Label: "files", Children: []Item{
				{Key: "p", Label: "project files", Action: FilesProject},
				{Key: "a", Label: "add project file", Action: FilesAdd},
			}},
			{Key: "r", Label: "releases", Action: Releases},
			{Key: "p", Label: "describe project", Action: ProjectDescribe},
		}
	case SurfaceReleases:
		items = []Item{
			{Key: "r", Label: "releases", Children: []Item{
				{Key: "c", Label: "cut selected", Action: ReleasesCut},
			}},
			{Key: "p", Label: "describe project", Action: ProjectDescribe},
		}
	case SurfaceDrawer:
		items = []Item{
			{Key: "d", Label: "decisions", Action: Decisions},
			{Key: "q", Label: "questions", Action: Questions},
			{Key: "f", Label: "task files", Action: FilesTask},
			{Key: "r", Label: "releases", Action: Releases},
		}
	default:
		items = []Item{
			{Key: "t", Label: "task", Children: []Item{
				{Key: "n", Label: "new task", Action: TaskNew},
				{Key: "e", Label: "edit task", Action: TaskEdit},
				{Key: "s", Label: "status", Action: TaskStatus},
				{Key: "c", Label: "claim", Action: TaskClaim},
				{Key: "u", Label: "unclaim", Action: TaskUnclaim},
				{Key: "d", Label: "delete", Action: TaskDelete},
			}},
			{Key: "f", Label: "files", Children: []Item{
				{Key: "t", Label: "task files", Action: FilesTask},
				{Key: "p", Label: "project files", Action: FilesProject},
				{Key: "a", Label: "add project file", Action: FilesAdd},
			}},
			{Key: "d", Label: "decisions", Action: Decisions},
			{Key: "q", Label: "questions", Action: Questions},
			{Key: "r", Label: "releases", Action: Releases},
			{Key: "p", Label: "describe project", Action: ProjectDescribe},
			{Key: "v", Label: "view", Children: []Item{
				{Key: "f", Label: "filter", Action: ViewFilter},
				{Key: "c", Label: "clear filters", Action: ViewClear},
			}},
		}
	}
	return filterItems(items, enabled)
}

func filterItems(items []Item, enabled func(Action) bool) []Item {
	kept := make([]Item, 0, len(items))
	for _, item := range items {
		if item.Group() {
			children := filterItems(item.Children, enabled)
			if len(children) == 0 {
				continue
			}
			item.Children = children
			kept = append(kept, item)
			continue
		}
		if enabled == nil || enabled(item.Action) {
			kept = append(kept, item)
		}
	}
	return kept
}

// Sections returns the full key reference, grouped by what the reader is doing.
func Sections() []Section {
	return []Section{
		{Title: "GLOBAL", Rows: []Row{
			{Keys: "space", Label: "key index"},
			{Keys: "?", Label: "all keys"},
			{Keys: "1", Label: "glance"},
			{Keys: "2", Label: "docket"},
			{Keys: "3", Label: "releases"},
			{Keys: "/", Label: "tree search"},
			{Keys: "ctrl+f", Label: "find across projects"},
			{Keys: "tab", Label: "pane or queue"},
			{Keys: "esc", Label: "back, cancel, clear"},
			{Keys: "r", Label: "refresh"},
			{Keys: "q", Label: "quit"},
		}},
		{Title: "MOVE", Rows: []Row{
			{Keys: "j/k", Label: "down / up"},
			{Keys: "h/l", Label: "fold / unfold"},
			{Keys: "g/G", Label: "top / bottom"},
			{Keys: "pgup/pgdn", Label: "page"},
			{Keys: "ctrl+u/d", Label: "page"},
			{Keys: "enter", Label: "open, toggle, or cut"},
		}},
		{Title: "TASK", Rows: []Row{
			{Keys: "space t n", Label: "new task"},
			{Keys: "space t e", Label: "edit task"},
			{Keys: "space t s", Label: "status"},
			{Keys: "space t c", Label: "claim"},
			{Keys: "space t u", Label: "unclaim"},
			{Keys: "space t d", Label: "delete"},
		}},
		{Title: "FILES", Rows: []Row{
			{Keys: "space f t", Label: "task files"},
			{Keys: "space f p", Label: "project files"},
			{Keys: "space f a", Label: "add project file"},
		}},
		{Title: "CONTEXT", Rows: []Row{
			{Keys: "space d", Label: "decisions"},
			{Keys: "space q", Label: "questions"},
			{Keys: "space r", Label: "releases"},
		}},
		{Title: "VIEW", Rows: []Row{
			{Keys: "space p", Label: "describe project"},
			{Keys: "space v f", Label: "filter facets"},
			{Keys: "space v c", Label: "clear filters"},
		}},
		{Title: "GLANCE", Rows: []Row{
			{Keys: "space t n", Label: "new task"},
			{Keys: "space f p", Label: "project files"},
			{Keys: "space f a", Label: "add project file"},
			{Keys: "space r", Label: "releases"},
			{Keys: "space p", Label: "describe project"},
		}},
		{Title: "RELEASES", Rows: []Row{
			{Keys: "enter", Label: "cut or arm"},
			{Keys: "space r c", Label: "cut selected"},
			{Keys: "space p", Label: "describe project"},
		}},
		{Title: "FORMS", Rows: []Row{
			{Keys: "tab", Label: "next field"},
			{Keys: "shift+tab", Label: "previous field"},
			{Keys: "enter", Label: "save or newline"},
			{Keys: "ctrl+s", Label: "save"},
			{Keys: "esc", Label: "cancel"},
			{Keys: "space", Label: "open picker"},
			{Keys: "ctrl+p", Label: "preview"},
			{Keys: "ctrl+t", Label: "check criterion"},
		}},
		{Title: "DRAWERS", Rows: []Row{
			{Keys: "space d/q/f", Label: "drawer"},
			{Keys: "f", Label: "filter questions or decisions"},
			{Keys: "s", Label: "sort questions or decisions"},
			{Keys: "enter", Label: "preview or open file"},
			{Keys: "o", Label: "open in system file manager"},
			{Keys: "t", Label: "table of contents"},
			{Keys: "j / k", Label: "move or scroll"},
			{Keys: "h / l", Label: "previous / next section"},
			{Keys: "g / G", Label: "ends"},
			{Keys: "pgup / pgdn", Label: "page"},
			{Keys: "esc", Label: "back or close"},
		}},
	}
}

// Model is the leader index and full reference overlay.
type Model struct {
	styles   theme.Styles
	open     bool
	full     bool
	root     []Item
	stack    []Item
	sections []Section
	scroll   int
	width    int
	rows     int
}

// New builds a closed keymap.
func New(styles theme.Styles) Model {
	return Model{styles: styles, sections: Sections()}
}

// SetStyles swaps the tokens after the terminal reported its ground.
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
}

// Show opens the leader index for the current surface.
func (m *Model) Show(items []Item) {
	m.open = true
	m.full = false
	m.root = items
	m.stack = nil
	m.scroll = 0
}

// ShowFull opens the full key reference.
func (m *Model) ShowFull() {
	m.open = true
	m.full = true
	m.scroll = 0
}

// Close dismisses either mode.
func (m *Model) Close() {
	m.open = false
	m.full = false
	m.stack = nil
	m.scroll = 0
}

// IsOpen reports whether the overlay owns the prefix.
func (m *Model) IsOpen() bool {
	return m.open
}

// Full reports whether the full reference is showing.
func (m *Model) Full() bool {
	return m.open && m.full
}

// Title is the name set into the card's top edge.
func (m *Model) Title() string {
	if m.full {
		return "KEYS \u00b7 ALL"
	}
	parts := make([]string, 0, len(m.stack)+1)
	parts = append(parts, "KEYS")
	for _, group := range m.stack {
		parts = append(parts, strings.ToUpper(group.Label))
	}
	return strings.Join(parts, " \u203a ")
}

// Items is the current menu level.
func (m *Model) Items() []Item {
	if len(m.stack) == 0 {
		return m.root
	}
	return m.stack[len(m.stack)-1].Children
}

// Update consumes one key. It returns the action to run; handled is false only
// when the overlay was not open.
func (m *Model) Update(msg tea.KeyPressMsg) (Action, bool) {
	if !m.open {
		return "", false
	}
	switch msg.Code {
	case tea.KeyEscape:
		m.Close()
		return "", true
	case 'c':
		if msg.Mod&tea.ModCtrl != 0 {
			return "", true
		}
	}
	if m.full {
		m.scrollFull(msg)
		return "", true
	}
	switch msg.Code {
	case tea.KeySpace:
		m.ShowFull()
		return "", true
	case tea.KeyLeft:
		m.back()
		return "", true
	}
	if msg.Text == "h" {
		m.back()
		return "", true
	}
	if msg.Text == "?" || (msg.Code == '?') {
		m.ShowFull()
		return "", true
	}
	if msg.Text == "" {
		return "", true
	}
	for _, item := range m.Items() {
		if item.Key != msg.Text {
			continue
		}
		if item.Group() {
			m.stack = append(m.stack, item)
			m.scroll = 0
			return "", true
		}
		m.Close()
		return item.Action, true
	}
	// An unmatched key cancels the prefix without running anything.
	m.Close()
	return "", true
}

// back pops one level, or closes at the root.
func (m *Model) back() {
	if len(m.stack) == 0 {
		m.Close()
		return
	}
	m.stack = m.stack[:len(m.stack)-1]
	m.scroll = 0
}

// scrollFull moves the reference by one key's worth.
func (m *Model) scrollFull(msg tea.KeyPressMsg) {
	_, rows := m.geometry()
	total := len(m.fullLines(m.width))
	last := max(0, total-rows)
	switch {
	case msg.Code == tea.KeyUp || msg.Text == "k":
		m.scroll--
	case msg.Code == tea.KeyDown || msg.Text == "j":
		m.scroll++
	case msg.Code == tea.KeyPgUp || (msg.Code == 'u' && msg.Mod&tea.ModCtrl != 0):
		m.scroll -= rows
	case msg.Code == tea.KeyPgDown || (msg.Code == 'd' && msg.Mod&tea.ModCtrl != 0):
		m.scroll += rows
	case msg.Code == tea.KeyHome || msg.Text == "g":
		m.scroll = 0
	case msg.Code == tea.KeyEnd || msg.Text == "G":
		m.scroll = last
	}
	m.scroll = clamp(m.scroll, 0, last)
}

// geometry is set by Content; scrollFull needs the last frame's window.
func (m *Model) geometry() (width, rows int) {
	return m.width, m.rows
}
