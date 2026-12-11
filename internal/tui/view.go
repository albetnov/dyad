package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/albetnov/dyad/internal/coordination"
	"github.com/albetnov/dyad/internal/document"
	xansi "github.com/charmbracelet/x/ansi"
)

const (
	minWidth  = 60
	minHeight = 12
)

func (m Model) View() tea.View {
	return tea.View{Content: m.render(), AltScreen: true, WindowTitle: "dyad"}
}

func (m Model) render() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	if m.width < minWidth || m.height < minHeight {
		line := fmt.Sprintf("Dyad needs a terminal of at least %dx%d; current size is %dx%d.", minWidth, minHeight, m.width, m.height)
		return centerLine(line, m.width)
	}
	bodyRows := m.height - 2
	lines := make([]string, 0, m.height)
	lines = append(lines, m.header())
	body := m.body(bodyRows)
	if len(body) > bodyRows {
		body = body[:bodyRows]
	}
	for len(body) < bodyRows {
		body = append(body, "")
	}
	lines = append(lines, body...)
	lines = append(lines, m.footer())
	return strings.Join(lines, "\n")
}

func (m Model) header() string {
	repository := filepath.Base(m.data.Snapshot.Report.Root)
	if repository == "." || repository == string(filepath.Separator) || repository == "" {
		repository = "workspace"
	}
	left := m.styles.header.Render(" ") + m.styles.headerName.Render("Dyad") + m.styles.header.Render(" / ") + m.styles.header.Render(repository)
	state := "SOURCE CURRENT"
	if !m.data.Snapshot.Report.Valid && !m.loading {
		state = "INVALID"
	}
	if m.loading {
		state = "loading"
	}
	if m.data.CoordinatorErr != nil {
		state += " · COORDINATION UNAVAILABLE"
	} else if m.data.Readiness != nil {
		state += " · COORDINATION READY"
	}
	if m.data.IndexErr != "" || m.data.Index != nil && m.data.Index.Stale {
		state += " · INDEX STALE"
	}
	right := m.styles.headerMuted.Render(state)
	gap := m.width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap >= 1 {
		return left + m.styles.header.Render(strings.Repeat(" ", gap)) + right
	}
	available := max(1, m.width-lipgloss.Width(left)-1)
	short := xansi.Truncate(right, available, "…")
	return left + m.styles.header.Render(" ") + short
}

func (m Model) footer() string {
	var hints string
	if m.confirm != nil {
		hints = "enter confirm  esc cancel"
	} else {
		switch m.page {
		case pageGlance:
			hints = "1 glance  2 docket  enter open  / search  d decisions  ! diagnostics  ? keys  q quit"
		case pageTask:
			hints = "j/k scroll  a actions  c claim  h renew  u release  x complete  esc back"
			if m.width < 88 {
				hints += "  tab docket"
			}
			if task, ok := m.selectedTask(); ok && task.RevisionChanged {
				hints = "j/k scroll  a actions  e accept reviewed edit  esc back"
			}
		case pageDocket:
			hints = "j/k move  space fold  enter inspect  c claim  1 glance  / search  ? keys  q quit"
			if m.width < 88 {
				hints = "j/k move  space fold  tab detail  enter inspect  1 glance  / search  ? keys  q quit"
			}
		case pageDecisions, pageDecision:
			hints = "j/k move  enter inspect  2 docket  1 glance  / search  esc back  q quit"
		case pageDiagnostics:
			hints = "j/k move  r refresh  2 docket  1 glance  ? keys  q quit"
		case pageSearch:
			hints = "type query  enter search/open  ↑/↓ move  esc back  q quit"
		case pageActions:
			hints = "j/k move  enter choose  esc back"
		case pageHelp:
			hints = "esc close"
		}
	}
	if m.busy {
		hints = "working…  " + hints
	}
	if m.message != "" && m.confirm == nil {
		hints = m.message + "  ·  " + hints
	}
	text := xansi.Truncate(hints, m.width, "…")
	return m.styles.muted.Render(pad(text, m.width))
}

