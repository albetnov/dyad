// Package glance renders the Glance page: the project cover, the fourteen-day
// intake tally, and the ranked ledger queues. It owns its focus, tab, and
// selection state and performs no I/O; the root wires data and actions.
package glance

import (
	"context"
	"time"

	"github.com/albetnov/dyad/internal/attachment"
	readglance "github.com/albetnov/dyad/internal/glance"
	"github.com/albetnov/dyad/internal/pathcomplete"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/theme"
)

// Kind identifies one ranked queue and the card that shows it.
type Kind int

const (
	// KindTasks is the open-task queue.
	KindTasks Kind = iota
	// KindQuestions is the open-question queue.
	KindQuestions
	// KindReleases is the release queue.
	KindReleases
	// KindFiles is the attachment queue.
	KindFiles
	kindCount
)

// Title is the queue's card name.
func (k Kind) Title() string {
	switch k {
	case KindQuestions:
		return "QUESTIONS"
	case KindReleases:
		return "RELEASES"
	case KindFiles:
		return "FILES"
	default:
		return "TASKS"
	}
}

// Tab is the queue's constrained tab label.
func (k Kind) Tab() string {
	switch k {
	case KindQuestions:
		return "questions"
	case KindReleases:
		return "releases"
	case KindFiles:
		return "files"
	default:
		return "tasks"
	}
}

type layoutMode int

const (
	modeWide layoutMode = iota
	modeCompact
	modeNarrow
	modeFloor
)

// Model is the Glance page component.
type Model struct {
	styles theme.Styles
	keys   keys.Map
	now    func() time.Time

	width, height int
	active        bool

	project project.Project

	tasks       []task.Task
	questions   []question.Question
	releases    []release.Detail
	attachments []attachment.Attachment

	rankedTasks       []task.Task
	rankedQuestions   []question.Question
	rankedReleases    []release.Detail
	rankedAttachments []attachment.Attachment
	activity          readglance.Activity
	band              readglance.StatusBand

	ledgerLoaded  bool
	catalogLoaded bool
	filesLoaded   bool
	catalogErr    error
	filesErr      error

	focus Kind
	index [kindCount]int

	descCache descriptionCache

	modal modalKind

	profile       field
	profileErr    string
	profileSaving bool
	preview       bool
	previewScroll int

	writer ProjectWriter
	files  FileAdder

	completer *pathcomplete.Completer

	path          field
	caption       field
	pathFocused   bool
	suggestions   []pathcomplete.Suggestion
	suggestIndex  int
	suggestTotal  int
	suggestGen    int
	suggesting    bool
	suggestErr    error
	suggestCancel context.CancelFunc

	addErr    string
	addSaving bool

	detail *attachment.Attachment
}

type descriptionCache struct {
	text  string
	width int
	lines []string
	ready bool
}

// New builds an empty Glance page.
func New(styles theme.Styles, binds keys.Map, now func() time.Time) Model {
	if now == nil {
		now = time.Now
	}
	return Model{
		styles: styles,
		keys:   binds,
		now:    now,
		focus:  KindTasks,
	}
}

// SetStyles swaps the tokens after the terminal reported its ground.
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
	m.descCache = descriptionCache{}
}

// SetGeometry sets the page's terminal cell size.
func (m *Model) SetGeometry(width, height int) {
	m.width = width
	m.height = height
	for kind := Kind(0); kind < kindCount; kind++ {
		m.index[kind] = clamp(m.index[kind], 0, max(0, m.length(kind)-1))
	}
}

// SetActive records whether the page owns the keyboard. A modal over the page
// leaves every card rounded.
func (m *Model) SetActive(active bool) {
	m.active = active
}

// SetLedger replaces the project cover and task snapshot.
func (m *Model) SetLedger(found project.Project, tasks []task.Task) {
	m.project = found
	m.tasks = tasks
	m.ledgerLoaded = true
	m.rebuild()
}

// SetCatalog replaces open questions and releases for the drawers and queues.
func (m *Model) SetCatalog(questions []question.Question, releases []release.Detail, err error) {
	m.catalogLoaded = true
	m.catalogErr = err
	if err == nil {
		m.questions = questions
		m.releases = releases
	}
	m.rebuild()
}

// SetFiles replaces the project and task attachment snapshot.
func (m *Model) SetFiles(attachments []attachment.Attachment, err error) {
	m.filesLoaded = true
	m.filesErr = err
	if err == nil {
		m.attachments = attachments
	}
	m.rebuild()
}

func (m *Model) rebuild() {
	m.rankedTasks = readglance.Tasks(m.tasks)
	m.rankedQuestions = readglance.Questions(m.questions)
	m.rankedReleases = readglance.Releases(m.releases)
	m.rankedAttachments = readglance.Attachments(m.attachments)
	m.activity = readglance.Tally(m.now(), m.tasks, m.questions, m.releases, m.attachments)
	m.band = readglance.Band(m.tasks)
	for kind := Kind(0); kind < kindCount; kind++ {
		m.index[kind] = clamp(m.index[kind], 0, max(0, m.length(kind)-1))
	}
}

// Focus returns the queue that owns the keyboard.
func (m Model) Focus() Kind {
	return m.focus
}

// Move changes the selected row inside the focused queue.
func (m *Model) Move(delta int) bool {
	length := m.length(m.focus)
	if length == 0 {
		return false
	}
	next := clamp(m.index[m.focus]+delta, 0, length-1)
	if next == m.index[m.focus] {
		return false
	}
	m.index[m.focus] = next
	return true
}

