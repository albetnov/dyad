package tui

import (
	"context"
	"sort"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/albetnov/dyad/internal/app"
	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/index"
)

type page uint8

const (
	pageGlance page = iota
	pageDocket
	pageTask
	pageDecisions
	pageDecision
	pageQuestions
	pageQuestion
	pageReleases
	pageRelease
	pageDiagnostics
	pageSearch
	pageActions
	pageHelp
)

type operation struct {
	action Action
	taskID string
}

type confirmation struct {
	title string
	body  string
	then  operation
	coord string
}

type Options struct {
	Color bool
}

type Model struct {
	ctx             context.Context
	backend         Backend
	options         Options
	styles          styles
	light           bool
	width           int
	height          int
	page            page
	returnPage      page
	loading         bool
	busy            bool
	loadError       string
	message         string
	data            Data
	taskID          string
	decisionID      string
	questionID      string
	questionsReturn page
	questionsAll    bool
	tasksAll        bool
	releaseID       string
	releasesReturn  page
	selected        int
	searchQuery     string
	searching       bool
	searchError     string
	searchResult    index.SearchResult
	searchMove      bool
	searchReturn    page
	markdownCache   map[string][]string
	collapsed       map[string]bool
	actions         []operation
	confirm         *confirmation
	scroll          int
	now             func() time.Time
	dashboard       *glanceDashboard
	dashboardW      int
	focusAttention  bool
	attentionIndex  int
}

type loadedMsg struct {
	data Data
	err  error
}

type searchedMsg struct {
	result index.SearchResult
	err    error
}

type operationDoneMsg struct {
	label string
	err   error
}

type initializedMsg struct{ err error }

type heartbeatTickMsg struct{}

type heartbeatDoneMsg struct{}

// sessionHeartbeater is an optional Backend capability: renew this
// session's own leases in the background (app.Backend implements it).
type sessionHeartbeater interface {
	HeartbeatSessionLeases(context.Context) error
}