func (m Model) body(height int) []string {
	if m.confirm != nil {
		lines := []string{"", m.confirm.body, "", "ENTER confirm  ·  ESC cancel"}
		return m.centerCard(m.confirm.title, lines, height, true)
	}
	if m.loadError != "" {
		return m.centerCard("WORKSPACE ERROR", []string{m.loadError, "", "r refresh  ·  q quit"}, height, true)
	}
	if m.loading {
		return m.centerCard("GLANCE", []string{"Reading the current workspace…"}, height, false)
	}
	switch m.page {
	case pageGlance:
		return m.glanceBody(height)
	case pageDocket:
		return m.docketBody(height)
	case pageTask:
		return m.detailBody(height, true)
	case pageDecisions:
		return m.decisionsBody(height, false)
	case pageDecision:
		return m.detailBody(height, false)
	case pageDiagnostics:
		return m.diagnosticsBody(height)
	case pageSearch:
		return m.searchBody(height)
	case pageActions:
		return m.actionsBody(height)
	case pageHelp:
		return m.helpBody(height)
	default:
		return nil
	}
}

func (m Model) glanceBody(height int) []string {
	if m.width >= 80 {
		leftWidth := m.width * 42 / 100
		rightWidth := m.width - leftWidth - 1
		left := m.card("GLANCE", leftWidth, height, true, m.workspaceLines())
		right := m.card("READY TASKS", rightWidth, height, false, m.readyLines(rightWidth-4, height-2))
		return joinColumns(left, right, leftWidth)
	}
	counts := taskCounts(m.allTasks())
	state := "VALID"
	if !m.data.Snapshot.Report.Valid {
		state = "INVALID"
	}
	lines := []string{fmt.Sprintf("SOURCE  %s · %d documents · %d diagnostics", state, len(m.data.Snapshot.Documents), len(m.data.Snapshot.Report.Diagnostics))}
	lines = append(lines, fmt.Sprintf("OPEN %d  ACTIVE %d", counts["open"], counts["active"]))
	lines = append(lines, fmt.Sprintf("HELD %d  DONE %d", counts["held"], counts["done"]))
	if sealed := m.data.Snapshot.Report.SealedDocuments; sealed > 0 {
		lines = append(lines, fmt.Sprintf("SEALED %d", sealed))
	}
	if m.data.CoordinatorErr != nil {
		lines = append(lines, "COORDINATION  unavailable · see ! diagnostics")
	} else if m.data.Readiness != nil {
		lines = append(lines, fmt.Sprintf("COORDINATION  %d ready", countReady(m.data.Readiness.Tasks)))
	}
	if m.data.IndexErr != "" {
		lines = append(lines, "INDEX  stale · search withholds stale hits")
	} else if m.data.Index != nil {
		lines = append(lines, "INDEX  "+freshness(m.data.Index.Fresh, m.data.Index.Stale))
	}
	questionOpen, questionCritical := m.questionCounts()
	lines = append(lines, fmt.Sprintf("QUESTIONS  %d open · %d critical", questionOpen, questionCritical))
	if hasDiagnostic(m.data.Snapshot.Report.Diagnostics, "workspace_missing") {
		lines = append(lines, "i initialize workspace")
	}
	questionLines := m.questionLines(m.width - 6)
	reserve := 0
	if len(questionLines) > 0 {
		reserve = len(questionLines) + 2
	}
	lines = append(lines, "", "READY TASKS")
	lines = append(lines, m.readyLines(m.width-6, max(1, height-len(lines)-2-reserve))...)
	if len(questionLines) > 0 {
		lines = append(lines, "", "OPEN QUESTIONS")
		lines = append(lines, questionLines...)
	}
	return m.card("GLANCE", m.width, height, true, lines)
}

