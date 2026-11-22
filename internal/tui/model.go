package tui

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/search"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/drawer"
	"github.com/albetnov/dyad/internal/tui/editor"
	"github.com/albetnov/dyad/internal/tui/finder"
	uiglance "github.com/albetnov/dyad/internal/tui/glance"
	"github.com/albetnov/dyad/internal/tui/inspector"
	"github.com/albetnov/dyad/internal/tui/keymap"
	"github.com/albetnov/dyad/internal/tui/keys"
	uireleases "github.com/albetnov/dyad/internal/tui/releases"
	"github.com/albetnov/dyad/internal/tui/render"
	"github.com/albetnov/dyad/internal/tui/termimage"
	"github.com/albetnov/dyad/internal/tui/theme"
	"github.com/albetnov/dyad/internal/tui/tree"
)

// Page identifies the shell's routed surface.
type Page int

const (
	// PageGlance is the project cover sheet and ranked ledger queues.
	PageGlance Page = iota
	// PageDocket is the task tree and case-file inspector.
	PageDocket
	// PageReleases is the release register and milestone detail.
	PageReleases
)

// Focus identifies the pane that owns navigation keys.
type Focus int

const (
	// FocusTree gives navigation keys to the task tree.
	FocusTree Focus = iota
	// FocusInspector gives navigation keys to the task inspector.
	FocusInspector
	// FocusReleaseList gives navigation keys to the release register.
	FocusReleaseList
	// FocusReleaseDetail gives navigation keys to the release detail.
	FocusReleaseDetail
)

// tickInterval is the animation frame interval.
const tickInterval = 80 * time.Millisecond

// tickMsg advances the spinner and eased scrolling.
type tickMsg struct{}

type loadedMsg struct {
	project project.Project
	tasks   []task.Task
	err     error
}

type detailMsg struct {
	taskID core.TaskID
	detail bundle.Bundle
	err    error
}

// attachmentsMsg carries the project-wide file snapshot used by Glance.
type attachmentsMsg struct {
	attachments []attachment.Attachment
	err         error
}

// attachmentPreviewMsg carries the reader window for one revision.
type attachmentPreviewMsg struct {
	id      core.AttachmentID
	preview attachment.Preview
	err     error
}

// attachmentImageMsg carries the normalized image for the reader.
type attachmentImageMsg struct {
	id      core.AttachmentID
	preview attachment.ImagePreview
	err     error
}

// attachmentOpenMsg reports a system file-manager launch.
type attachmentOpenMsg struct {
	err error
}

var errOpenUnavailable = errors.New("system file manager is unavailable")
var errPreviewUnavailable = errors.New("attachment preview is unavailable")

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// recordsMsg carries the project's records for the drawers.
type recordsMsg struct {
	decisions []decision.Decision
	questions []question.Question
	releases  []release.Detail
	err       error
}

// releaseCutMsg reports the result of a cut executed in a tea.Cmd.
type releaseCutMsg struct {
	release release.Release
	err     error
}

// errRecordDrawersUnavailable is reported when the shell has no catalog port.
var errRecordDrawersUnavailable = errors.New("record drawers are unavailable")

// errGlanceRecordsUnavailable is reported when the page has no catalog port.
var errGlanceRecordsUnavailable = errors.New("ledger records are unavailable")

// errGlobalSearchUnavailable is reported when the shell has no search port.
var errGlobalSearchUnavailable = errors.New("cross-project search is unavailable")

// claimMsg reports the result of a claim executed in a tea.Cmd.
type claimMsg struct {
	task task.Task
	err  error
}

// unclaimMsg reports the result of a forced unclaim executed in a tea.Cmd.
type unclaimMsg struct {
	task task.Task
	err  error
}

// findMsg carries the result of one cross-project query. The generation
// discards answers that arrived after a newer query.
type findMsg struct {
	generation int
	results    []search.Result
	err        error
}

// spinnerFrames is the Braille spinner shown while a refresh is in flight.
// Model is the root Bubble Tea model.
type Model struct {
	ctx     context.Context
	loader  Loader
	editor  Editor
	catalog Catalog
	opener  Opener
	options Options
	keys    keys.Map
	styles  theme.Styles
	now     func() time.Time
	light   bool
	profile colorprofile.Profile

	width, height int
	treeWidth     int
	paneRows      int

	page           Page
	glance         uiglance.Model
	releases       uireleases.Model
	releasesReturn Page

	project project.Project
	tasks   []task.Task

	tree tree.Model

	inspect inspector.Model

	form editor.Model

	finder finder.Model

	keymap keymap.Model

	drawer         drawer.Model
	projectFiles   []attachment.Attachment
	projectDrawer  bool
	decisions      []decision.Decision
	questions      []question.Question
	recordsLoaded  bool
	recordsLoading bool
	recordsErr     error

	pendingSelect     core.TaskID
	pendingQuestion   core.QuestionID
	pendingAttachment core.AttachmentID
	pendingRelease    core.ReleaseID

	focus   Focus
	loaded  bool
	loadErr error

	findGeneration int

	refreshing   bool
	spinnerFrame int
	animating    bool
}

