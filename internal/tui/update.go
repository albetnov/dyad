package tui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/albetnov/dyad/internal/coordination"
	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/index"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.dashboard = nil
		m.dashboardW = 0
		return m, nil
	case tea.BackgroundColorMsg:
		m.light = !msg.IsDark()
		m.styles = newStyles(m.options.Color, m.light)
		m.dashboard = nil
		m.dashboardW = 0
		return m, nil
	case heartbeatTickMsg:
		return m, tea.Batch(m.heartbeatTickCmd(), m.heartbeatCmd())
	case heartbeatDoneMsg:
		return m, nil
	case loadedMsg:
		m.loading = false
		m.loadError = ""
		if msg.err != nil {
			m.loadError = msg.err.Error()
			return m, nil
		}
		m.data = msg.data
		dash := m.buildGlanceDashboard()
		m.dashboard = &dash
		m.dashboardW = m.width
		if m.focusAttention {
			if len(dash.attentionItems) == 0 {
				m.focusAttention = false
			} else if m.attentionIndex > len(dash.attentionItems)-1 {
				m.attentionIndex = len(dash.attentionItems) - 1
			}
		}
		m.selectInitial()
		if m.page == pageGlance {
			m.selectReadyTask()
		}
		if m.message == "Refreshing workspace…" {
			m.message = "Source refreshed"
		}
		return m, nil
	case searchedMsg:
		m.searching = false
		m.searchResult = msg.result
		m.searchError = ""
		if msg.err != nil {
			m.searchError = msg.err.Error()
		}
		m.selected = 0
		if m.page == pageSearch && msg.err == nil && len(msg.result.Results) > 0 {
			m.searchMove = true
		}
		return m, nil
	case operationDoneMsg:
		m.busy = false
		if msg.err != nil {
			m.message = fmt.Sprintf("%s failed: %s", msg.label, friendlyError(msg.err))
			return m, m.loadCmd()
		}
		m.message = msg.label
		return m, m.loadCmd()
	case initializedMsg:
		m.busy = false
		if msg.err != nil {
			m.message = "Workspace initialization failed: " + msg.err.Error()
			return m, m.loadCmd()
		}
		m.message = "Workspace initialized"
		return m, m.loadCmd()
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	default:
		return m, nil
	}
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if msg.Code == 'c' && msg.Mod.Contains(tea.ModCtrl) {
		return m, tea.Quit
	}
	if m.confirm != nil {
		switch key {
		case "esc", "n", "N":
			m.confirm = nil
			m.message = "Cancelled"
			return m, nil
		case "enter", "y", "Y":
			confirm := m.confirm
			m.confirm = nil
			m.busy = true
			if confirm.coord == "bootstrap" {
				return m, m.coordinatorCmd(false)
			}
			if confirm.coord == "recover" {
				return m, m.coordinatorCmd(true)
			}
			if confirm.coord == "initWorkspace" {
				return m, m.initWorkspaceCmd()
			}
			return m, m.operationCmd(confirm.then)
		default:
			return m, nil
		}
	}
	if m.page == pageSearch {
		return m.searchKey(msg)
	}
	if m.page == pageActions {
		return m.actionKey(msg)
	}
	if m.page == pageHelp {
		switch key {
		case "esc", "?", "enter":
			m.page = m.returnPage
		case "down", "j":
			m.scroll++
		case "up", "k":
			m.scroll = max(0, m.scroll-1)
		}
		return m, nil
	}
	if key == "q" || key == "esc" && (m.page == pageGlance || m.page == pageDocket) {
		return m, tea.Quit
	}
	if key == "1" || key == "g" {
		m.page = pageGlance
		m.focusAttention = false
		m.selectReadyTask()
		m.scroll = 0
		return m, nil
	}
	if key == "tab" && m.page == pageGlance {
		if items := m.glanceDashboard().attentionItems; len(items) > 0 {
			m.focusAttention = !m.focusAttention
			if m.focusAttention {
				m.attentionIndex = 0
			}
		}
		return m, nil
	}
	if key == "2" || key == "t" {
		m.page = pageDocket
		m.selectInitial()
		m.scroll = 0
		return m, nil
	}
	if key == "3" {
		if m.page != pageReleases && m.page != pageRelease {
			m.releasesReturn = m.page
		}
		m.page = pageReleases
		m.scroll = 0
		return m, nil
	}
	if key == "tab" && m.width < 80 {
		switch m.page {
		case pageDocket:
			if _, ok := m.selectedTask(); ok {
				m.page = pageTask
				m.scroll = 0
			}
		case pageTask:
			m.page = pageDocket
			m.scroll = 0
		}
		return m, nil
	}
	if msg.Code == ' ' && m.page == pageDocket {
		m.toggleBranch()
		return m, nil
	}
	if key == "d" {
		m.page = pageDecisions
		m.selected = 0
		m.scroll = 0
		return m, nil
	}
	if key == "Q" {
		if m.page == pageQuestion {
			m.page = pageQuestions
			m.scroll = 0
			return m, nil
		}
		if m.page == pageQuestions {
			m.selected = 0
			m.questionID = ""
			m.scroll = 0
			return m, nil
		}
		m.questionsReturn = m.page
		m.page = pageQuestions
		m.selected = 0
		m.questionID = ""
		m.scroll = 0
		return m, nil
	}
	if key == "a" && m.page == pageQuestions {
		m.questionsAll = !m.questionsAll
		m.selected = 0
		m.questionID = ""
		m.scroll = 0
		return m, nil
	}
	if key == "a" && m.page == pageDocket {
		m.tasksAll = !m.tasksAll
		m.selected = 0
		m.taskID = ""
		m.scroll = 0
		m.selectInitial()
		return m, nil
	}
	if key == "!" {
		m.page = pageDiagnostics
		m.selected = 0
		m.scroll = 0
		return m, nil
	}
	if key == "/" {
		m.searchReturn = m.page
		m.page = pageSearch
		m.searchQuery = ""
		m.searchResult = indexResultEmpty()
		m.searchError = ""
		m.searching = false
		m.searchMove = false
		m.selected = 0
		return m, nil
	}
	if key == "?" {
		m.returnPage = m.page
		m.page = pageHelp
		m.scroll = 0
		return m, nil
	}
	if key == "r" {
		m.loading = true
		m.message = "Refreshing workspace…"
		return m, m.loadCmd()
	}
	if key == "esc" {
		switch m.page {
		case pageTask:
			m.page = pageDocket
			m.scroll = 0
		case pageDecision:
			m.page = pageDecisions
			m.scroll = 0
		case pageQuestion:
			m.page = pageQuestions
			m.scroll = 0
		case pageQuestions:
			m.page = m.questionsReturn
			m.scroll = 0
		case pageRelease:
			m.page = pageReleases
			m.scroll = 0
		case pageReleases:
			m.page = m.releasesReturn
			m.scroll = 0
		}
		return m, nil
	}
	if key == "j" || key == "down" {
		m.move(1)
		return m, nil
	}
	if key == "k" || key == "up" {
		m.move(-1)
		return m, nil
	}
	if key == "enter" {
		switch m.page {
		case pageGlance:
			if m.focusAttention {
				m.openAttentionItem()
			} else if _, ok := m.selectedReadyTask(); ok {
				m.page = pageTask
				m.scroll = 0
			}
		case pageDocket:
			if _, ok := m.selectedTask(); ok {
				m.page = pageTask
				m.scroll = 0
			}
		case pageDecisions:
			if decision, ok := m.selectedDecision(); ok {
				m.decisionID = decision.ID
				m.page = pageDecision
				m.scroll = 0
			}
		case pageQuestions:
			if doc, ok := m.selectedQuestion(); ok {
				m.questionID = doc.ID
				m.page = pageQuestion
				m.scroll = 0
			}
		case pageQuestion:
			m.openQuestionAnchor()
		case pageReleases:
			if doc, ok := m.selectedRelease(); ok {
				m.releaseID = doc.ID
				m.page = pageRelease
				m.scroll = 0
			}
		case pageDiagnostics:
			m.scroll = max(0, m.selected-1)
		}
		return m, nil
	}
	if (key == "y" || key == "Y") && (m.page == pageTask || m.page == pageDocket) {
		if task, ok := m.selectedTask(); ok {
			if key == "y" {
				m.message = "Copied task path @" + task.Document.Path
				return m, tea.SetClipboard("@" + task.Document.Path)
			}
			m.message = "Copied task ID " + task.Document.ID
			return m, tea.SetClipboard(task.Document.ID)
		}
		return m, nil
	}
	if key == "a" && m.page == pageTask {
		m.openActions()
		return m, nil
	}
	if key == "i" && hasDiagnostic(m.data.Snapshot.Report.Diagnostics, "workspace_missing") {
		m.confirm = &confirmation{title: "INITIALIZE WORKSPACE", body: "Create the standard .dyad workspace files? Existing content will never be overwritten.", coord: "initWorkspace"}
		return m, nil
	}
	if key == "c" && hasCoordinatorFailure(m.data, "coordination_unavailable", "acknowledgement_required") {
		m.confirm = &confirmation{title: "INITIALIZE LOCAL COORDINATION", body: "Confirm that no prior Dyad worker remains in this local repository. A new coordinator domain will be created.", coord: "bootstrap"}
		return m, nil
	}
	if key == "R" && m.data.CoordinatorErr != nil {
		m.confirm = &confirmation{title: "RECOVER LOCAL COORDINATION", body: "Confirm that no prior worker remains. Recovery may clear unverified local claims.", coord: "recover"}
		return m, nil
	}
	if m.page == pageGlance && key == "c" {
		if m.focusAttention {
			m.message = "tab ready to claim a task"
			return m, nil
		}
		if task, ok := m.selectedReadyTask(); ok {
			return m.selectActionKey(key, task)
		}
		m.message = "No task is ready to claim"
		return m, nil
	}
	if m.page == pageTask && (key == "h" || key == "e" || key == "u" || key == "x" || key == "b" || key == "v" || key == "o" || key == "c") || m.page == pageDocket && key == "c" {
		if task, ok := m.selectedTask(); ok {
			return m.selectActionKey(key, task)
		}
		return m, nil
	}
	return m, nil
}

