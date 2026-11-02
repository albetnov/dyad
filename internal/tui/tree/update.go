package tree

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// Update applies one message to the tree. It performs no I/O: the shell reads
// the resulting selection and decides which command to run.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.PasteMsg:
		if !m.editing {
			return nil
		}
		m.appendQuery(msg.Content)
		m.rebuild()
		return nil
	case tea.KeyPressMsg:
		if m.filtering {
			m.filterKey(msg)
			return nil
		}
		if m.editing {
			m.searchKey(msg)
			return nil
		}
		m.navKey(msg)
		return nil
	default:
		return nil
	}
}

// navKey moves the selection and folds branches.
func (m *Model) navKey(msg tea.KeyPressMsg) {
	switch {
	case key.Matches(msg, m.keys.Up):
		m.Move(-1)
	case key.Matches(msg, m.keys.Down):
		m.Move(1)
	case key.Matches(msg, m.keys.Fold):
		m.Fold()
	case key.Matches(msg, m.keys.Unfold):
		m.Unfold()
	case key.Matches(msg, m.keys.Toggle):
		m.Toggle()
	case key.Matches(msg, m.keys.Top):
		m.MoveTo(0)
	case key.Matches(msg, m.keys.Bottom):
		m.MoveTo(len(m.rows) - 1)
	case key.Matches(msg, m.keys.Back):
		if m.query != "" {
			m.ResetSearch()
		} else if m.filter.active() {
			m.ClearFilters()
		}
	}
}