// New builds the root model. The caller sends it to tea.NewProgram or drives
// Update directly in tests.
func New(ctx context.Context, backend Backend, options Options) Model {
	now := options.Now
	if now == nil {
		now = time.Now
	}
	if options.Agent.Label == "" {
		options.Agent.Label = "human"
	}
	if options.Agent.Harness == "" {
		options.Agent.Harness = "dyad"
	}
	styles := theme.New(options.Color, false)
	binds := keys.Default()
	m := Model{
		ctx:            ctx,
		loader:         backend.Loader,
		editor:         backend.Editor,
		catalog:        backend.Catalog,
		opener:         backend.Opener,
		options:        options,
		keys:           binds,
		styles:         styles,
		now:            now,
		tree:           tree.New(styles, binds, now),
		glance:         uiglance.New(styles, binds, now),
		inspect:        inspector.New(styles, binds, options.Motion, now),
		form:           editor.New(ctx, backend.Editor, options.Agent, styles, binds),
		finder:         finder.New(styles, binds),
		drawer:         drawer.New(styles, binds),
		keymap:         keymap.New(styles),
		page:           PageGlance,
		recordsLoading: true,
		refreshing:     true,
	}
	m.glance.SetPorts(backend.Projects, backend.Projects)
	m.tree.SetSelf(options.Agent.Label)
	m.drawer.SetImageProfile(m.profile)
	m.drawer.SetImageSupport(m.imagesAvailable())
	if backend.Catalog == nil {
		m.glance.SetCatalog(nil, nil, errGlanceRecordsUnavailable)
		m.glance.SetFiles(nil, errGlanceRecordsUnavailable)
		m.releases.SetRecords(nil, errGlanceRecordsUnavailable)
		m.recordsLoading = false
	}
	m.syncCatalog()
	m.relayout()
	return m
}

// Init loads the project, arms the animation ticks, and asks the terminal for
// its background so the palette can adapt.
func (m Model) Init() tea.Cmd {
	load := m.loadCmd()
	records := m.recordsCmd()
	files := m.attachmentsCmd()
	tickCmd := m.startTicks()
	return tea.Batch(load, records, files, tickCmd, tea.RequestBackgroundColor)
}

// Update is a pure state transition.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.relayout()
		return m, m.replaceImageCmd()
	case tea.ColorProfileMsg:
		m.profile = msg.Profile
		m.drawer.SetImageProfile(m.profile)
		m.drawer.SetImageSupport(m.imagesAvailable())
		return m, nil
	case tea.BackgroundColorMsg:
		m.light = !msg.IsDark()
		m.styles = theme.New(m.options.Color, m.light)
		m.tree.SetStyles(m.styles)
		m.inspect.SetStyles(m.styles)
		m.form.SetStyles(m.styles)
		m.drawer.SetStyles(m.styles)
		m.keymap.SetStyles(m.styles)
		return m, nil
	case loadedMsg:
		cmd := m.applyLoaded(msg)
		return m, cmd
	case detailMsg:
		if msg.taskID != m.tree.SelectedID() {
			return m, nil
		}
		if m.drawer.Open() && m.drawer.Kind() == drawer.KindAttachments {
			if msg.err != nil {
				m.drawer.SetError(msg.err)
			} else {
				m.drawer.SetAttachments(msg.taskID, msg.detail.Attachments)
				if m.pendingAttachment.Valid() {
					m.drawer.SelectAttachment(m.pendingAttachment)
					m.pendingAttachment = 0
				}
			}
		}
		m.inspect.SetDetail(msg.detail, msg.err)
		return m, nil
	case attachmentPreviewMsg:
		if m.drawer.Previewing() && m.drawer.PreviewID() == msg.id {
			m.drawer.SetPreview(msg.preview, msg.err)
			m.relayout()
		}
		return m, nil
	case attachmentImageMsg:
		if !m.drawer.Previewing() || m.drawer.PreviewID() != msg.id {
			return m, nil
		}
		m.drawer.SetImagePreview(msg.preview, msg.err)
		m.relayout()
		if msg.err != nil {
			return m, nil
		}
		id, cols, rows, ok := m.drawer.ImagePlacement()
		if !ok {
			return m, nil
		}
		return m, imageUploadCmd(msg.preview.PNG, id, cols, rows, m.options.Images.Tmux)
	case attachmentOpenMsg:
		if msg.err != nil {
			m.drawer.SetNotice(msg.err)
			if cmd := m.replaceImageCmd(); cmd != nil {
				return m, cmd
			}
		}
		return m, nil
	case recordsMsg:
		m.applyRecords(msg)
		return m, nil
	case attachmentsMsg:
		m.glance.SetFiles(msg.attachments, msg.err)
		if msg.err == nil {
			m.projectFiles = msg.attachments
		}
		return m, nil
	case uiglance.DescriptionSavedMsg:
		m.glance.FinishDescription(msg.Project, msg.Err)
		if msg.Err == nil {
			m.project = msg.Project
		}
		return m, nil
	case uiglance.FileAddedMsg:
		m.glance.FinishFile(msg.Attachment, msg.Err)
		if msg.Err == nil {
			return m, m.attachmentsCmd()
		}
		return m, nil
	case uiglance.SuggestionsMsg:
		m.glance.ApplySuggestions(msg)
		return m, nil
	case releaseCutMsg:
		cmd := m.applyReleaseCut(msg)
		return m, cmd
	case findMsg:
		cmd := m.applyFind(msg)
		return m, cmd
	case editor.SavedMsg:
		cmd := m.applySaved(msg)
		return m, cmd
	case editor.DeletedMsg:
		cmd := m.applyDeleted(msg)
		return m, cmd
	case claimMsg:
		cmd := m.applyClaim(msg)
		return m, cmd
	case unclaimMsg:
		cmd := m.applyUnclaim(msg)
		return m, cmd
	case tea.PasteMsg:
		cmd := m.handlePaste(msg)
		return m, cmd
	case tea.MouseClickMsg:
		return m.handleMouseClick(msg)
	case tea.MouseWheelMsg:
		return m.handleMouseWheel(msg)
	case tickMsg:
		cmd := m.handleTick()
		return m, cmd
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	default:
		return m, nil
	}
}