// NextQueue advances the focus to the next or previous queue.
func (m *Model) NextQueue(delta int) bool {
	next := (int(m.focus) + delta + int(kindCount)) % int(kindCount)
	kind := Kind(next)
	if kind == m.focus {
		return false
	}
	m.focus = kind
	return true
}

// Index returns the remembered row index for kind.
func (m Model) Index(kind Kind) int {
	return m.index[kind]
}

// SelectRow focuses kind and selects index.
func (m *Model) SelectRow(kind Kind, index int) bool {
	length := m.length(kind)
	if length == 0 {
		return false
	}
	changed := m.focus != kind || m.index[kind] != index
	m.focus = kind
	m.index[kind] = clamp(index, 0, length-1)
	return changed
}

// FocusedLength is the number of rows in the focused queue.
func (m Model) FocusedLength() int {
	return m.length(m.focus)
}

// SelectedTask returns the selected open task.
func (m Model) SelectedTask() (task.Task, bool) {
	index := m.index[KindTasks]
	if index < 0 || index >= len(m.rankedTasks) {
		return task.Task{}, false
	}
	return m.rankedTasks[index], true
}

// SelectedQuestion returns the selected open question.
func (m Model) SelectedQuestion() (question.Question, bool) {
	index := m.index[KindQuestions]
	if index < 0 || index >= len(m.rankedQuestions) {
		return question.Question{}, false
	}
	return m.rankedQuestions[index], true
}

// SelectedRelease returns the selected release.
func (m Model) SelectedRelease() (release.Detail, bool) {
	index := m.index[KindReleases]
	if index < 0 || index >= len(m.rankedReleases) {
		return release.Detail{}, false
	}
	return m.rankedReleases[index], true
}

// SelectedAttachment returns the selected stored file.
func (m Model) SelectedAttachment() (attachment.Attachment, bool) {
	index := m.index[KindFiles]
	if index < 0 || index >= len(m.rankedAttachments) {
		return attachment.Attachment{}, false
	}
	return m.rankedAttachments[index], true
}

func (m Model) length(kind Kind) int {
	switch kind {
	case KindQuestions:
		return len(m.rankedQuestions)
	case KindReleases:
		return len(m.rankedReleases)
	case KindFiles:
		return len(m.rankedAttachments)
	default:
		return len(m.rankedTasks)
	}
}

func (m Model) mode() layoutMode {
	switch {
	case m.width >= 100 && m.height >= 28:
		return modeWide
	case m.width >= 80 && m.height >= 20:
		return modeCompact
	case m.width >= minFrameWidth && m.height >= 20:
		return modeNarrow
	default:
		return modeFloor
	}
}

const minFrameWidth = 60

type rect struct {
	x, y, w, h int
}

// headerHeight is the height of the combined GLANCE card. It is sized by its
// content, not stretched to the terminal: on tall screens the queues take the
// reclaimed rows.
func (m Model) headerHeight() int {
	body := m.height - 2
	switch m.mode() {
	case modeWide:
		return clamp(body-18, 8, 10)
	case modeCompact:
		return 9
	case modeNarrow:
		return 8
	default:
		return body
	}
}

func (m Model) rowWidth() int {
	return clamp(m.width*40/100, 30, 56)
}

// headerSplit divides the combined card between the cover and the tally.
func (m Model) headerSplit(contentWidth int) int {
	return clamp(contentWidth*42/100, 26, 54)
}

// rects returns the combined header, the queue cards, and the constrained
// ledger. One queue rect per Kind is returned for hit testing.
func (m Model) rects() (header rect, lists [kindCount]rect, ledger rect) {
	body := m.height - 2
	top := m.headerHeight()
	switch m.mode() {
	case modeWide:
		header = rect{x: 0, y: 0, w: m.width, h: top}
		leftW := m.rowWidth()
		remaining := body - top - 2
		first := remaining / 2
		second := remaining - first
		lists[KindTasks] = rect{x: 0, y: top + 1, w: leftW, h: first}
		lists[KindQuestions] = rect{x: leftW + 1, y: top + 1, w: m.width - leftW - 1, h: first}
		lists[KindReleases] = rect{x: 0, y: top + 1 + first + 1, w: leftW, h: second}
		lists[KindFiles] = rect{x: leftW + 1, y: top + 1 + first + 1, w: m.width - leftW - 1, h: second}
	case modeCompact:
		header = rect{x: 0, y: 0, w: m.width, h: top}
		ledger = rect{x: 0, y: top + 1, w: m.width, h: body - top - 1}
	case modeNarrow:
		header = rect{x: 0, y: 0, w: m.width, h: top}
		ledger = rect{x: 0, y: top + 1, w: m.width, h: body - top - 1}
	default:
		ledger = rect{x: 0, y: 0, w: m.width, h: body}
	}
	return header, lists, ledger
}

func (m Model) listRows(cardHeight int) int {
	return max(1, cardHeight-2)
}

func (m Model) start(kind Kind, rows int) int {
	length := m.length(kind)
	if length <= rows {
		return 0
	}
	start := m.index[kind] - rows/2
	return clamp(start, 0, length-rows)
}

func (m Model) marker(kind Kind, start, rows int) int {
	if !m.active || m.focus != kind {
		return -1
	}
	index := m.index[kind] - start
	if index < 0 || index >= rows {
		return -1
	}
	return index
}

// ActiveCard reports whether kind's card is drawn as the file in hand.
func (m Model) ActiveCard(kind Kind) bool {
	if !m.active {
		return false
	}
	if m.mode() == modeWide {
		return m.focus == kind
	}
	return true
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