func (m Model) workspaceLines() []string {
	root := m.data.Snapshot.Report.Root
	if root == "" {
		root = "Repository unavailable"
	}
	lines := []string{"ROOT  " + root}
	if id := m.data.Snapshot.Report.WorkspaceID; id != "" {
		lines = append(lines, "ID    "+id)
	}
	state := "VALID"
	if !m.data.Snapshot.Report.Valid {
		state = "INVALID"
	}
	lines = append(lines, fmt.Sprintf("SOURCE  %s · %d documents", state, len(m.data.Snapshot.Documents)))
	lines = append(lines, fmt.Sprintf("DIAGNOSTICS  %d", len(m.data.Snapshot.Report.Diagnostics)))
	counts := taskCounts(m.allTasks())
	lines = append(lines, fmt.Sprintf("OPEN %d  ACTIVE %d", counts["open"], counts["active"]))
	lines = append(lines, fmt.Sprintf("HELD %d  DONE %d", counts["held"], counts["done"]))
	if sealed := m.data.Snapshot.Report.SealedDocuments; sealed > 0 {
		lines = append(lines, fmt.Sprintf("SEALED %d", sealed))
	}
	if m.data.CoordinatorErr != nil {
		lines = append(lines, "COORDINATION  unavailable")
		lines = append(lines, m.data.CoordinatorErr.Remediation)
	} else if m.data.Readiness != nil {
		lines = append(lines, fmt.Sprintf("COORDINATION  %d ready", countReady(m.data.Readiness.Tasks)))
	}
	if m.data.IndexErr != "" {
		lines = append(lines, "INDEX  stale: "+m.data.IndexErr)
	} else if m.data.Index != nil {
		state := "fresh"
		if m.data.Index.Stale || !m.data.Index.Fresh {
			state = "stale"
		}
		lines = append(lines, fmt.Sprintf("INDEX  %s · %d documents", state, m.data.Index.Documents))
	}
	questionOpen, questionCritical := m.questionCounts()
	lines = append(lines, fmt.Sprintf("QUESTIONS  %d open · %d critical", questionOpen, questionCritical))
	if hasDiagnostic(m.data.Snapshot.Report.Diagnostics, "workspace_missing") {
		lines = append(lines, "i initialize workspace")
	}
	if m.data.CoordinatorErr != nil {
		if m.data.CoordinatorErr.Code == "coordination_unavailable" || m.data.CoordinatorErr.Code == "acknowledgement_required" {
			lines = append(lines, "c initialize · R recover coordinator")
		}
	}
	if questionLines := m.questionLines(max(1, m.width*42/100-4)); len(questionLines) > 0 {
		lines = append(lines, "", "OPEN QUESTIONS")
		lines = append(lines, questionLines...)
	}
	return lines
}

func (m Model) readyLines(width, capacity int) []string {
	ready := m.readyTasks()
	if len(ready) == 0 {
		return []string{"No tasks ready to claim."}
	}
	lines := make([]string, 0, len(ready))
	selected := 0
	for _, task := range ready {
		if task.Document.ID == m.taskID {
			selected = len(lines)
		}
		lines = append(lines, m.taskRow(task, task.Document.ID == m.taskID, width))
	}
	return windowAround(lines, selected, max(1, capacity))
}

func (m Model) docketBody(height int) []string {
	if m.width >= 88 {
		leftWidth := m.width * 42 / 100
		rightWidth := m.width - leftWidth - 1
		left := m.card("TASKS", leftWidth, height, true, m.taskListWindow(leftWidth-4, height-2))
		right := m.card(m.selectedTaskTitle(), rightWidth, height, false, m.taskSummaryLines(rightWidth-4))
		return joinColumns(left, right, leftWidth)
	}
	return m.card("TASKS", m.width, height, true, m.taskListWindow(m.width-4, height-2))
}

func (m Model) taskListWindow(width, capacity int) []string {
	lines := m.taskListLines(width)
	tasks := m.tasks()
	selected := 0
	for i, task := range tasks {
		if task.Document.ID == m.taskID {
			selected = i + 1
			break
		}
	}
	return windowAround(lines, selected, max(1, capacity))
}

func (m Model) taskListLines(width int) []string {
	tasks := m.tasks()
	if len(tasks) == 0 {
		return []string{"No task documents found.", "Run `dyad validate` or create task Markdown in .dyad/tasks/."}
	}
	lines := make([]string, 0, len(tasks)+1)
	if m.data.Readiness == nil {
		lines = append(lines, "COORDINATION UNAVAILABLE · read-only task list")
	} else {
		lines = append(lines, fmt.Sprintf("%d ready · %d total", countReady(m.data.Readiness.Tasks), len(m.allTasks())))
	}
	for _, task := range tasks {
		lines = append(lines, m.taskRow(task, task.Document.ID == m.taskID, width))
	}
	return lines
}