func (m *Model) applyLoaded(msg loadedMsg) tea.Cmd {
	m.loaded = true
	m.refreshing = false
	m.tree.SetLoadState(true, msg.err)
	m.inspect.SetLoaded(true)
	if msg.err != nil {
		m.loadErr = msg.err
		return nil
	}
	m.loadErr = nil
	m.project = msg.project
	m.tasks = msg.tasks
	m.tree.SetTasks(msg.tasks)
	m.glance.SetLedger(msg.project, msg.tasks)
	m.glance.SetProjectRoot(msg.project.RootPath)
	m.releases.SetTasks(msg.tasks)
	m.form.SetContext(m.project.ID, m.tasks)
	if m.pendingSelect.Valid() {
		pending := m.pendingSelect
		m.pendingSelect = 0
		m.tree.ExpandAncestors(pending)
		m.tree.ResetSearch()
		m.tree.SelectID(pending)
	}
	m.trackSelection(false)
	m.relayout()
	return m.detailCmd()
}

func (m Model) loadCmd() tea.Cmd {
	loader, ctx := m.loader, m.ctx
	return func() tea.Msg {
		proj, tasks, err := loader.Load(ctx)
		return loadedMsg{project: proj, tasks: tasks, err: err}
	}
}

func (m Model) detailCmd() tea.Cmd {
	id := m.tree.SelectedID()
	if !id.Valid() {
		return nil
	}
	loader, ctx := m.loader, m.ctx
	return func() tea.Msg {
		detail, err := loader.Detail(ctx, id)
		return detailMsg{taskID: id, detail: detail, err: err}
	}
}

// previewAttachmentCmd reads the bounded text window for the reader.
func (m *Model) previewAttachmentCmd(id core.AttachmentID) tea.Cmd {
	if m.loader == nil {
		m.drawer.ClosePreview()
		m.drawer.SetNotice(errPreviewUnavailable)
		return nil
	}
	loader, ctx := m.loader, m.ctx
	return func() tea.Msg {
		preview, err := loader.PreviewAttachment(ctx, id)
		return attachmentPreviewMsg{id: id, preview: preview, err: err}
	}
}

// previewImageCmd reads and normalizes a raster image for the reader.
func (m *Model) previewImageCmd(id core.AttachmentID) tea.Cmd {
	if m.loader == nil {
		m.drawer.SetImagePreview(attachment.ImagePreview{}, errPreviewUnavailable)
		return nil
	}
	loader, ctx := m.loader, m.ctx
	return func() tea.Msg {
		preview, err := loader.PreviewImageAttachment(ctx, id)
		return attachmentImageMsg{id: id, preview: preview, err: err}
	}
}

// imagesAvailable reports whether the terminal and the color profile can carry
// an inline image.
func (m Model) imagesAvailable() bool {
	return m.options.Images.Kitty && termimage.Addressable(m.profile)
}

// attachmentPreviews reports whether Enter opens a reader for this file.
func (m Model) attachmentPreviews(item attachment.Attachment) bool {
	if attachment.IsTextMedia(item.MediaType) {
		return true
	}
	return attachment.SupportsImagePreview(item.MediaType) && m.imagesAvailable()
}

