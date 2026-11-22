// Package drawer renders the decision, question, and attachment drawers: the
// record list above a hairline and the selected record's detail below it.
package drawer

import (
	"slices"
	"sort"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/termimage"
	"github.com/albetnov/dyad/internal/tui/theme"
)

// previewKind selects what the attachment reader shows.
type previewKind int

const (
	// previewText is the plain text or Markdown reader.
	previewText previewKind = iota
	// previewImage is the inline raster image reader.
	previewImage
)

// Kind identifies the record list occupying the inspector.
type Kind int

const (
	// KindNone means no drawer is open.
	KindNone Kind = iota
	// KindDecisions lists the project's architectural decisions.
	KindDecisions
	// KindQuestions lists the project's open questions.
	KindQuestions
	// KindAttachments lists the selected task's stored files.
	KindAttachments
)

type controlKind int

const (
	controlNone controlKind = iota
	controlFilter
	controlSort
)

type questionFilter int

const (
	questionOpen questionFilter = iota
	questionResolved
	questionAll
)

type questionSort int

const (
	questionPriority questionSort = iota
	questionNewest
	questionOldest
)

type decisionFilter int

const (
	decisionAll decisionFilter = iota
	decisionProposed
	decisionAccepted
	decisionRejected
	decisionSuperseded
)

type decisionSort int

const (
	decisionLifecycle decisionSort = iota
	decisionNewest
	decisionOldest
)

// previewState is the attachment reader that replaces the list and detail
// while it is open. The attachment revision is immutable, so its raw lines and
// rendered cache stay valid until the reader closes.
type previewState struct {
	active     bool
	loading    bool
	kind       previewKind
	attachment attachment.Attachment
	data       []byte
	lines      []string
	size       int64
	truncated  bool
	sections   []attachment.MarkdownSection
	section    int
	offsets    []int
	toc        bool
	offset     int
	tocOffset  int
	err        error
	cache      previewCache

	// image holds the decoded preview and the cell grid the placeholder block
	// occupies. The id is derived from the revision and used by the shell's
	// graphics commands.
	image     attachment.ImagePreview
	imageID   uint32
	imageCols int
	imageRows int
}

// Model is the drawer component: it owns the open kind, the record snapshot it
// lists, the selection, and both scroll windows.
type Model struct {
	styles theme.Styles
	keys   keys.Map

	kind           Kind
	allDecisions   []decision.Decision
	allQuestions   []question.Question
	decisions      []decision.Decision
	questions      []question.Question
	attachments    []attachment.Attachment
	attachmentTask core.TaskID

	index  int
	offset int
	detail int

	questionFilter questionFilter
	questionSort   questionSort
	decisionFilter decisionFilter
	decisionSort   decisionSort
	control        controlKind
	controlIndex   int

	preview previewState
	notice  error

	loaded       bool
	loading      bool
	err          error
	imageSupport bool
	imageProfile colorprofile.Profile

	focus bool

	width int
	rows  int
}

// New builds a closed drawer.
func New(styles theme.Styles, binds keys.Map) Model {
	return Model{styles: styles, keys: binds, width: 1, rows: 1}
}

// SetStyles swaps the style tokens after the terminal reported its ground.
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
	m.preview.cache = previewCache{}
	m.layoutImage()
}

// SetImageSupport records whether the terminal can draw inline images. It
// changes the detail copy and the Enter action, not the record list.
func (m *Model) SetImageSupport(supported bool) {
	m.imageSupport = supported
}

// SetImageProfile records the color profile that addresses the image id. It
// changes every placeholder cell, so the reader's cache is not involved.
func (m *Model) SetImageProfile(profile colorprofile.Profile) {
	m.imageProfile = profile
}

// SetFocus records whether the drawer owns the keyboard.
func (m *Model) SetFocus(focused bool) {
	m.focus = focused
}

// SetGeometry sets the card's text area.
func (m *Model) SetGeometry(width, rows int) {
	m.width = max(1, width)
	m.rows = max(1, rows)
	m.preview.cache = previewCache{}
	m.layoutImage()
}

