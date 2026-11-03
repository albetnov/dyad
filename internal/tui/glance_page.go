package tui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/tui/drawer"
	uiglance "github.com/albetnov/dyad/internal/tui/glance"
)

// attachmentsCmd loads the project-wide file snapshot Glance needs.
func (m Model) attachmentsCmd() tea.Cmd {
	catalog, ctx := m.catalog, m.ctx
	if catalog == nil {
		return nil
	}
	return func() tea.Msg {
		attachments, err := catalog.Attachments(ctx)
		return attachmentsMsg{attachments: attachments, err: err}
	}
}

// goPage switches the routed surface. Switching closes FIND, drawers, and the
// local search line; entering Glance refreshes the ledger it summarizes.
func (m *Model) goPage(page Page) tea.Cmd {
	if m.page == page {
		return nil
	}
	m.finder.Close()
	m.closeDrawer()
	m.tree.StopSearch()
	if page != PageReleases && (m.focus == FocusReleaseList || m.focus == FocusReleaseDetail) {
		m.focus = FocusTree
	}
	m.page = page
	m.relayout()
	if page == PageGlance {
		m.refreshing = true
		m.recordsLoading = m.catalog != nil
		m.syncCatalog()
		return tea.Batch(m.loadCmd(), m.recordsCmd(), m.attachmentsCmd(), m.startTicks())
	}
	return nil
}

// handleGlanceKey owns the keyboard on the Glance page.
func (m *Model) handleGlanceKey(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case msg.Code == tea.KeyEscape:
		return m.goPage(PageDocket)
	case msg.Code == tea.KeyTab:
		delta := 1
		if msg.Mod.Contains(tea.ModShift) {
			delta = -1
		}
		if m.glance.NextQueue(delta) {
			m.relayout()
		}
		return nil
	}

	switch {
	case key.Matches(msg, m.keys.Quit):
		return m.applyAction(actionQuit)
	case key.Matches(msg, m.keys.Refresh):
		return m.applyAction(actionRefresh)
	case key.Matches(msg, m.keys.Up):
		m.glance.Move(-1)
		return nil
	case key.Matches(msg, m.keys.Down):
		m.glance.Move(1)
		return nil
	case key.Matches(msg, m.keys.Top):
		m.glance.Move(-m.glance.FocusedLength())
		return nil
	case key.Matches(msg, m.keys.Bottom):
		m.glance.Move(m.glance.FocusedLength())
		return nil
	case key.Matches(msg, m.keys.Toggle):
		return m.openGlanceSelection()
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

// openGlanceSelection routes the selected queue row to the surface that owns
// it.
func (m *Model) openGlanceSelection() tea.Cmd {
	switch m.glance.Focus() {
	case uiglance.KindQuestions:
		selected, ok := m.glance.SelectedQuestion()
		if !ok {
			return nil
		}
		return m.openQuestion(selected.ID)
	case uiglance.KindReleases:
		selected, ok := m.glance.SelectedRelease()
		if !ok {
			return nil
		}
		return m.openReleases(selected.Release.ID)
	case uiglance.KindFiles:
		selected, ok := m.glance.SelectedAttachment()
		if !ok {
			return nil
		}
		if selected.TaskID == nil {
			return m.openProjectAttachment(selected.ID)
		}
		return m.openTaskAttachment(*selected.TaskID, selected.ID)
	default:
		selected, ok := m.glance.SelectedTask()
		if !ok {
			return nil
		}
		return m.openTask(selected.ID)
	}
}

// openTask routes to the docket with the record selected and its case file in
// hand.
func (m *Model) openTask(id core.TaskID) tea.Cmd {
	m.finder.Close()
	m.closeDrawer()
	m.tree.StopSearch()
	m.page = PageDocket
	m.tree.ExpandAncestors(id)
	if !m.tree.SelectID(id) {
		return nil
	}
	m.focus = FocusInspector
	m.relayout()
	m.trackSelection(true)
	m.inspect.ResetScroll()
	return m.detailCmd()
}

// openQuestion routes to the docket and opens the QUESTIONS drawer at the
// selected ask.
func (m *Model) openQuestion(id core.QuestionID) tea.Cmd {
	m.page = PageDocket
	m.pendingQuestion = id
	cmd := m.openDrawer(drawer.KindQuestions)
	m.focus = FocusInspector
	m.relayout()
	return cmd
}

// openProjectAttachment opens the project-owned files in the attachment drawer
// as a centered card over Glance, selecting the chosen record.
func (m *Model) openProjectAttachment(attachmentID core.AttachmentID) tea.Cmd {
	m.finder.Close()
	if m.drawer.Open() {
		m.drawer.Close()
	}
	m.drawer.Toggle(drawer.KindAttachments)
	m.projectDrawer = true
	m.drawer.SetAttachments(0, m.projectAttachmentList())
	m.drawer.SelectAttachment(attachmentID)
	m.drawer.SetFocus(true)
	m.focus = FocusInspector
	m.relayout()
	return nil
}

// projectAttachmentList filters the snapshot down to project-owned files.
func (m Model) projectAttachmentList() []attachment.Attachment {
	files := make([]attachment.Attachment, 0, len(m.projectFiles))
	for _, item := range m.projectFiles {
		if item.TaskID == nil {
			files = append(files, item)
		}
	}
	return files
}

// openTaskAttachment routes to the docket, selects the owning task, and opens
// its files drawer at the chosen record.
func (m *Model) openTaskAttachment(taskID core.TaskID, attachmentID core.AttachmentID) tea.Cmd {
	m.finder.Close()
	m.closeDrawer()
	m.tree.StopSearch()
	m.page = PageDocket
	m.tree.ExpandAncestors(taskID)
	if !m.tree.SelectID(taskID) {
		return nil
	}
	m.focus = FocusInspector
	m.relayout()
	m.trackSelection(true)
	m.pendingAttachment = attachmentID
	cmd := m.openAttachmentDrawer()
	if cmd == nil {
		m.drawer.SelectAttachment(attachmentID)
		m.pendingAttachment = 0
	}
	return cmd
}

// glanceHints is the Glance footer.
func (m Model) glanceHints() []hint {
	return []hint{
		{keys: "space", desc: "keys"},
		{keys: "?", desc: "all keys"},
		{keys: "enter", desc: "open"},
		{keys: "tab", desc: "queue"},
		{keys: "q", desc: "quit", action: actionQuit},
	}
}