func (m Model) searchKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		if m.searchMove {
			m.searchMove = false
			return m, nil
		}
		m.searching = false
		if m.searchReturn == pageSearch {
			m.page = pageDocket
		} else {
			m.page = m.searchReturn
		}
		return m, nil
	case "enter":
		if m.searchMove {
			if hit, ok := m.selectedSearchHit(); ok {
				m.openSearchHit(hit)
			}
			return m, nil
		}
		if strings.TrimSpace(m.searchQuery) == "" {
			return m, nil
		}
		if m.searchResult.Query == m.searchQuery && len(m.searchResult.Results) > 0 {
			m.searchMove = true
			return m, nil
		}
		m.searching = true
		m.searchError = ""
		return m, m.searchCmd(m.searchQuery)
	case "backspace":
		m.searchMove = false
		if m.searchQuery != "" {
			_, size := utf8.DecodeLastRuneInString(m.searchQuery)
			m.searchQuery = m.searchQuery[:len(m.searchQuery)-size]
		}
		return m, nil
	case "up":
		if m.searchMove {
			m.selected = max(0, m.selected-1)
		}
		return m, nil
	case "down":
		if m.searchMove {
			m.selected = min(max(0, len(m.searchResult.Results)-1), m.selected+1)
		}
		return m, nil
	}
	if m.searchMove {
		switch key {
		case "j":
			m.selected = min(max(0, len(m.searchResult.Results)-1), m.selected+1)
			return m, nil
		case "k":
			m.selected = max(0, m.selected-1)
			return m, nil
		}
	}
	if msg.Text != "" && !msg.Mod.Contains(tea.ModCtrl) && !msg.Mod.Contains(tea.ModAlt) {
		m.searchMove = false
		m.searchQuery += msg.Text
	}
	return m, nil
}