// Toggle opens the drawer on kind, or closes it when it already shows that
// kind. It reports whether the drawer is now open.
func (m *Model) Toggle(kind Kind) bool {
	if m.kind == kind {
		m.Close()
		return false
	}
	m.kind = kind
	m.index = 0
	m.offset = 0
	m.detail = 0
	m.control = controlNone
	m.err = nil
	m.loading = false
	m.notice = nil
	m.preview = previewState{}
	if kind != KindAttachments {
		m.attachments = nil
		m.attachmentTask = 0
	}
	return true
}

// Close drops the drawer, keeping the loaded records.
func (m *Model) Close() {
	m.kind = KindNone
	m.index = 0
	m.offset = 0
	m.detail = 0
	m.control = controlNone
	m.err = nil
	m.loading = false
	m.notice = nil
	m.preview = previewState{}
}

// Open reports whether a drawer occupies the inspector.
func (m *Model) Open() bool {
	return m.kind != KindNone
}

// Kind is the record list currently open.
func (m *Model) Kind() Kind {
	return m.kind
}

// SetRecords replaces the listed records.
func (m *Model) SetRecords(decisions []decision.Decision, questions []question.Question) {
	selected := m.selectedID()
	m.loading = false
	m.err = nil
	m.loaded = true
	m.allDecisions = slices.Clone(decisions)
	m.allQuestions = slices.Clone(questions)
	m.applyRecords(selected)
	m.detail = 0
	m.ensureVisible()
}

// SelectQuestion moves the question drawer's selection to id.
func (m *Model) SelectQuestion(id core.QuestionID) bool {
	if m.kind != KindQuestions {
		return false
	}
	for index, item := range m.questions {
		if item.ID == id {
			m.index = index
			m.detail = 0
			m.ensureVisible()
			return true
		}
	}
	// Queue links can point at a resolved question while the drawer is filtered
	// to open questions. Reveal it and keep the link useful.
	if m.questionFilter != questionAll {
		m.questionFilter = questionAll
		m.applyRecords(0)
		for index, item := range m.questions {
			if item.ID == id {
				m.index = index
				m.detail = 0
				m.ensureVisible()
				return true
			}
		}
	}
	return false
}

// ControlsOpen reports whether the drawer is choosing a filter or sort order.
func (m *Model) ControlsOpen() bool { return m.control != controlNone }

// CancelControls returns from a drawer filter/sort picker to the record list.
func (m *Model) CancelControls() bool {
	if !m.ControlsOpen() {
		return false
	}
	m.control = controlNone
	return true
}

// OpenFilter opens the question or decision filter picker.
func (m *Model) OpenFilter() bool { return m.openControl(controlFilter) }

// OpenSort opens the question or decision sort picker.
func (m *Model) OpenSort() bool { return m.openControl(controlSort) }

func (m *Model) openControl(kind controlKind) bool {
	if m.kind != KindQuestions && m.kind != KindDecisions {
		return false
	}
	m.control = kind
	m.controlIndex = m.activeControlIndex()
	return true
}

func (m *Model) activeControlIndex() int {
	if m.kind == KindQuestions {
		if m.control == controlFilter {
			return int(m.questionFilter)
		}
		return int(m.questionSort)
	}
	if m.control == controlFilter {
		return int(m.decisionFilter)
	}
	return int(m.decisionSort)
}

// ControlOptions returns the labels shown by the active picker.
func (m *Model) ControlOptions() []string {
	if m.kind == KindQuestions {
		if m.control == controlFilter {
			return []string{"Open", "Resolved", "All"}
		}
		if m.control == controlSort {
			return []string{"Priority", "Newest", "Oldest"}
		}
	}
	if m.kind == KindDecisions {
		if m.control == controlFilter {
			return []string{"All", "Proposed", "Accepted", "Rejected", "Superseded"}
		}
		if m.control == controlSort {
			return []string{"Lifecycle", "Newest", "Oldest"}
		}
	}
	return nil
}