// replaceImageCmd re-places the open image after the card geometry changed.
func (m *Model) replaceImageCmd() tea.Cmd {
	id, cols, rows, ok := m.drawer.ImagePlacement()
	if !ok {
		return nil
	}
	return tea.Raw(termimage.Place(id, cols, rows, m.options.Images.Tmux))
}

// closePreviewCmd leaves the reader and frees any uploaded image.
func (m *Model) closePreviewCmd() tea.Cmd {
	id, ok := m.drawer.ImagePreviewID()
	m.drawer.ClosePreview()
	m.relayout()
	if !ok {
		return nil
	}
	return tea.Raw(termimage.Delete(id, m.options.Images.Tmux))
}

// imageUploadCmd performs the base64 chunking off the Update loop.
func imageUploadCmd(png []byte, id uint32, cols, rows int, tmux bool) tea.Cmd {
	return func() tea.Msg {
		return tea.RawMsg{Msg: termimage.Upload(png, id, cols, rows, tmux)}
	}
}

// openAttachmentCmd hands the selected file to the system file manager.
func (m *Model) openAttachmentCmd() tea.Cmd {
	item, ok := m.drawer.SelectedAttachment()
	if !ok {
		return nil
	}
	if m.opener == nil {
		m.drawer.SetNotice(errOpenUnavailable)
		return nil
	}
	opener, ctx := m.opener, m.ctx
	return func() tea.Msg {
		return attachmentOpenMsg{err: opener.OpenAttachment(ctx, item)}
	}
}

func (m *Model) startTicks() tea.Cmd {
	if !m.options.Motion || m.animating || !m.needsTicks() {
		return nil
	}
	m.animating = true
	return tick()
}