func New(ctx context.Context, backend Backend, options Options) Model {
	if ctx == nil {
		ctx = context.Background()
	}
	return Model{
		ctx:           ctx,
		backend:       backend,
		options:       options,
		styles:        newStyles(options.Color, false),
		page:          pageGlance,
		loading:       true,
		markdownCache: make(map[string][]string),
		now:           time.Now,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(m.loadCmd(), tea.RequestBackgroundColor, m.heartbeatTickCmd())
}

func (m Model) heartbeatTickCmd() tea.Cmd {
	return tea.Tick(time.Minute, func(time.Time) tea.Msg { return heartbeatTickMsg{} })
}

func (m Model) heartbeatCmd() tea.Cmd {
	return func() tea.Msg {
		if hb, ok := m.backend.(sessionHeartbeater); ok {
			_ = hb.HeartbeatSessionLeases(m.ctx)
		}
		return heartbeatDoneMsg{}
	}
}

func (m Model) loadCmd() tea.Cmd {
	return func() tea.Msg {
		data, err := m.backend.Load(m.ctx)
		return loadedMsg{data: data, err: err}
	}
}

func (m Model) searchCmd(query string) tea.Cmd {
	return func() tea.Msg {
		result, err := m.backend.Search(m.ctx, query)
		return searchedMsg{result: result, err: err}
	}
}

func (m Model) operationCmd(op operation) tea.Cmd {
	return func() tea.Msg {
		err := m.backend.Act(m.ctx, op.action, op.taskID)
		return operationDoneMsg{label: string(op.action), err: err}
	}
}

func (m Model) coordinatorCmd(recover bool) tea.Cmd {
	return func() tea.Msg {
		var err error
		label := "Coordinator initialized"
		if recover {
			err = m.backend.RecoverCoordinator(m.ctx)
			label = "Coordinator recovered"
		} else {
			err = m.backend.BootstrapCoordinator(m.ctx)
		}
		return operationDoneMsg{label: label, err: err}
	}
}

func (m Model) initWorkspaceCmd() tea.Cmd {
	return func() tea.Msg {
		return initializedMsg{err: m.backend.InitWorkspace(m.ctx)}
	}
}

func (m Model) allTasks() []Task {
	return app.Tasks(m.data, m.collapsed)
}

func (m Model) tasks() []Task {
	all := m.allTasks()
	visible := make([]Task, 0, len(all))
	hiddenAt := -1
	for _, task := range all {
		if hiddenAt >= 0 {
			if task.Depth > hiddenAt {
				continue
			}
			hiddenAt = -1
		}
		visible = append(visible, task)
		if task.Collapsed && task.HasChildren {
			hiddenAt = task.Depth
		}
	}
	return visible
}

// visibleTasks returns the tasks the Docket list shows: every
// collapse-visible task when the All filter is on, otherwise ready tasks
// plus their ancestor chain so the tree and folding stay intact while
// non-ready sibling subtrees are hidden. Glance readiness uses tasks()
// directly and is unaffected by this filter.
func (m Model) visibleTasks() []Task {
	visible := m.tasks()
	if m.tasksAll {
		return visible
	}
	keep := make([]bool, len(visible))
	var stack []int
	for i, task := range visible {
		for len(stack) > 0 && visible[stack[len(stack)-1]].Depth >= task.Depth {
			stack = stack[:len(stack)-1]
		}
		if task.Ready {
			keep[i] = true
			for _, ancestor := range stack {
				keep[ancestor] = true
			}
		}
		stack = append(stack, i)
	}
	filtered := make([]Task, 0, len(visible))
	for i, task := range visible {
		if keep[i] {
			filtered = append(filtered, task)
		}
	}
	return filtered
}

func (m Model) readyTasks() []Task {
	ready := make([]Task, 0)
	for _, task := range m.tasks() {
		if task.Ready {
			ready = append(ready, task)
		}
	}
	return ready
}

func (m Model) selectedReadyTask() (Task, bool) {
	ready := m.readyTasks()
	if len(ready) == 0 {
		return Task{}, false
	}
	for _, task := range ready {
		if task.Document.ID == m.taskID {
			return task, true
		}
	}
	return ready[max(0, min(m.selected, len(ready)-1))], true
}

func (m *Model) selectReadyTask() {
	ready := m.readyTasks()
	if len(ready) == 0 {
		m.selected = 0
		return
	}
	for i, task := range ready {
		if task.Document.ID == m.taskID {
			m.selected = i
			return
		}
	}
	m.taskID = ready[0].Document.ID
	m.selected = 0
}

func taskFromList(tasks []Task, taskID string, selected int) (Task, bool) {
	for _, task := range tasks {
		if task.Document.ID == taskID {
			return task, true
		}
	}
	if len(tasks) == 0 {
		return Task{}, false
	}
	return tasks[max(0, min(selected, len(tasks)-1))], true
}

// selectedTask resolves the current task. On the Docket only
// filter-visible tasks resolve, so an empty Ready filter cannot leak a
// hidden task into the case file or actions; other pages (detail opened
// from search or Glance) fall back to the full task list.
func (m Model) selectedTask() (Task, bool) {
	if task, ok := taskFromList(m.visibleTasks(), m.taskID, m.selected); ok {
		if m.page == pageDocket {
			// Only tasks the filter shows may be selected here; the
			// index fallback inside taskFromList already stays within
			// the visible list.
			return task, true
		}
		if task.Document.ID == m.taskID {
			return task, true
		}
	}
	if m.page == pageDocket {
		return Task{}, false
	}
	return taskFromList(m.tasks(), m.taskID, m.selected)
}

func (m Model) questions() []document.Document {
	items := make([]document.Document, 0)
	for _, doc := range m.data.Snapshot.Documents {
		if doc.Kind == document.KindQuestion {
			items = append(items, doc)
		}
	}
	return items
}

// openQuestions returns open questions ordered critical first, then by
// priority, newest first within a priority, matching `dyad question list`.
func (m Model) openQuestions() []document.Document {
	items := make([]document.Document, 0)
	for _, doc := range m.questions() {
		if status, _ := doc.Fields["status"].(string); status == "open" {
			items = append(items, doc)
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if questionPriorityRank(a) != questionPriorityRank(b) {
			return questionPriorityRank(a) < questionPriorityRank(b)
		}
		aCreated, _ := a.Fields["created_at"].(string)
		bCreated, _ := b.Fields["created_at"].(string)
		if aCreated != bCreated {
			return aCreated > bCreated
		}
		return a.ID < b.ID
	})
	return items
}

func questionPriorityRank(doc document.Document) int {
	priority, _ := doc.Fields["priority"].(string)
	switch priority {
	case "critical":
		return 0
	case "high":
		return 1
	case "low":
		return 3
	default:
		return 2
	}
}

// visibleQuestions returns the questions the list shows: open only,
// or every question (open first, then resolved) when the filter
// toggle is on. Ordering within each group matches openQuestions.
func (m Model) visibleQuestions() []document.Document {
	if !m.questionsAll {
		return m.openQuestions()
	}
	items := m.questions()
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		aOpen := fieldString(a.Fields, "status", "") == "open"
		bOpen := fieldString(b.Fields, "status", "") == "open"
		if aOpen != bOpen {
			return aOpen
		}
		if questionPriorityRank(a) != questionPriorityRank(b) {
			return questionPriorityRank(a) < questionPriorityRank(b)
		}
		aCreated, _ := a.Fields["created_at"].(string)
		bCreated, _ := b.Fields["created_at"].(string)
		if aCreated != bCreated {
			return aCreated > bCreated
		}
		return a.ID < b.ID
	})
	return items
}

func (m Model) selectedQuestion() (document.Document, bool) {
	items := m.visibleQuestions()
	for _, item := range items {
		if item.ID == m.questionID {
			return item, true
		}
	}
	if len(items) == 0 {
		return document.Document{}, false
	}
	return items[max(0, min(m.selected, len(items)-1))], true
}

func (m Model) questionIndex() int {
	doc, ok := m.selectedQuestion()
	if !ok {
		return 0
	}
	for i, item := range m.visibleQuestions() {
		if item.ID == doc.ID {
			return i
		}
	}
	return 0
}