// ActiveFilter and ActiveSort name the selected choices for the drawer header.
func (m *Model) ActiveFilter() string {
	if m.kind == KindQuestions {
		return []string{"OPEN", "RESOLVED", "ALL"}[m.questionFilter]
	}
	if m.kind == KindDecisions {
		return []string{"ALL", "PROPOSED", "ACCEPTED", "REJECTED", "SUPERSEDED"}[m.decisionFilter]
	}
	return ""
}

func (m *Model) ActiveSort() string {
	if m.kind == KindQuestions {
		return []string{"PRIORITY", "NEWEST", "OLDEST"}[m.questionSort]
	}
	if m.kind == KindDecisions {
		return []string{"LIFECYCLE", "NEWEST", "OLDEST"}[m.decisionSort]
	}
	return ""
}

// SelectAttachment moves the attachment drawer's selection to id.
func (m *Model) SelectAttachment(id core.AttachmentID) bool {
	if m.kind != KindAttachments {
		return false
	}
	for index, item := range m.attachments {
		if item.ID == id {
			m.index = index
			m.detail = 0
			m.notice = nil
			m.preview = previewState{}
			m.ensureVisible()
			return true
		}
	}
	return false
}

// SelectedAttachment returns the file under the attachment selection.
func (m *Model) SelectedAttachment() (attachment.Attachment, bool) {
	if m.kind != KindAttachments || m.index < 0 || m.index >= len(m.attachments) {
		return attachment.Attachment{}, false
	}
	return m.attachments[m.index], true
}

// SetPreviewLoading opens the text reader on item and marks its bytes as
// loading.
func (m *Model) SetPreviewLoading(item attachment.Attachment) {
	m.notice = nil
	m.preview = previewState{active: true, loading: true, kind: previewText, attachment: item}
}

// SetImageLoading opens the image reader on item and marks its bytes as
// loading.
func (m *Model) SetImageLoading(item attachment.Attachment) {
	m.notice = nil
	m.preview = previewState{
		active:     true,
		loading:    true,
		kind:       previewImage,
		attachment: item,
		imageID:    termimage.ImageID(uint32(item.ID)),
	}
	m.layoutImage()
}

// SetImagePreview fills the image reader. The message is ignored when the
// reader closed or moved to another file while the read was in flight.
func (m *Model) SetImagePreview(preview attachment.ImagePreview, err error) {
	if !m.preview.active || m.preview.kind != previewImage || m.kind != KindAttachments {
		return
	}
	if preview.Attachment.ID.Valid() && preview.Attachment.ID != m.preview.attachment.ID {
		return
	}
	m.preview.loading = false
	m.preview.err = err
	m.preview.image = preview
	if err == nil {
		m.preview.attachment = preview.Attachment
	}
	m.layoutImage()
}

// ImageMode reports whether the open reader shows an image.
func (m *Model) ImageMode() bool {
	return m.kind == KindAttachments && m.preview.active && m.preview.kind == previewImage
}

// ImagePreviewID is the terminal image id the reader holds, or zero.
func (m *Model) ImagePreviewID() (uint32, bool) {
	if !m.ImageMode() || m.preview.imageID == 0 {
		return 0, false
	}
	return m.preview.imageID, true
}

// ImagePlacement is the image id and the cell rectangle its placeholder block
// occupies. It reports false until the bytes and the geometry are ready.
func (m *Model) ImagePlacement() (id uint32, cols, rows int, ok bool) {
	p := m.preview
	if !m.ImageMode() || p.loading || p.err != nil || p.imageID == 0 ||
		p.imageCols <= 0 || p.imageRows <= 0 {
		return 0, 0, 0, false
	}
	return p.imageID, p.imageCols, p.imageRows, true
}

// layoutImage fits the image into the card's content area, reserving one row
// for the format and size line when the card has room.
func (m *Model) layoutImage() {
	p := &m.preview
	p.imageCols, p.imageRows = 0, 0
	if !p.active || p.kind != previewImage || p.loading || p.err != nil ||
		p.image.Width <= 0 || p.image.Height <= 0 {
		return
	}
	rows := m.imageAreaRows()
	if rows <= 0 || m.width <= 0 {
		return
	}
	p.imageCols, p.imageRows = termimage.Grid(p.image.Width, p.image.Height, m.width, rows)
}

