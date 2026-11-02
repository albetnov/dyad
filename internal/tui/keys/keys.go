package keys

import "charm.land/bubbles/v2/key"

// Map holds the shell's key bindings.
type Map struct {
	Quit, Refresh, Pane, Back                 key.Binding
	Glance, Tasks                             key.Binding
	Up, Down, PageUp, PageDown, Top, Bottom   key.Binding
	Fold, Unfold, Toggle                      key.Binding
	New, Edit, Status, Claim, Unclaim, Delete key.Binding
	Decisions, Questions, Releases, Search    key.Binding
	Find, Files, Filter                       key.Binding
}

func Default() Map {
	return Map{
		Quit:      key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
		Refresh:   key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		Pane:      key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "pane")),
		Back:      key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "tasks")),
		Glance:    key.NewBinding(key.WithKeys("1"), key.WithHelp("1", "glance")),
		Tasks:     key.NewBinding(key.WithKeys("2"), key.WithHelp("2", "tasks")),
		Up:        key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("j/k", "move")),
		Down:      key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("j/k", "move")),
		PageUp:    key.NewBinding(key.WithKeys("pgup", "ctrl+u"), key.WithHelp("pgup", "scroll")),
		PageDown:  key.NewBinding(key.WithKeys("pgdown", "ctrl+d"), key.WithHelp("pgdown", "scroll")),
		Top:       key.NewBinding(key.WithKeys("home", "g"), key.WithHelp("g", "top")),
		Bottom:    key.NewBinding(key.WithKeys("end", "G"), key.WithHelp("G", "bottom")),
		Fold:      key.NewBinding(key.WithKeys("left", "h"), key.WithHelp("h/l", "fold")),
		Unfold:    key.NewBinding(key.WithKeys("right", "l"), key.WithHelp("h/l", "fold")),
		Toggle:    key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "toggle")),
		New:       key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "new")),
		Edit:      key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit")),
		Status:    key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "status")),
		Claim:     key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "claim")),
		Unclaim:   key.NewBinding(key.WithKeys("U"), key.WithHelp("U", "unclaim")),
		Delete:    key.NewBinding(key.WithKeys("D"), key.WithHelp("D", "delete")),
		Decisions: key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "adrs")),
		Questions: key.NewBinding(key.WithKeys("Q"), key.WithHelp("Q", "asks")),
		Releases:  key.NewBinding(key.WithKeys("R"), key.WithHelp("R", "releases")),
		Search:    key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "search")),
		Find:      key.NewBinding(key.WithKeys("ctrl+f"), key.WithHelp("ctrl+f", "find")),
		Files:     key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "files")),
		Filter:    key.NewBinding(key.WithKeys("F"), key.WithHelp("F", "filter")),
	}
}