func tick() tea.Cmd {
	return tea.Tick(tickInterval, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m Model) needsTicks() bool {
	return m.refreshing || m.inspect.Scrolling()
}

func (m *Model) handleTick() tea.Cmd {
	m.spinnerFrame++
	m.inspect.Tick()
	m.animating = false
	return m.startTicks()
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	// Ctrl+C always quits, even while a text field owns the keyboard.
	if msg.Code == 'c' && msg.Mod.Contains(tea.ModCtrl) {
		return m, tea.Quit
	}
	if m.keymap.IsOpen() {
		action, _ := m.keymap.Update(msg)
		if action != "" {
			return m, m.runKeyAction(action)
		}
		return m, nil
	}
	if m.finder.IsOpen() {
		return m.handleFinderKey(msg)
	}
	if m.projectDrawerOpen() {
		return m, m.projectDrawerKey(msg)
	}
	if m.tree.Editing() {
		return m, m.searchKey(msg)
	}
	if m.tree.FilterOpen() {
		return m, m.treeKey(msg)
	}
	if m.form.Open() {
		return m, m.formUpdate(msg)
	}
	if m.page == PageGlance && m.glance.Modal() {
		return m, m.glance.ModalKey(msg)
	}
	if m.drawer.ControlsOpen() && m.drawer.Open() && m.focus == FocusInspector {
		if key.Matches(msg, m.keys.Back) {
			m.drawer.CancelControls()
			return m, nil
		}
		_ = m.drawer.Update(msg)
		return m, nil
	}
	if key.Matches(msg, m.keys.Leader) {
		if menu := m.keyMenu(); len(menu) > 0 {
			m.keymap.Show(menu)
		} else {
			m.keymap.ShowFull()
		}
		m.relayout()
		return m, nil
	}
	if key.Matches(msg, m.keys.Help) {
		m.keymap.ShowFull()
		m.relayout()
		return m, nil
	}
	if key.Matches(msg, m.keys.Glance) {
		return m, m.goPage(PageGlance)
	}
	if key.Matches(msg, m.keys.Tasks) {
		return m, m.goPage(PageDocket)
	}
	if key.Matches(msg, m.keys.PageReleases) {
		return m, m.openReleases(core.ReleaseID(0))
	}
	switch m.page {
	case PageGlance:
		return m, m.handleGlanceKey(msg)
	case PageReleases:
		return m, m.handleReleasesKey(msg)
	}

	switch {
	case key.Matches(msg, m.keys.Quit):
		cmd := m.applyAction(actionQuit)
		return m, cmd
	case key.Matches(msg, m.keys.Refresh):
		cmd := m.applyAction(actionRefresh)
		return m, cmd
	case key.Matches(msg, m.keys.Pane):
		cmd := m.applyAction(actionPane)
		return m, cmd
	case key.Matches(msg, m.keys.Back):
		switch {
		case m.drawer.Previewing():
			return m, m.closePreviewCmd()
		case m.drawer.Open():
			m.closeDrawer()
			m.focus = FocusTree
			m.relayout()
		case m.focus == FocusTree:
			if m.tree.Query() != "" {
				return m, m.searchKey(msg)
			}
			return m, m.treeKey(msg)
		case m.narrow() && m.focus == FocusInspector:
			m.focus = FocusTree
			m.relayout()
		}
		return m, nil
	}

	switch {
	case key.Matches(msg, m.keys.Search):
		m.startSearch()
		return m, nil
	case key.Matches(msg, m.keys.Find):
		return m, m.startFinder()
	}

	if m.drawer.Open() && m.focus == FocusInspector && m.drawer.Kind() == drawer.KindAttachments {
		if key.Matches(msg, m.keys.Open) {
			return m, m.openAttachmentCmd()
		}
		if !m.drawer.Previewing() && key.Matches(msg, m.keys.Toggle) {
			item, ok := m.drawer.SelectedAttachment()
			if ok {
				switch {
				case attachment.IsTextMedia(item.MediaType):
					m.drawer.SetPreviewLoading(item)
					return m, m.previewAttachmentCmd(item.ID)
				case attachment.SupportsImagePreview(item.MediaType) && m.imagesAvailable():
					m.drawer.SetImageLoading(item)
					return m, m.previewImageCmd(item.ID)
				default:
					return m, m.openAttachmentCmd()
				}
			}
		}
	}

	if m.drawer.Open() && m.focus == FocusInspector {
		_ = m.drawer.Update(msg)
		return m, nil
	}

	if m.focus == FocusInspector {
		_ = m.inspect.Update(msg)
		return m, m.startTicks()
	}

	return m, m.treeKey(msg)
}

// syncCatalog hands the editor the record snapshot the scope picker offers.
func (m *Model) syncCatalog() {
	m.form.SetCatalog(editor.Catalog{
		Decisions: m.decisions,
		Questions: m.questions,
		Available: m.catalog != nil,
		Loaded:    m.recordsLoaded,
		Loading:   m.recordsLoading,
		Err:       m.recordsErr,
	})
}

// beginRecords launches the catalog load the drawers and the scope picker share.
func (m *Model) beginRecords() tea.Cmd {
	if m.catalog == nil {
		return nil
	}
	m.recordsErr = nil
	m.recordsLoading = true
	m.syncCatalog()
	return m.recordsCmd()
}

// applySaved folds a form save back into the shell. A failure stays inside the
// open form or surfaces on the inspector.
func (m *Model) applySaved(msg editor.SavedMsg) tea.Cmd {
	handled := m.form.ApplySaved(msg)
	if msg.Err != nil {
		if !handled {
			m.inspect.SetActionError(msg.Err.Error())
		}
		return nil
	}
	m.inspect.SetActionError("")
	if msg.Kind == editor.KindNew {
		m.pendingSelect = msg.Task.ID
	}
	if handled {
		m.focus = FocusTree
		m.relayout()
	}
	m.refreshing = true
	return tea.Batch(m.loadCmd(), m.startTicks())
}

// applyDeleted folds a confirmed deletion back into the shell. A failure stays
// inside the delete card; success reloads and lets the tree pick the nearest
// surviving row.
func (m *Model) applyDeleted(msg editor.DeletedMsg) tea.Cmd {
	handled := m.form.ApplyDeleted(msg)
	if msg.Err != nil {
		if !handled {
			m.inspect.SetActionError(msg.Err.Error())
		}
		return nil
	}
	m.inspect.SetActionError("")
	if handled {
		m.focus = FocusTree
		m.relayout()
	}
	m.refreshing = true
	return tea.Batch(m.loadCmd(), m.startTicks())
}

// applyClaim folds a claim back into the shell and reloads the ledger.
func (m *Model) applyClaim(msg claimMsg) tea.Cmd {
	if msg.err != nil {
		m.inspect.SetActionError(msg.err.Error())
		return nil
	}
	m.inspect.SetActionError("")
	m.refreshing = true
	return tea.Batch(m.loadCmd(), m.startTicks())
}

// applyUnclaim folds a forced unclaim back into the shell and reloads the
// ledger.
func (m *Model) applyUnclaim(msg unclaimMsg) tea.Cmd {
	if msg.err != nil {
		m.inspect.SetActionError(msg.err.Error())
		return nil
	}
	m.inspect.SetActionError("")
	m.refreshing = true
	return tea.Batch(m.loadCmd(), m.startTicks())
}

// cutSelectedRelease cuts the selected planned release. Open critical
// questions arm a forced cut that needs a second Enter.
func (m *Model) cutSelectedRelease() tea.Cmd {
	item, ok := m.releases.Selected()
	if !ok || item.Release.Status != release.StatusPlanned {
		return nil
	}

	force := len(item.Blockers) > 0
	if force && !m.releases.CutArmed() {
		m.releases.SetCutArmed(true)
		return nil
	}
	m.releases.SetCutArmed(false)
	return m.cutReleaseCmd(item.Release.ID, force)
}

func (m Model) cutReleaseCmd(id core.ReleaseID, force bool) tea.Cmd {
	catalog, ctx := m.catalog, m.ctx
	if catalog == nil {
		return nil
	}
	return func() tea.Msg {
		cut, err := catalog.CutRelease(ctx, release.CutInput{ReleaseID: id, Force: force})
		return releaseCutMsg{release: cut, err: err}
	}
}

// applyReleaseCut reloads the release list after a successful cut and leaves a
// failure in the drawer's banner.
func (m *Model) applyReleaseCut(msg releaseCutMsg) tea.Cmd {
	if msg.err != nil {
		m.releases.SetError(msg.err)
		return nil
	}
	m.releases.SetCutArmed(false)
	m.recordsLoading = true
	m.syncCatalog()
	return tea.Batch(m.recordsCmd(), m.startTicks())
}

// handlePaste inserts pasted text into the active text owner.
func (m *Model) handlePaste(msg tea.PasteMsg) tea.Cmd {
	switch {
	case m.finder.IsOpen():
		if m.finder.Insert(msg.Content) {
			return m.findCmd(m.finder.Query())
		}
		return nil
	case m.tree.Editing():
		return m.searchKey(msg)
	case m.glance.Modal():
		return m.glance.ModalPaste(msg.Content)
	case !m.form.Open():
		return nil
	}
	return m.formUpdate(msg)
}

// openDrawer toggles a record drawer and asks the catalog for a fresh list.
func (m *Model) openDrawer(kind drawer.Kind) tea.Cmd {
	m.finder.Close()
	if !m.drawer.Toggle(kind) {
		m.focus = FocusTree
		m.relayout()
		return nil
	}
	m.focus = FocusInspector
	m.tree.StopSearch()
	m.inspect.SetActionError("")
	m.relayout()
	if m.catalog == nil {
		m.recordsErr = errRecordDrawersUnavailable
		m.drawer.SetError(m.recordsErr)
		m.syncCatalog()
		return nil
	}
	return m.beginRecords()
}

// closeDrawer drops the drawer and its load state.
func (m *Model) closeDrawer() {
	m.drawer.Close()
	m.projectDrawer = false
	m.recordsErr = nil
	m.recordsLoading = false
	m.syncCatalog()
}

// projectDrawerOpen reports whether the project-file drawer is overlaying
// Glance.
func (m Model) projectDrawerOpen() bool {
	return m.projectDrawer && m.page == PageGlance
}

// projectDrawerKey owns the keyboard while the project-file drawer is open.
func (m *Model) projectDrawerKey(msg tea.KeyPressMsg) tea.Cmd {
	if key.Matches(msg, m.keys.Back) {
		if m.drawer.Previewing() {
			return m.closePreviewCmd()
		}
		m.closeDrawer()
		m.focus = FocusTree
		m.relayout()
		return nil
	}
	if key.Matches(msg, m.keys.Open) {
		return m.openAttachmentCmd()
	}
	if !m.drawer.Previewing() && key.Matches(msg, m.keys.Toggle) {
		item, ok := m.drawer.SelectedAttachment()
		if ok {
			switch {
			case attachment.IsTextMedia(item.MediaType):
				m.drawer.SetPreviewLoading(item)
				return m.previewAttachmentCmd(item.ID)
			case attachment.SupportsImagePreview(item.MediaType) && m.imagesAvailable():
				m.drawer.SetImageLoading(item)
				return m.previewImageCmd(item.ID)
			default:
				return m.openAttachmentCmd()
			}
		}
	}
	_ = m.drawer.Update(msg)
	return nil
}

// recordsCmd loads the project's decisions, open questions, and releases.
func (m Model) recordsCmd() tea.Cmd {
	catalog, ctx := m.catalog, m.ctx
	if catalog == nil {
		return nil
	}
	return func() tea.Msg {
		decisions, err := catalog.Decisions(ctx)
		if err != nil {
			return recordsMsg{err: err}
		}
		questions, err := catalog.Questions(ctx)
		if err != nil {
			return recordsMsg{err: err}
		}
		releases, err := catalog.Releases(ctx)
		return recordsMsg{decisions: decisions, questions: questions, releases: releases, err: err}
	}
}

// applyRecords stores the loaded records and hands them to the drawers and the
// scope picker.
func (m *Model) applyRecords(msg recordsMsg) {
	m.recordsLoading = false
	if msg.err != nil {
		m.recordsErr = msg.err
		m.drawer.SetError(msg.err)
		m.glance.SetCatalog(nil, nil, msg.err)
		m.releases.SetRecords(nil, msg.err)
		m.syncCatalog()
		return
	}
	m.recordsErr = nil
	m.recordsLoaded = true
	m.decisions = msg.decisions
	m.questions = msg.questions
	slices.SortFunc(m.decisions, func(a, b decision.Decision) int { return cmp.Compare(a.ID, b.ID) })
	slices.SortFunc(m.questions, func(a, b question.Question) int { return cmp.Compare(a.ID, b.ID) })
	releases := slices.Clone(msg.releases)
	slices.SortFunc(releases, func(a, b release.Detail) int {
		if a.Release.Status != b.Release.Status {
			if a.Release.Status == release.StatusPlanned {
				return -1
			}
			if b.Release.Status == release.StatusPlanned {
				return 1
			}
		}
		return cmp.Compare(a.Release.ID, b.Release.ID)
	})
	m.drawer.SetRecords(m.decisions, m.questions)
	if m.pendingQuestion.Valid() {
		m.drawer.SelectQuestion(m.pendingQuestion)
		m.pendingQuestion = 0
	}
	m.glance.SetCatalog(m.questions, releases, nil)
	m.releases.SetRecords(msg.releases, nil)
	if m.pendingRelease.Valid() {
		m.releases.SelectID(m.pendingRelease)
		m.pendingRelease = 0
	}
	m.form.ClampScopePicker()
	m.syncCatalog()
}

// startSearch gives the keyboard to the tree's search line. The previous query
// is kept so / can refine an applied filter.
func (m *Model) startSearch() {
	m.finder.Close()
	m.closeDrawer()
	m.inspect.SetActionError("")
	m.tree.StartSearch()
	m.focus = FocusTree
	m.relayout()
}

// startFilter gives the tree card to the filter. The filter keeps the tiles'
// state behind it, so closing the card returns to the same selection.
func (m *Model) startFilter() {
	m.finder.Close()
	m.closeDrawer()
	m.inspect.SetActionError("")
	m.tree.OpenFilter()
	m.focus = FocusTree
	m.relayout()
}

// treeKey routes a key to the tree and loads the detail of the new selection.
func (m *Model) treeKey(msg tea.Msg) tea.Cmd {
	before := m.tree.SelectedID()
	_ = m.tree.Update(msg)
	return m.afterTree(before, true)
}

// searchKey routes a key to the tree's query line. A live filter leaves the
// scroll and error state to the detail reply.
func (m *Model) searchKey(msg tea.Msg) tea.Cmd {
	before := m.tree.SelectedID()
	_ = m.tree.Update(msg)
	return m.afterTree(before, false)
}

// startFinder gives the inspector to the cross-project FIND card without
// disturbing the project-local tree filter.
func (m *Model) startFinder() tea.Cmd {
	m.closeDrawer()
	m.tree.StopSearch()
	m.inspect.SetActionError("")
	m.finder.Open()
	m.focus = FocusInspector
	m.relayout()
	if m.catalog == nil {
		m.finder.SetError(errGlobalSearchUnavailable)
	}
	return nil
}

// handleFinderKey owns the keyboard while the FIND card is open. Printable
// text edits the query; arrows move the result selection; Enter opens a task.
func (m Model) handleFinderKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.Code {
	case tea.KeyEscape:
		m.finder.Close()
		m.focus = FocusTree
		m.relayout()
		return m, nil
	case tea.KeyEnter:
		return m, m.openFinderResult()
	}
	changed, cmd := m.finder.Update(msg)
	if changed {
		return m, m.findCmd(m.finder.Query())
	}
	return m, cmd
}