// imageAreaRows is the image's row budget after the notice and metadata line.
func (m *Model) imageAreaRows() int {
	rows := m.rows - len(m.noticeLines(m.width))
	if rows <= 0 {
		return 0
	}
	if m.imageMetaVisible() {
		rows--
	}
	return max(1, rows)
}

// imageMetaVisible reserves the bottom line for the source format and size.
func (m *Model) imageMetaVisible() bool {
	return m.rows-len(m.noticeLines(m.width)) >= 6 && m.width >= 20
}

// SetPreview fills the reader. The message is ignored when the reader closed
// or moved to another file while the read was in flight.
func (m *Model) SetPreview(preview attachment.Preview, err error) {
	if !m.preview.active || m.kind != KindAttachments {
		return
	}
	if preview.Attachment.ID.Valid() && preview.Attachment.ID != m.preview.attachment.ID {
		return
	}
	m.preview.loading = false
	m.preview.err = err
	m.preview.cache = previewCache{}
	m.preview.offset = 0
	m.preview.tocOffset = 0
	m.preview.section = 0
	m.preview.offsets = nil
	m.preview.toc = false
	m.preview.kind = previewText
	m.preview.image = attachment.ImagePreview{}
	m.preview.imageID = 0
	m.preview.imageCols = 0
	m.preview.imageRows = 0
	if err != nil {
		m.preview.data = nil
		m.preview.lines = nil
		m.preview.sections = nil
		return
	}
	m.preview.attachment = preview.Attachment
	m.preview.data = preview.Data
	m.preview.lines = attachment.TextLines(preview.Data)
	m.preview.size = preview.Size
	m.preview.truncated = preview.Truncated
	m.preview.sections = preview.Sections
}

// ClosePreview returns the drawer to its list and detail while keeping the
// attachment selection.
func (m *Model) ClosePreview() {
	m.preview = previewState{}
	m.notice = nil
}

// Previewing reports whether the attachment reader owns the card.
func (m *Model) Previewing() bool {
	return m.kind == KindAttachments && m.preview.active
}

// PreviewID is the revision the reader holds, or zero.
func (m *Model) PreviewID() core.AttachmentID {
	if !m.preview.active {
		return 0
	}
	return m.preview.attachment.ID
}

// HasSections reports whether the open Markdown reader has a table of
// contents.
func (m *Model) HasSections() bool {
	return m.preview.active && len(m.preview.sections) > 0
}

// TOCMode reports whether the reader is showing the full-width contents list.
func (m *Model) TOCMode() bool {
	return m.preview.active && m.preview.toc
}

// TOCVisible reports whether the selected section carries the tab.
func (m *Model) TOCVisible() bool {
	return m.preview.active && (m.preview.toc || m.railVisible())
}

// SetNotice records a failure that belongs above the drawer content, such as a
// system opener that cannot start.
func (m *Model) SetNotice(err error) {
	m.notice = err
	m.ensureVisible()
	m.layoutImage()
}

// SetAttachments replaces the file list for a selected task.
func (m *Model) SetAttachments(taskID core.TaskID, attachments []attachment.Attachment) {
	m.attachmentTask = taskID
	m.attachments = attachments
	m.loading = false
	m.err = nil
	m.loaded = true
	m.notice = nil
	m.preview = previewState{}
	m.detail = 0
	m.index = clamp(m.index, 0, max(0, m.Len()-1))
	m.ensureVisible()
}

// SetAttachmentsLoading marks a task's files as waiting for its bundle.
func (m *Model) SetAttachmentsLoading(taskID core.TaskID) {
	m.attachmentTask = taskID
	m.attachments = nil
	m.loading = true
	m.loaded = false
	m.err = nil
	m.notice = nil
	m.preview = previewState{}
	m.index = 0
	m.offset = 0
	m.detail = 0
}

