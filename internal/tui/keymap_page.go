package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/tui/drawer"
	uiglance "github.com/albetnov/dyad/internal/tui/glance"
	"github.com/albetnov/dyad/internal/tui/keymap"
)

// keyMenu builds the leader index for the surface that owns the keyboard.
func (m Model) keyMenu() []keymap.Item {
	surface := keymap.SurfaceDocket
	switch {
	case m.drawer.Open() && m.focus == FocusInspector:
		surface = keymap.SurfaceDrawer
	case m.page == PageGlance:
		surface = keymap.SurfaceGlance
	case m.page == PageReleases:
		surface = keymap.SurfaceReleases
	}
	items := keymap.Menu(surface, m.keyActionEnabled)
	if len(items) == 0 {
		return nil
	}
	return items
}

// keyActionEnabled reports whether a leader action applies in the current
// state. The surface menu already excludes actions that never belong there.
func (m Model) keyActionEnabled(action keymap.Action) bool {
	_, selected := m.tree.Selected()
	hasProject := m.project.ID.Valid()
	switch action {
	case keymap.TaskNew, keymap.Releases:
		return true
	case keymap.TaskEdit, keymap.TaskStatus, keymap.TaskClaim,
		keymap.TaskUnclaim, keymap.TaskDelete, keymap.FilesTask:
		return m.page == PageDocket && selected
	case keymap.FilesProject, keymap.FilesAdd, keymap.ProjectDescribe:
		return hasProject
	case keymap.Decisions, keymap.Questions, keymap.ViewFilter, keymap.ViewClear:
		return m.page == PageDocket
	case keymap.ReleasesCut:
		if m.page != PageReleases {
			return false
		}
		item, ok := m.releases.Selected()
		return ok && item.Release.Status == release.StatusPlanned
	}
	return false
}

// runKeyAction executes one leader command through the same entry points the
// direct keys used.
func (m *Model) runKeyAction(action keymap.Action) tea.Cmd {
	switch action {
	case keymap.TaskNew:
		return m.openNewForm()
	case keymap.TaskEdit:
		return m.openEditForm()
	case keymap.TaskStatus:
		return m.openStatusForm()
	case keymap.TaskClaim:
		return m.claimCmd()
	case keymap.TaskUnclaim:
		return m.unclaimCmd()
	case keymap.TaskDelete:
		return m.openDeleteForm()
	case keymap.FilesTask:
		return m.openAttachmentDrawer()
	case keymap.FilesProject:
		cmd := m.goPage(PageGlance)
		m.glance.FocusKind(uiglance.KindFiles)
		m.relayout()
		return cmd
	case keymap.FilesAdd:
		cmd := m.goPage(PageGlance)
		m.glance.FocusKind(uiglance.KindFiles)
		m.glance.OpenAddFile()
		m.relayout()
		return cmd
	case keymap.Decisions:
		return m.openDrawer(drawer.KindDecisions)
	case keymap.Questions:
		return m.openDrawer(drawer.KindQuestions)
	case keymap.Releases:
		return m.openReleases(0)
	case keymap.ProjectDescribe:
		cmd := m.goPage(PageGlance)
		m.glance.OpenProfile(m.project)
		m.relayout()
		return cmd
	case keymap.ViewFilter:
		m.startFilter()
		return nil
	case keymap.ViewClear:
		m.tree.ResetSearch()
		m.tree.ClearFilters()
		return nil
	case keymap.ReleasesCut:
		return m.cutSelectedRelease()
	}
	return nil
}