// findCmd runs one cross-project query. The generation lets the root discard a
// slower answer that belongs to an older query.
func (m *Model) findCmd(query string) tea.Cmd {
	m.findGeneration++
	generation := m.findGeneration
	if strings.TrimSpace(query) == "" {
		m.finder.Reset()
		return nil
	}
	if m.catalog == nil {
		m.finder.SetError(errGlobalSearchUnavailable)
		return nil
	}
	m.finder.SetLoading()
	catalog, ctx := m.catalog, m.ctx
	return func() tea.Msg {
		results, err := catalog.Search(ctx, query, 20)
		return findMsg{generation: generation, results: results, err: err}
	}
}

// applyFind stores a query answer unless a newer query already superseded it.
func (m *Model) applyFind(msg findMsg) tea.Cmd {
	if msg.generation != m.findGeneration || !m.finder.IsOpen() {
		return nil
	}
	if msg.err != nil {
		m.finder.SetError(msg.err)
		return nil
	}
	m.finder.SetResults(msg.results)
	return nil
}

// openFinderResult jumps to a task in the current project. Results from other
// projects and non-task records stay inspectable but read-only.
func (m *Model) openFinderResult() tea.Cmd {
	result, ok := m.finder.Selected()
	if !ok {
		return nil
	}
	if result.Kind != search.KindTask {
		m.finder.SetNotice("This record is read-only here. Open it from its drawer or the CLI.")
		return nil
	}

	id, err := core.ParseTaskID(result.ID)
	if err != nil {
		m.finder.SetNotice(err.Error())
		return nil
	}
	if result.ProjectID != m.project.ID {
		name := result.ProjectName
		if name == "" {
			name = result.ProjectID.String()
		}
		m.finder.SetNotice(result.ID + " belongs to " + name + "; this shell is scoped to " + m.project.Name + ".")
		return nil
	}

	m.finder.Close()
	m.tree.ResetSearch()
	m.tree.ExpandAncestors(id)
	if !m.tree.SelectID(id) {
		m.inspect.SetActionError("task " + id.String() + " is not in this project")
		return nil
	}
	m.focus = FocusTree
	m.relayout()
	m.trackSelection(true)
	return m.detailCmd()
}