// AttachmentTask is the task whose files the drawer lists, or zero.
func (m *Model) AttachmentTask() core.TaskID {
	return m.attachmentTask
}

// SetLoading marks the list as waiting for the catalog.
func (m *Model) SetLoading() {
	m.loading = true
	m.err = nil
}

// SetError records a catalog failure.
func (m *Model) SetError(err error) {
	m.loading = false
	m.err = err
}

// Loaded reports whether the catalog has answered once.
func (m *Model) Loaded() bool {
	return m.loaded
}

// Len is the number of records the open list holds.
func (m *Model) Len() int {
	switch m.kind {
	case KindDecisions:
		return len(m.decisions)
	case KindQuestions:
		return len(m.questions)
	case KindAttachments:
		return len(m.attachments)
	default:
		return 0
	}
}

func (m *Model) selectedID() int64 {
	switch m.kind {
	case KindDecisions:
		if m.index >= 0 && m.index < len(m.decisions) {
			return int64(m.decisions[m.index].ID)
		}
	case KindQuestions:
		if m.index >= 0 && m.index < len(m.questions) {
			return int64(m.questions[m.index].ID)
		}
	}
	return 0
}

func (m *Model) applyRecords(selected int64) {
	m.decisions = m.filterDecisions()
	m.questions = m.filterQuestions()
	if m.kind == KindDecisions && selected != 0 {
		for i := range m.decisions {
			if int64(m.decisions[i].ID) == selected {
				m.index = i
				break
			}
		}
	} else if m.kind == KindQuestions && selected != 0 {
		for i := range m.questions {
			if int64(m.questions[i].ID) == selected {
				m.index = i
				break
			}
		}
	}
	m.index = clamp(m.index, 0, max(0, m.Len()-1))
	m.offset = clamp(m.offset, 0, max(0, m.Len()-1))
}

func (m *Model) filterQuestions() []question.Question {
	items := make([]question.Question, 0, len(m.allQuestions))
	for _, item := range m.allQuestions {
		if (m.questionFilter == questionOpen && item.Status != question.StatusOpen) ||
			(m.questionFilter == questionResolved && item.Status != question.StatusResolved) {
			continue
		}
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if m.questionSort == questionPriority && a.Status != b.Status {
			return a.Status == question.StatusOpen
		}
		if m.questionSort == questionPriority && a.Priority != b.Priority {
			return questionPriorityRank(a.Priority) < questionPriorityRank(b.Priority)
		}
		return recordTimeOrder(a.CreatedAt, b.CreatedAt, a.ID, b.ID, m.questionSort == questionOldest)
	})
	return items
}

func (m *Model) filterDecisions() []decision.Decision {
	items := make([]decision.Decision, 0, len(m.allDecisions))
	for _, item := range m.allDecisions {
		if m.decisionFilter != decisionAll && !decisionFilterMatches(m.decisionFilter, item.Status) {
			continue
		}
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if m.decisionSort == decisionLifecycle && a.Status != b.Status {
			return decisionStatusRank(a.Status) < decisionStatusRank(b.Status)
		}
		return recordTimeOrder(a.CreatedAt, b.CreatedAt, a.ID, b.ID, m.decisionSort == decisionOldest)
	})
	return items
}

func recordTimeOrder[T ~int64](a, b time.Time, aid, bid T, oldest bool) bool {
	if !a.Equal(b) {
		if oldest {
			return a.Before(b)
		}
		return a.After(b)
	}
	if oldest {
		return aid < bid
	}
	return aid > bid
}

func questionPriorityRank(p question.Priority) int {
	switch p {
	case question.PriorityCritical:
		return 0
	case question.PriorityHigh:
		return 1
	case question.PriorityMedium:
		return 2
	default:
		return 3
	}
}

func decisionStatusRank(status decision.Status) int {
	switch status {
	case decision.StatusProposed:
		return 0
	case decision.StatusAccepted:
		return 1
	case decision.StatusRejected:
		return 2
	default:
		return 3
	}
}