func (m Model) taskRow(task Task, selected bool, width int) string {
	title, _ := task.Document.Fields["title"].(string)
	label, stamp := m.taskStamp(task)
	if task.ClaimStale {
		label = "STALE CLAIM"
		stamp = m.styles.stampHeld
	} else if task.RevisionChanged {
		label = "REVISION CHANGED"
		stamp = m.styles.stampHeld
	} else if task.Ready {
		label = "READY"
		stamp = m.styles.stampAccent
	}
	if task.Lease != nil && !task.ClaimStale {
		label += " · CLAIMED"
	}
	prefix := task.TreePrefix
	if task.HasChildren {
		if task.Collapsed {
			prefix += "[+] "
		} else {
			prefix += "[-] "
		}
	}
	value := fmt.Sprintf("%s%s  %s", prefix, shortID(task.Document.ID), title)
	stampText := " " + label + " "
	stampWidth := lipgloss.Width(stampText)
	prefixWidth := max(0, width-stampWidth)
	value = xansi.Truncate(value, prefixWidth, "…")
	value = pad(value, prefixWidth)
	if selected {
		value = m.styles.selected.Render(value)
	}
	return value + stamp.Render(stampText)
}

func (m Model) taskStamp(task Task) (string, lipgloss.Style) {
	switch task.Status {
	case "in_progress":
		return "IN PROGRESS", m.styles.stampMotion
	case "blocked":
		return "BLOCKED", m.styles.stampHeld
	case "awaiting_review":
		return "REVIEW", m.styles.stampHeld
	case "done":
		return "DONE", m.styles.stampMuted
	case "cancelled":
		return "CANCELLED", m.styles.stampMuted
	default:
		return "OPEN", m.styles.stampMuted
	}
}

func (m Model) taskSummaryLines(width int) []string {
	task, ok := m.selectedTask()
	if !ok {
		return []string{"Select a task to inspect its current document."}
	}
	title, _ := task.Document.Fields["title"].(string)
	lines := []string{"STATUS  " + strings.ToUpper(strings.ReplaceAll(task.Status, "_", " ")), "PATH    " + task.Document.Path, "ID      " + task.Document.ID}
	if task.Ready {
		lines = append(lines, "READY TO CLAIM")
	}
	if task.Lease != nil {
		claimState := "active"
		if task.ClaimStale {
			claimState = "stale / unverified"
		}
		lines = append(lines, "CLAIM   "+claimState+" · self-reported")
	}
	if task.RevisionChanged {
		lines = append(lines, "SOURCE  changed · inspect and accept before task actions")
	}
	if len(task.Reasons) > 0 {
		lines = append(lines, "", "NOT READY")
		for _, reason := range task.Reasons {
			lines = append(lines, "· "+reason)
		}
	}
	if dependencies := stringValues(task.Document.Fields["depends_on"]); len(dependencies) > 0 {
		lines = append(lines, "", "DEPENDS ON")
		for _, dependency := range dependencies {
			lines = append(lines, shortID(dependency))
		}
	}
	if refs := stringValues(task.Document.Fields["decision_refs"]); len(refs) > 0 {
		lines = append(lines, "", "DECISIONS")
		for _, ref := range refs {
			lines = append(lines, shortID(ref))
		}
	}
	criteria, _ := task.Document.Fields["acceptance_criteria"].([]any)
	if len(criteria) > 0 {
		lines = append(lines, "", "ACCEPTANCE CRITERIA")
		for _, raw := range criteria {
			entry, _ := raw.(map[string]any)
			text, _ := entry["text"].(string)
			satisfied, _ := entry["satisfied"].(bool)
			mark := "[ ]"
			if satisfied {
				mark = "[x]"
			}
			lines = append(lines, mark+" "+text)
		}
	}
	lines = append(lines, "", "DESCRIPTION · "+title)
	lines = append(lines, renderMarkdown(string(task.Document.Body), width, m.options.Color, m.light)...)
	return lines
}