// openAttachmentDrawer lists the selected task's files in the inspector.
func (m *Model) openAttachmentDrawer() tea.Cmd {
	selected, ok := m.tree.Selected()
	if !ok {
		return nil
	}
	m.finder.Close()
	if !m.drawer.Toggle(drawer.KindAttachments) {
		m.focus = FocusTree
		m.relayout()
		return nil
	}
	m.focus = FocusInspector
	m.tree.StopSearch()
	m.inspect.SetActionError("")
	detail := m.inspect.Detail()
	if detail.Task.ID == selected.ID {
		m.drawer.SetAttachments(selected.ID, detail.Attachments)
		m.relayout()
		return nil
	}
	m.drawer.SetAttachmentsLoading(selected.ID)
	m.relayout()
	return m.detailCmd()
}

// afterTree syncs the inspector with the tree and asks for the new detail.
func (m *Model) afterTree(before core.TaskID, reset bool) tea.Cmd {
	m.trackSelection(reset)
	if m.tree.SelectedID() != before && m.tree.SelectedID().Valid() {
		return m.detailCmd()
	}
	return nil
}

// trackSelection hands the tree's selection to the inspector. Keyboard and
// mouse navigation reset the scroll window; the search and load paths leave it
// to the detail reply.
func (m *Model) trackSelection(reset bool) {
	selected, ok := m.tree.Selected()
	if m.drawer.Open() && m.drawer.Kind() == drawer.KindAttachments {
		switch {
		case !ok:
			m.drawer.SetAttachmentsLoading(0)
		case m.drawer.AttachmentTask() != selected.ID:
			m.drawer.SetAttachmentsLoading(selected.ID)
		}
	}
	if reset {
		m.inspect.Select(selected, ok)
		return
	}
	m.inspect.SetSelection(selected, ok)
}