func decisionFilterMatches(filter decisionFilter, status decision.Status) bool {
	switch filter {
	case decisionProposed:
		return status == decision.StatusProposed
	case decisionAccepted:
		return status == decision.StatusAccepted
	case decisionRejected:
		return status == decision.StatusRejected
	case decisionSuperseded:
		return status == decision.StatusSuperseded
	default:
		return true
	}
}

// Index is the selected record.
func (m *Model) Index() int {
	return m.index
}

// Move selects the record delta places away from the current one.
func (m *Model) Move(delta int) {
	m.moveTo(m.index + delta)
}

// Update applies one navigation key. It returns a command for symmetry with the
// other components; the drawer performs no I/O.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	press, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	if m.preview.active {
		m.updatePreview(press)
		return nil
	}
	if m.ControlsOpen() {
		options := m.ControlOptions()
		switch {
		case key.Matches(press, m.keys.Up):
			m.controlIndex = (m.controlIndex - 1 + len(options)) % len(options)
		case key.Matches(press, m.keys.Down):
			m.controlIndex = (m.controlIndex + 1) % len(options)
		case key.Matches(press, m.keys.Top):
			m.controlIndex = 0
		case key.Matches(press, m.keys.Bottom):
			m.controlIndex = len(options) - 1
		case key.Matches(press, m.keys.Toggle):
			m.applyControl()
		}
		return nil
	}
	if m.kind == KindQuestions || m.kind == KindDecisions {
		switch {
		case key.Matches(press, m.keys.DrawerFilter):
			m.OpenFilter()
			return nil
		case key.Matches(press, m.keys.DrawerSort):
			m.OpenSort()
			return nil
		}
	}
	switch {
	case key.Matches(press, m.keys.Up):
		m.Move(-1)
	case key.Matches(press, m.keys.Down):
		m.Move(1)
	case key.Matches(press, m.keys.PageUp):
		m.scrollDetail(-3)
	case key.Matches(press, m.keys.PageDown):
		m.scrollDetail(3)
	case key.Matches(press, m.keys.Top):
		m.moveTo(0)
	case key.Matches(press, m.keys.Bottom):
		m.moveTo(m.Len() - 1)
	}
	return nil
}

func (m *Model) applyControl() {
	selected := m.selectedID()
	if m.kind == KindQuestions {
		if m.control == controlFilter {
			m.questionFilter = questionFilter(m.controlIndex)
		} else {
			m.questionSort = questionSort(m.controlIndex)
		}
	} else if m.kind == KindDecisions {
		if m.control == controlFilter {
			m.decisionFilter = decisionFilter(m.controlIndex)
		} else {
			m.decisionSort = decisionSort(m.controlIndex)
		}
	}
	m.control = controlNone
	m.applyRecords(selected)
	m.ensureVisible()
}

// updatePreview owns the keys while the reader is open. Enter and Esc are
// handled by the shell because they change the surface rather than the scroll.
func (m *Model) updatePreview(press tea.KeyPressMsg) {
	if m.preview.loading || m.preview.err != nil {
		return
	}
	switch {
	case key.Matches(press, m.keys.TOC):
		if len(m.preview.sections) > 0 {
			m.preview.toc = !m.preview.toc
			m.preview.offset = m.sectionOffset()
			m.ensureTOCVisible()
		}
		return
	case key.Matches(press, m.keys.Fold):
		m.moveSection(-1)
		return
	case key.Matches(press, m.keys.Unfold):
		m.moveSection(1)
		return
	case key.Matches(press, m.keys.Top):
		if len(m.preview.sections) > 0 {
			m.selectSection(0)
		} else {
			m.preview.offset = 0
		}
		return
	case key.Matches(press, m.keys.Bottom):
		if len(m.preview.sections) > 0 {
			m.selectSection(len(m.preview.sections) - 1)
		} else {
			m.preview.offset = max(0, len(m.previewBody())-m.previewRows())
		}
		return
	}

	if m.preview.toc {
		switch {
		case key.Matches(press, m.keys.Up):
			m.moveSection(-1)
		case key.Matches(press, m.keys.Down):
			m.moveSection(1)
		case key.Matches(press, m.keys.PageUp):
			m.moveSection(-m.previewRows())
		case key.Matches(press, m.keys.PageDown):
			m.moveSection(m.previewRows())
		case key.Matches(press, m.keys.Toggle):
			m.preview.toc = false
			m.preview.offset = m.sectionOffset()
		}
		return
	}

	switch {
	case key.Matches(press, m.keys.Up):
		m.scrollPreview(-1)
	case key.Matches(press, m.keys.Down):
		m.scrollPreview(1)
	case key.Matches(press, m.keys.PageUp):
		m.scrollPreview(-max(1, m.previewRows()-1))
	case key.Matches(press, m.keys.PageDown):
		m.scrollPreview(max(1, m.previewRows()-1))
	case key.Matches(press, m.keys.Toggle):
		if len(m.preview.sections) > 0 {
			m.preview.toc = true
			m.ensureTOCVisible()
		}
	}
}

