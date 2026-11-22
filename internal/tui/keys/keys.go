package keys

import "charm.land/bubbles/v2/key"

// Map holds the shell's key bindings. Commands that are not navigation live
// under the leader index; see internal/tui/keymap.
type Map struct {
	Quit, Refresh, Pane, Back               key.Binding
	Glance, Tasks, PageReleases             key.Binding
	Up, Down, PageUp, PageDown, Top, Bottom key.Binding
	Fold, Unfold, Toggle                    key.Binding
	Open, TOC                               key.Binding
	DrawerFilter, DrawerSort                key.Binding
	Search, Find, Leader, Help              key.Binding
}

func Default() Map {
	return Map{
		Quit:         key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		Refresh:      key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		Pane:         key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "pane")),
		Back:         key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
		Glance:       key.NewBinding(key.WithKeys("1"), key.WithHelp("1", "glance")),
		Tasks:        key.NewBinding(key.WithKeys("2"), key.WithHelp("2", "docket")),
		PageReleases: key.NewBinding(key.WithKeys("3"), key.WithHelp("3", "releases")),
		Up:           key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("j/k", "move")),
		Down:         key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("j/k", "move")),
		PageUp:       key.NewBinding(key.WithKeys("pgup", "ctrl+u"), key.WithHelp("pgup", "scroll")),
		PageDown:     key.NewBinding(key.WithKeys("pgdown", "ctrl+d"), key.WithHelp("pgdown", "scroll")),
		Top:          key.NewBinding(key.WithKeys("home", "g"), key.WithHelp("g", "top")),
		Bottom:       key.NewBinding(key.WithKeys("end", "G"), key.WithHelp("G", "bottom")),
		Fold:         key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("h/l", "fold")),
		Unfold:       key.NewBinding(key.WithKeys("right", "l"), key.WithHelp("h/l", "fold")),
		Toggle:       key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open")),
		Open:         key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open in system")),
		TOC:          key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "contents")),
		DrawerFilter: key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "filter")),
		DrawerSort:   key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "sort")),
		Search:       key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "search")),
		Find:         key.NewBinding(key.WithKeys("ctrl+f"), key.WithHelp("ctrl+f", "find")),
		Leader:       key.NewBinding(key.WithKeys("space"), key.WithHelp("space", "keys")),
		Help:         key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "all keys")),
	}
}