// openQuestionAnchor jumps from the question detail to the task the
// question anchors to, or explains in the footer when there is none.
func (m *Model) openQuestionAnchor() {
	doc, ok := m.selectedQuestion()
	if !ok {
		return
	}
	taskID, _ := doc.Fields["task_id"].(string)
	if taskID == "" {
		m.message = "Question " + shortID(doc.ID) + " has no anchored task"
		return
	}
	for _, task := range m.allTasks() {
		if task.Document.ID == taskID {
			m.taskID = taskID
			m.page = pageTask
			m.scroll = 0
			m.focusAttention = false
			return
		}
	}
	m.message = "Anchored task " + shortID(taskID) + " not found"
}

// openAttentionItem opens the focused ATTENTION row: a blocked task's
// detail, a blocked release's case file, or the task a critical
// question anchors to. Questions with no anchored task explain
// themselves in the footer message.
func (m *Model) openAttentionItem() {
	items := m.glanceDashboard().attentionItems
	if len(items) == 0 {
		m.focusAttention = false
		return
	}
	item := items[max(0, min(m.attentionIndex, len(items)-1))]
	if item.task != nil {
		m.taskID = item.task.Document.ID
		m.page = pageTask
		m.scroll = 0
		m.focusAttention = false
		return
	}
	if item.release != nil {
		m.releaseID = item.release.ID
		m.releasesReturn = pageGlance
		m.page = pageRelease
		m.scroll = 0
		m.focusAttention = false
		return
	}
	if item.question != nil {
		if taskID, _ := item.question.Fields["task_id"].(string); taskID != "" {
			for _, task := range m.allTasks() {
				if task.Document.ID == taskID {
					m.taskID = taskID
					m.page = pageTask
					m.scroll = 0
					m.focusAttention = false
					return
				}
			}
		}
		m.message = "Question " + shortID(item.question.ID) + " has no anchored task"
	}
}