func (m *Model) selectSection(index int) {
	if len(m.preview.sections) == 0 {
		return
	}
	m.preview.section = clamp(index, 0, len(m.preview.sections)-1)
	m.preview.offset = m.sectionOffset()
	m.ensureTOCVisible()
}

// sectionOffset returns the rendered body offset of the selected section.
func (m *Model) sectionOffset() int {
	if len(m.preview.sections) == 0 {
		return 0
	}
	m.previewBody()
	index := clamp(m.preview.section, 0, len(m.preview.sections)-1)
	if index < len(m.preview.offsets) {
		return m.preview.offsets[index]
	}
	return 0
}

func (m *Model) moveSection(delta int) {
	m.selectSection(m.preview.section + delta)
}

func (m *Model) scrollPreview(delta int) {
	rows := m.previewRows()
	maximum := max(0, len(m.previewBody())-rows)
	m.preview.offset = clamp(m.preview.offset+delta, 0, maximum)
	m.syncSectionToOffset()
}

// syncSectionToOffset keeps the ToC selection on the section at the top of the
// body as the reader scrolls.
func (m *Model) syncSectionToOffset() {
	if len(m.preview.offsets) == 0 {
		return
	}
	section := 0
	for index, offset := range m.preview.offsets {
		if offset > m.preview.offset {
			break
		}
		section = index
	}
	m.preview.section = section
	m.ensureTOCVisible()
}

func (m *Model) ensureTOCVisible() {
	rows := m.previewRows()
	if rows <= 0 {
		return
	}
	if m.preview.section < m.preview.tocOffset {
		m.preview.tocOffset = m.preview.section
	}
	if m.preview.section >= m.preview.tocOffset+rows {
		m.preview.tocOffset = m.preview.section - rows + 1
	}
	m.preview.tocOffset = clamp(m.preview.tocOffset, 0, max(0, len(m.preview.sections)-rows))
}

// previewRows is the content height left below the notice banner.
func (m *Model) previewRows() int {
	return max(1, m.rows-len(m.noticeLines(m.width)))
}

func (m *Model) moveTo(index int) {
	length := m.Len()
	if length == 0 {
		m.index = 0
		m.offset = 0
		return
	}
	next := clamp(index, 0, length-1)
	if next != m.index {
		m.detail = 0
		m.notice = nil
	}
	m.index = next
	m.ensureVisible()
}

// scrollDetail moves the detail half independently of the record list.
func (m *Model) scrollDetail(delta int) {
	height := m.detailRows()
	content := len(m.detailLines(m.width))
	maximum := max(0, content-height)
	m.detail = clamp(m.detail+delta, 0, maximum)
}

func (m *Model) ensureVisible() {
	_, rows := m.window()
	if m.index < m.offset {
		m.offset = m.index
	}
	if m.index >= m.offset+rows {
		m.offset = m.index - rows + 1
	}
	m.offset = clamp(m.offset, 0, max(0, m.Len()-rows))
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