func (m Model) detailBody(height int, isTask bool) []string {
	title, lines := "TASK", []string{"No task selected."}
	if isTask {
		if _, ok := m.selectedTask(); ok {
			title = m.selectedTaskTitle()
			lines = m.taskSummaryLines(m.width - 6)
		}
	} else if doc, ok := m.selectedDecision(); ok {
		title = fieldString(doc.Fields, "title", shortID(doc.ID))
		lines = decisionLines(doc, m.width-6, m.options.Color, m.light)
	}
	lines = window(lines, m.scroll, max(1, height-2))
	return m.card(title, m.width, height, true, lines)
}

func (m Model) decisionsBody(height int, detail bool) []string {
	items := m.decisions()
	if len(items) == 0 {
		return m.card("DECISIONS", m.width, height, true, []string{"No decision documents found in this workspace."})
	}
	if m.width >= 88 {
		leftWidth := m.width * 42 / 100
		rightWidth := m.width - leftWidth - 1
		rows := make([]string, 0, len(items))
		for i, doc := range items {
			rows = append(rows, m.decisionRow(doc, i == m.decisionIndex(), leftWidth-4))
		}
		left := m.card("DECISIONS", leftWidth, height, true, rows)
		selected, _ := m.selectedDecision()
		right := m.card(fieldString(selected.Fields, "title", "DECISION"), rightWidth, height, false, decisionLines(selected, rightWidth-4, m.options.Color, m.light))
		return joinColumns(left, right, leftWidth)
	}
	if detail {
		return m.detailBody(height, false)
	}
	rows := make([]string, 0, len(items))
	for i, doc := range items {
		rows = append(rows, m.decisionRow(doc, i == m.decisionIndex(), m.width-4))
	}
	return m.card("DECISIONS", m.width, height, true, rows)
}

func (m Model) decisionRow(doc document.Document, selected bool, width int) string {
	title := fieldString(doc.Fields, "title", "Untitled decision")
	state := strings.ToUpper(fieldString(doc.Fields, "status", "proposed"))
	row := xansi.Truncate(fmt.Sprintf("%s  %s  %s", shortID(doc.ID), title, state), width, "…")
	if selected {
		return m.styles.selected.Render(pad(row, width))
	}
	return m.styles.ink.Render(row)
}

func decisionLines(doc document.Document, width int, color, light bool) []string {
	lines := []string{"STATUS  " + strings.ToUpper(fieldString(doc.Fields, "status", "proposed")), "PATH    " + doc.Path, "ID      " + doc.ID}
	for _, field := range []string{"context", "decision", "consequences"} {
		if value := fieldString(doc.Fields, field, ""); value != "" {
			lines = append(lines, "", strings.ToUpper(field), "")
			lines = append(lines, renderMarkdown(value, width, color, light)...)
		}
	}
	if len(lines) == 3 {
		lines = append(lines, "", "BODY", "")
		lines = append(lines, renderMarkdown(string(doc.Body), width, color, light)...)
	}
	return lines
}

func (m Model) diagnosticsBody(height int) []string {
	diagnostics := m.diagnostics()
	lines := make([]string, 0, len(diagnostics)*2+1)
	if len(diagnostics) == 0 {
		lines = append(lines, "Workspace and index have no reported diagnostics.")
	} else {
		for _, diagnostic := range diagnostics {
			severity := strings.ToUpper(string(diagnostic.Severity))
			where := diagnostic.Path
			if diagnostic.Line > 0 {
				where += fmt.Sprintf(":%d", diagnostic.Line)
			}
			lines = append(lines, severity+"  ["+diagnostic.Code+"]  "+where)
			lines = append(lines, "  "+diagnostic.Message)
			lines = append(lines, "  fix: "+diagnostic.Remediation, "")
		}
	}
	if m.data.CoordinatorErr != nil {
		lines = append(lines, "COORDINATION  ["+m.data.CoordinatorErr.Code+"]", m.data.CoordinatorErr.Message, "fix: "+m.data.CoordinatorErr.Remediation, "")
	}
	if m.data.IndexErr != "" {
		lines = append(lines, "INDEX  [index_stale]", m.data.IndexErr, "Refresh with r; search never returns known stale hits.")
	}
	return m.card("DIAGNOSTICS", m.width, height, true, window(lines, m.scroll, max(1, height-2)))
}