// nowTime reads the injected clock.
func (m Model) nowTime() time.Time {
	if m.now == nil {
		return time.Now()
	}
	return m.now()
}

// inFlight counts tasks currently being worked.
func (m Model) inFlight() int {
	count := 0
	for _, t := range m.tasks {
		if t.Status == task.StatusInProgress {
			count++
		}
	}
	return count
}

// held counts tasks waiting on the human: blocked or awaiting review.
func (m Model) held() int {
	count := 0
	for _, t := range m.tasks {
		if t.Status == task.StatusBlocked || t.Status == task.StatusAwaitingReview {
			count++
		}
	}
	return count
}

// freshness is the time since the newest movement on the ledger.
func (m Model) freshness() string {
	var latest time.Time
	for _, t := range m.tasks {
		if t.UpdatedAt.After(latest) {
			latest = t.UpdatedAt
		}
	}
	if latest.IsZero() {
		return ""
	}
	age := m.nowTime().Sub(latest)
	if age < time.Minute {
		return "updated just now"
	}
	return "updated " + render.FormatSpan(age) + " ago"
}

// applyAction runs an action shared by the keyboard and the footer hints.
func (m *Model) applyAction(a action) tea.Cmd {
	switch a {
	case actionQuit:
		return tea.Quit
	case actionPane:
		if m.focus == FocusTree {
			m.focus = FocusInspector
		} else {
			m.focus = FocusTree
		}
		m.relayout()
		return nil
	case actionRefresh:
		m.refreshing = true
		commands := []tea.Cmd{m.loadCmd(), m.startTicks()}
		if m.finder.IsOpen() {
			if cmd := m.findCmd(m.finder.Query()); cmd != nil {
				commands = append(commands, cmd)
			}
		}
		if m.catalog != nil {
			m.recordsLoading = true
			m.syncCatalog()
			commands = append(commands, m.recordsCmd(), m.attachmentsCmd())
		}
		return tea.Batch(commands...)
	default:
		return nil
	}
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

// formUpdate routes a message to the open form and loads the records the scope
// picker needs.
func (m *Model) formUpdate(msg tea.Msg) tea.Cmd {
	wasPreview := m.form.Previewing()
	cmd := m.form.Update(msg)
	if m.form.Previewing() != wasPreview {
		m.relayout()
	}
	need := m.form.TakeCatalogNeed()
	if !m.form.Open() {
		m.focus = FocusTree
		m.relayout()
	}
	if need && m.catalog != nil {
		if cmd == nil {
			return m.beginRecords()
		}
		return tea.Batch(cmd, m.beginRecords())
	}
	return cmd
}