func (m Model) questionCounts() (open, critical int) {
	for _, doc := range m.openQuestions() {
		open++
		if priority, _ := doc.Fields["priority"].(string); priority == "critical" {
			critical++
		}
	}
	return open, critical
}

// questionLine renders one open question with its full text, priority,
// short identity, and anchor when recorded.
func (m Model) questionLine(doc document.Document) string {
	priority, _ := doc.Fields["priority"].(string)
	if priority == "" {
		priority = "medium"
	}
	text := fieldString(doc.Fields, "question", doc.ID)
	anchor := ""
	if taskID, _ := doc.Fields["task_id"].(string); taskID != "" {
		anchor += " · task " + shortID(taskID)
	}
	if releaseID, _ := doc.Fields["release_id"].(string); releaseID != "" {
		anchor += " · release " + shortID(releaseID)
	}
	return "[" + priority + "] " + shortID(doc.ID) + " " + text + anchor
}

// questionLines renders one line per open question. The card truncates
// each line to its body width.
func (m Model) questionLines(width int) []string {
	_ = width
	questions := m.openQuestions()
	lines := make([]string, 0, len(questions))
	for _, doc := range questions {
		lines = append(lines, m.questionLine(doc))
	}
	return lines
}

func (m Model) decisions() []document.Document {
	items := make([]document.Document, 0)
	for _, doc := range m.data.Snapshot.Documents {
		if doc.Kind == document.KindDecision {
			items = append(items, doc)
		}
	}
	return items
}

func (m Model) diagnostics() []document.Diagnostic {
	items := append([]document.Diagnostic(nil), m.data.Snapshot.Report.Diagnostics...)
	if m.data.Index != nil {
		items = append(items, m.data.Index.IndexDiagnostics...)
	}
	return items
}

func (m Model) selectedDecision() (document.Document, bool) {
	items := m.decisions()
	for _, item := range items {
		if item.ID == m.decisionID {
			return item, true
		}
	}
	if len(items) == 0 {
		return document.Document{}, false
	}
	return items[max(0, min(m.selected, len(items)-1))], true
}

// releases returns every release document, planned milestones before
// cut ones, newest first within each group.
func (m Model) releases() []document.Document {
	items := make([]document.Document, 0)
	for _, doc := range m.data.Snapshot.Documents {
		if doc.Kind == document.KindRelease {
			items = append(items, doc)
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if releaseRank(a) != releaseRank(b) {
			return releaseRank(a) < releaseRank(b)
		}
		aCreated, _ := a.Fields["created_at"].(string)
		bCreated, _ := b.Fields["created_at"].(string)
		if aCreated != bCreated {
			return aCreated > bCreated
		}
		return a.ID < b.ID
	})
	return items
}

func releaseRank(doc document.Document) int {
	if fieldString(doc.Fields, "status", "planned") == "cut" {
		return 1
	}
	return 0
}

func (m Model) selectedRelease() (document.Document, bool) {
	items := m.releases()
	for _, item := range items {
		if item.ID == m.releaseID {
			return item, true
		}
	}
	if len(items) == 0 {
		return document.Document{}, false
	}
	return items[max(0, min(m.selected, len(items)-1))], true
}

func (m Model) releaseIndex() int {
	doc, ok := m.selectedRelease()
	if !ok {
		return 0
	}
	for i, item := range m.releases() {
		if item.ID == doc.ID {
			return i
		}
	}
	return 0
}

// releaseBlockers lists what keeps a planned release from being
// cleanly cut: work-set tasks that have not reached a terminal
// status, and open critical questions linked to the release.
func (m Model) releaseBlockers(doc document.Document) (tasks []Task, questions []document.Document) {
	byID := make(map[string]Task)
	for _, task := range m.allTasks() {
		byID[task.Document.ID] = task
	}
	for _, taskID := range stringValues(doc.Fields["task_ids"]) {
		if task, ok := byID[taskID]; ok && task.Status != "done" && task.Status != "cancelled" {
			tasks = append(tasks, task)
		}
	}
	linked := make(map[string]bool)
	for _, questionID := range stringValues(doc.Fields["question_ids"]) {
		linked[questionID] = true
	}
	for _, question := range m.questions() {
		if linked[question.ID] && fieldString(question.Fields, "status", "") == "open" && fieldString(question.Fields, "priority", "") == "critical" {
			questions = append(questions, question)
		}
	}
	return tasks, questions
}

// releaseBlocked reports whether a planned release has blockers.
func (m Model) releaseBlocked(doc document.Document) bool {
	if fieldString(doc.Fields, "status", "planned") != "planned" {
		return false
	}
	tasks, questions := m.releaseBlockers(doc)
	return len(tasks) > 0 || len(questions) > 0
}

func (m *Model) selectInitial() {
	tasks := m.visibleTasks()
	if m.taskID != "" {
		for _, item := range tasks {
			if item.Document.ID == m.taskID {
				return
			}
		}
	}
	for _, item := range tasks {
		if item.Ready {
			m.taskID = item.Document.ID
			return
		}
	}
	if len(tasks) > 0 {
		m.taskID = tasks[0].Document.ID
		return
	}
	m.taskID = ""
}