func (m Model) searchBody(height int) []string {
	lines := []string{"QUERY  " + m.searchQuery + "▏"}
	if m.searching {
		lines = append(lines, "Searching current workspace…")
	} else if m.searchError != "" {
		lines = append(lines, "", "SEARCH UNAVAILABLE", m.searchError)
		if m.searchResult.State.Stale {
			lines = append(lines, "Index is stale. Refresh with r; old hits are withheld.")
		}
	} else if m.searchResult.Query != "" {
		lines = append(lines, "", fmt.Sprintf("%d results · index %s", len(m.searchResult.Results), freshness(m.searchResult.State.Fresh, m.searchResult.State.Stale)))
		for i, hit := range m.searchResult.Results {
			row := fmt.Sprintf("%s  %s  %s", strings.ToUpper(hit.Kind), hit.Title, hit.Path)
			if i == m.selected {
				row = m.styles.selected.Render(pad(xansi.Truncate(row, m.width-6, "…"), m.width-6))
			}
			lines = append(lines, row, "  "+hit.Snippet)
		}
	} else {
		lines = append(lines, "", "Type a few words and press Enter to search.")
	}
	return m.card("SEARCH", m.width, height, true, window(lines, max(0, m.selected-4), max(1, height-2)))
}

func (m Model) actionsBody(height int) []string {
	task, ok := m.selectedTask()
	if !ok {
		return m.card("TASK ACTIONS", m.width, height, true, []string{"No task selected."})
	}
	lines := []string{"Task  " + fieldString(task.Document.Fields, "title", "Untitled task"), "Status " + strings.ToUpper(strings.ReplaceAll(task.Status, "_", " ")), ""}
	for i, op := range m.actions {
		row := actionLabel(op.action)
		if i == m.selected {
			row = m.styles.selected.Render(pad(row, m.width-6))
		}
		lines = append(lines, row)
	}
	if len(m.actions) == 0 {
		lines = append(lines, "No guarded action is available in this state.")
	}
	return m.card("TASK ACTIONS", m.width, height, true, lines)
}

func (m Model) helpBody(height int) []string {
	lines := []string{"1  Glance cover", "2  Task docket", "d  Decision records", "!  Validation and coordination diagnostics", "/  Search current workspace", "r  Rescan current workspace and refresh index state", "j/k or arrows  Move through lists and documents", "Space  Fold or unfold the selected task branch", "Tab  Switch between narrow docket list and detail", "Enter  Inspect the selected record", "a  Open guarded task actions", "c  Claim a ready task", "h renew · e accept reviewed edit · u release", "x complete · v review · b block · o reopen", "i  Initialize missing workspace · c initialize coordinator", "R  Recover coordinator after checking prior workers", "?  This help · q quit", "", "Claims and caller identity are self-reported, not authentication."}
	lines = window(lines, m.scroll, max(1, height-2))
	return m.card("KEYS", m.width, height, true, lines)
}

func (m Model) centerCard(title string, lines []string, height int, focused bool) []string {
	width := min(m.width, max(44, min(88, m.width-8)))
	bodyWidth := max(1, width-4)
	wrapped := make([]string, 0, len(lines))
	for _, line := range lines {
		wrapped = append(wrapped, strings.Split(lipgloss.Wrap(line, bodyWidth, " "), "\n")...)
	}
	card := m.card(title, width, min(height, max(5, len(wrapped)+2)), focused, wrapped)
	left := max(0, (m.width-width)/2)
	for i := range card {
		card[i] = strings.Repeat(" ", left) + card[i]
	}
	return card
}

func (m Model) card(title string, width, height int, focused bool, content []string) []string {
	width = max(4, width)
	height = max(3, height)
	boxLeft, boxRight, horizontal := "╭", "╮", "─"
	border, titleStyle := m.styles.border, m.styles.title
	if focused {
		boxLeft, boxRight, horizontal = "╔", "╗", "═"
		border, titleStyle = m.styles.focusBorder, m.styles.focusTitle
	}
	name := " " + titleStyle.Render(xansi.Truncate(title, max(1, width-4), "…")) + " "
	fill := max(0, width-2-lipgloss.Width(name))
	lines := []string{border.Render(boxLeft+horizontal) + name + border.Render(strings.Repeat(horizontal, fill)+boxRight)}
	bodyWidth := max(1, width-4)
	bodyLeft, bodyRight := "│", "│"
	if focused {
		bodyLeft, bodyRight = "║", "║"
	}
	for row := 0; row < height-2; row++ {
		text := ""
		if row < len(content) {
			text = content[row]
		}
		text = xansi.Truncate(text, bodyWidth, "…")
		text = pad(text, bodyWidth)
		lines = append(lines, border.Render(bodyLeft)+" "+text+" "+border.Render(bodyRight))
	}
	lines = append(lines, border.Render("╰"+strings.Repeat("─", width-2)+"╯"))
	if focused {
		lines[len(lines)-1] = border.Render("╚" + strings.Repeat("═", width-2) + "╝")
	}
	return lines
}