func (m *Model) move(delta int) {
	switch m.page {
	case pageGlance:
		if m.focusAttention {
			items := m.glanceDashboard().attentionItems
			if len(items) == 0 {
				m.focusAttention = false
				return
			}
			m.attentionIndex = max(0, min(len(items)-1, m.attentionIndex+delta))
			return
		}
		tasks := m.readyTasks()
		if len(tasks) == 0 {
			return
		}
		index := 0
		for i, task := range tasks {
			if task.Document.ID == m.taskID {
				index = i
				break
			}
		}
		index = max(0, min(len(tasks)-1, index+delta))
		m.taskID = tasks[index].Document.ID
		m.selected = index
		m.scroll = max(0, m.scroll+delta)
	case pageDocket:
		tasks := m.visibleTasks()
		if len(tasks) == 0 {
			return
		}
		index := 0
		for i, task := range tasks {
			if task.Document.ID == m.taskID {
				index = i
				break
			}
		}
		index = max(0, min(len(tasks)-1, index+delta))
		m.taskID = tasks[index].Document.ID
		m.selected = index
		m.scroll = max(0, m.scroll+delta)
	case pageDecisions:
		items := m.decisions()
		if len(items) == 0 {
			return
		}
		index := m.decisionIndex()
		index = max(0, min(len(items)-1, index+delta))
		m.selected = index
		m.decisionID = items[index].ID
	case pageQuestions:
		items := m.visibleQuestions()
		if len(items) == 0 {
			return
		}
		index := m.questionIndex()
		index = max(0, min(len(items)-1, index+delta))
		m.selected = index
		m.questionID = items[index].ID
	case pageReleases:
		items := m.releases()
		if len(items) == 0 {
			return
		}
		index := m.releaseIndex()
		index = max(0, min(len(items)-1, index+delta))
		m.selected = index
		m.releaseID = items[index].ID
	case pageDiagnostics:
		items := m.diagnostics()
		m.selected = max(0, min(max(0, len(items)-1), m.selected+delta))
		m.scroll = max(0, m.scroll+delta)
	case pageTask, pageDecision, pageQuestion, pageRelease:
		m.scroll = max(0, m.scroll+delta)
	case pageSearch:
		m.selected = max(0, min(max(0, len(m.searchResult.Results)-1), m.selected+delta))
	}
}

func (m *Model) toggleBranch() {
	task, ok := m.selectedTask()
	if !ok || !task.HasChildren {
		return
	}
	if m.collapsed == nil {
		m.collapsed = make(map[string]bool)
	}
	if m.collapsed[task.Document.ID] {
		delete(m.collapsed, task.Document.ID)
		m.message = "Task branch expanded"
	} else {
		m.collapsed[task.Document.ID] = true
		m.message = "Task branch folded"
	}
}

func (m Model) decisionIndex() int {
	items := m.decisions()
	for i, item := range items {
		if item.ID == m.decisionID {
			return i
		}
	}
	return max(0, min(m.selected, len(items)-1))
}

func (m Model) selectedSearchHit() (index.Hit, bool) {
	if len(m.searchResult.Results) == 0 {
		return index.Hit{}, false
	}
	return m.searchResult.Results[max(0, min(m.selected, len(m.searchResult.Results)-1))], true
}

func (m *Model) openSearchHit(hit index.Hit) {
	if hit.ID == "" {
		m.message = "This search result has no canonical document ID"
		if hit.Path != "" {
			m.message += ": " + hit.Path
		}
		return
	}
	switch hit.Kind {
	case "task":
		m.taskID = hit.ID
		m.page = pageTask
		m.scroll = 0
	case "decision":
		m.decisionID = hit.ID
		m.page = pageDecision
		m.scroll = 0
	case "question":
		m.questionID = hit.ID
		m.page = pageQuestion
		m.scroll = 0
	case "release":
		m.releaseID = hit.ID
		m.page = pageRelease
		m.scroll = 0
	default:
		m.message = "Search result is readable from its path: " + hit.Path
	}
}

func friendlyError(err error) string {
	if err == nil {
		return ""
	}
	failure := coordination.DescribeFailure(err)
	if failure.Code != "coordination_error" {
		return failure.Message + ". " + failure.Remediation
	}
	return err.Error()
}

func hasDiagnostic(items []document.Diagnostic, code string) bool {
	for _, item := range items {
		if item.Code == code {
			return true
		}
	}
	return false
}

func hasCoordinatorFailure(data Data, codes ...string) bool {
	if data.CoordinatorErr == nil {
		return false
	}
	for _, code := range codes {
		if data.CoordinatorErr.Code == code {
			return true
		}
	}
	return false
}

func indexResultEmpty() index.SearchResult {
	return index.SearchResult{Results: []index.Hit{}}
}

func (m Model) String() string { return strings.TrimSpace(m.render()) }
