package tui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/release"
)

// openReleases routes to the release register. A release ID selects it; with
// no ID, a task's release is preselected when the page opens from the docket.
func (m *Model) openReleases(id core.ReleaseID) tea.Cmd {
	if m.page == PageReleases {
		return nil
	}
	origin := m.page
	m.releasesReturn = origin
	m.finder.Close()
	m.closeDrawer()
	m.tree.StopSearch()
	m.page = PageReleases
	m.focus = FocusReleaseList
	if !id.Valid() && origin == PageDocket {
		if selected, ok := m.tree.Selected(); ok && selected.ReleaseID != nil {
			id = *selected.ReleaseID
		}
	}
	if id.Valid() {
		if !m.releases.SelectID(id) {
			m.pendingRelease = id
		}
	}
	m.relayout()
	m.recordsLoading = true
	m.syncCatalog()
	return tea.Batch(m.recordsCmd(), m.startTicks())
}

// handleReleasesKey owns the keyboard on the release page.
func (m *Model) handleReleasesKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case msg.Code == tea.KeyEscape:
		return m.goPage(m.releasesReturn)
	case msg.Code == tea.KeyTab:
		if m.focus == FocusReleaseList {
			m.focus = FocusReleaseDetail
		} else {
			m.focus = FocusReleaseList
		}
		m.relayout()
		return nil
	}

	switch {
	case key.Matches(msg, m.keys.Quit):
		return m.applyAction(actionQuit)
	case key.Matches(msg, m.keys.Refresh):
		return m.applyAction(actionRefresh)
	case key.Matches(msg, m.keys.Up):
		m.releaseVertical(-1)
		return nil
	case key.Matches(msg, m.keys.Down):
		m.releaseVertical(1)
		return nil
	case key.Matches(msg, m.keys.PageUp):
		m.releases.ScrollDetail(-max(1, m.paneRows))
		return nil
	case key.Matches(msg, m.keys.PageDown):
		m.releases.ScrollDetail(max(1, m.paneRows))
		return nil
	case key.Matches(msg, m.keys.Top):
		if m.focus == FocusReleaseList {
			m.releases.Move(-m.releases.Len())
		} else {
			m.releases.ScrollDetail(-m.releases.DetailMaxScroll())
		}
		return nil
	case key.Matches(msg, m.keys.Bottom):
		if m.focus == FocusReleaseList {
			m.releases.Move(m.releases.Len())
		} else {
			m.releases.ScrollDetail(m.releases.DetailMaxScroll())
		}
		return nil
	case key.Matches(msg, m.keys.Toggle):
		return m.cutSelectedRelease()
	case key.Matches(msg, m.keys.Search):
		cmd := m.goPage(PageDocket)
		m.startSearch()
		return cmd
	case key.Matches(msg, m.keys.Find):
		cmd := m.goPage(PageDocket)
		m.startFinder()
		return cmd
	}
	return nil
}

func (m *Model) releaseVertical(delta int) {
	if m.focus == FocusReleaseList {
		m.releases.Move(delta)
		return
	}
	m.releases.ScrollDetail(delta)
}

// releasesHints is the release page footer.
func (m Model) releasesHints() []hint {
	vertical := "move"
	if m.focus == FocusReleaseDetail {
		vertical = "scroll"
	}
	hints := []hint{
		{keys: "q", desc: "quit", action: actionQuit},
		{keys: "esc", desc: "back"},
		{keys: "tab", desc: "pane"},
		{keys: "j/k", desc: vertical},
	}
	if item, ok := m.releases.Selected(); ok && item.Release.Status == release.StatusPlanned {
		label := "cut"
		if len(item.Blockers) > 0 {
			label = "force"
		}
		hints = append(hints, hint{keys: "enter", desc: label})
	}
	return append(hints,
		hint{keys: "pgup/dn", desc: "detail"},
		hint{keys: "g/G", desc: "ends"},
		hint{keys: "r", desc: "refresh", action: actionRefresh},
	)
}