func (m Model) selectedTaskTitle() string {
	if task, ok := m.selectedTask(); ok {
		return fieldString(task.Document.Fields, "title", shortID(task.Document.ID))
	}
	return "CASE FILE"
}

func joinColumns(left, right []string, leftWidth int) []string {
	rows := max(len(left), len(right))
	lines := make([]string, 0, rows)
	for i := 0; i < rows; i++ {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		lines = append(lines, pad(l, leftWidth)+" "+r)
	}
	return lines
}

func pad(text string, width int) string {
	text = xansi.Truncate(text, max(1, width), "…")
	return text + strings.Repeat(" ", max(0, width-lipgloss.Width(text)))
}

func centerLine(text string, width int) string {
	text = xansi.Truncate(text, width, "…")
	return strings.Repeat(" ", max(0, (width-lipgloss.Width(text))/2)) + text
}

func window(lines []string, start, count int) []string {
	if start > len(lines) {
		start = len(lines)
	}
	end := min(len(lines), start+count)
	return append([]string(nil), lines[start:end]...)
}

func taskCounts(tasks []Task) map[string]int {
	counts := map[string]int{"open": 0, "active": 0, "held": 0, "done": 0}
	for _, task := range tasks {
		switch task.Status {
		case "unassigned":
			counts["open"]++
		case "in_progress":
			counts["active"]++
		case "blocked", "awaiting_review":
			counts["held"]++
		case "done":
			counts["done"]++
		}
	}
	return counts
}

func countReady(tasks []coordination.TaskReadiness) int {
	count := 0
	for _, task := range tasks {
		if task.Ready {
			count++
		}
	}
	return count
}

func windowAround(lines []string, selected, capacity int) []string {
	if len(lines) <= capacity {
		return lines
	}
	selected = max(0, min(selected, len(lines)-1))
	start := max(0, selected-capacity+1)
	if start+capacity > len(lines) {
		start = max(0, len(lines)-capacity)
	}
	return window(lines, start, capacity)
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func fieldString(fields map[string]any, key, fallback string) string {
	if value, ok := fields[key].(string); ok && value != "" {
		return value
	}
	return fallback
}

func stringValues(value any) []string {
	values, ok := value.([]any)
	if !ok {
		return nil
	}
	items := make([]string, 0, len(values))
	for _, item := range values {
		if text, ok := item.(string); ok {
			items = append(items, text)
		}
	}
	return items
}

func freshness(fresh, stale bool) string {
	if stale {
		return "stale"
	}
	if fresh {
		return "fresh"
	}
	return "unavailable"
}

func actionLabel(action Action) string {
	switch action {
	case ActionClaim:
		return "Claim task · move to in progress"
	case ActionHeartbeat:
		return "Renew task claim"
	case ActionAcceptRevision:
		return "Accept current task revision after review"
	case ActionRelease:
		return "Release claim · return to unassigned"
	case ActionComplete:
		return "Complete task · requires criteria and dependencies"
	case ActionReview:
		return "Move to awaiting review"
	case ActionBlock:
		return "Mark blocked"
	case ActionCancel:
		return "Cancel task"
	case ActionReopen:
		return "Reopen terminal task"
	case ActionRecoverTask:
		return "Recover stale claim · owner acknowledgement required"
	default:
		return string(action)
	}
}

func taskDocument(docs []document.Document, id string) (document.Document, bool) {
	for _, doc := range docs {
		if doc.ID == id && doc.Kind == document.KindTask {
			return doc, true
		}
	}
	return document.Document{}, false
}
