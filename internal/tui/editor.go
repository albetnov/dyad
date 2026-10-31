package tui

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

// formKind identifies the editor shown in the inspector.
type formKind int

const (
	formNone formKind = iota
	formNewTask
	formEditTask
	formStatus
)

// taskMutation identifies which mutation produced a mutationMsg.
type taskMutation int

const (
	mutationAdd taskMutation = iota
	mutationEdit
	mutationStatus
	mutationClaim
)

// mutationMsg reports the result of a task mutation executed in a tea.Cmd.
type mutationMsg struct {
	kind taskMutation
	task task.Task
	err  error
}

// inputField is one single-line text field with a rune cursor. It is small on
// purpose: Update stays pure and the shell needs no cursor blink commands.
type inputField struct {
	label  string
	value  string
	cursor int
}

// formState is the editor currently occupying the inspector.
type formState struct {
	kind     formKind
	taskID   core.TaskID
	original task.Task
	fields   []inputField
	focus    int
	choices  []task.Status
	choice   int
	confirm  bool
	err      string
	busy     bool

	// scopeOpen is the searchable scope dropdown under the SCOPES field.
	scopeOpen   bool
	scopeQuery  string
	scopeIndex  int
	scopeOffset int

	// parentOpen is the searchable single-select dropdown under the PARENT
	// field.
	parentOpen   bool
	parentQuery  string
	parentIndex  int
	parentOffset int
}

// compactFormRows is the card height below which the status picker drops its
// blank spacer rows, so the confirmation warning and the summary field stay
// visible at the 60x12 floor.
const compactFormRows = 10

// Indices of the shared task form fields.
const (
	fieldTitle = iota
	fieldParent
	fieldScopes
	fieldCriteria
	fieldDescription
)

// openNewForm shows an empty task form. It returns no command; the mutation
// only runs when the form is submitted.
func (m *Model) openNewForm() tea.Cmd {
	if !m.loaded || !m.project.ID.Valid() {
		return nil
	}
	m.actionErr = ""
	m.closeDrawer()
	m.form = formState{
		kind:   formNewTask,
		fields: taskFormFields(task.Task{}),
	}
	m.focus = FocusInspector
	m.relayout()
	return nil
}

// openEditForm shows the selected task's editable metadata.
func (m *Model) openEditForm() tea.Cmd {
	selected, ok := m.selectedTask()
	if !ok {
		return nil
	}
	m.actionErr = ""
	m.closeDrawer()
	m.form = formState{
		kind:     formEditTask,
		taskID:   selected.ID,
		original: selected,
		fields:   taskFormFields(selected),
	}
	m.focus = FocusInspector
	m.relayout()
	return nil
}

// openStatusForm shows the allowed transitions for the selected task and a
// status summary field.
func (m *Model) openStatusForm() tea.Cmd {
	selected, ok := m.selectedTask()
	if !ok {
		return nil
	}
	choices := allowedStatuses(selected.Status)
	if len(choices) == 0 {
		m.actionErr = fmt.Sprintf("%s is %s; no further transitions", selected.ID, selected.Status)
		return nil
	}
	m.actionErr = ""
	m.closeDrawer()
	m.form = formState{
		kind:     formStatus,
		taskID:   selected.ID,
		original: selected,
		fields:   []inputField{{label: "SUMMARY"}},
		choices:  choices,
	}
	m.focus = FocusInspector
	m.relayout()
	return nil
}

// claimCmd records the configured self-reported agent identity on the selected
// task. The service decides whether the lifecycle allows it.
func (m *Model) claimCmd() tea.Cmd {
	selected, ok := m.selectedTask()
	if !ok || m.editor == nil {
		if !ok {
			return nil
		}
		m.actionErr = "claiming is unavailable"
		return nil
	}
	m.actionErr = ""
	m.closeDrawer()
	editor, ctx, agent := m.editor, m.ctx, m.options.Agent
	created := selected.ID
	return func() tea.Msg {
		claimed, err := editor.ClaimTask(ctx, task.ClaimInput{TaskID: created, Agent: agent})
		return mutationMsg{kind: mutationClaim, task: claimed, err: err}
	}
}

func (m Model) selectedTask() (task.Task, bool) {
	if m.selected < 0 || m.selected >= len(m.rows) {
		return task.Task{}, false
	}
	return m.rows[m.selected].Task, true
}

func allowedStatuses(from task.Status) []task.Status {
	order := []task.Status{
		task.StatusInProgress,
		task.StatusAwaitingReview,
		task.StatusBlocked,
		task.StatusDone,
		task.StatusCancelled,
	}
	allowed := make([]task.Status, 0, len(order))
	for _, status := range order {
		if task.CanTransition(from, status) {
			allowed = append(allowed, status)
		}
	}
	return allowed
}

// handleFormKey routes keys to the open editor. Tab moves between fields;
// Enter submits; Esc cancels.
func (m *Model) handleFormKey(msg tea.KeyPressMsg) tea.Cmd {
	if m.form.busy {
		return nil
	}
	if m.form.parentOpen {
		m.handleParentKey(msg)
		return nil
	}
	if m.form.scopeOpen {
		return m.handleScopeKey(msg)
	}
	switch msg.Code {
	case tea.KeyEscape:
		m.form = formState{}
		m.focus = FocusTree
		m.relayout()
		return nil
	case tea.KeyTab:
		m.cycleFormFocus(msg.Mod.Contains(tea.ModShift))
		return nil
	case tea.KeyEnter:
		return m.submitForm()
	}

	if m.form.kind == formStatus {
		if m.form.focus == 0 {
			switch {
			case key.Matches(msg, m.keys.Up):
				m.form.choice = clamp(m.form.choice-1, 0, len(m.form.choices)-1)
				m.form.confirm = false
			case key.Matches(msg, m.keys.Down):
				m.form.choice = clamp(m.form.choice+1, 0, len(m.form.choices)-1)
				m.form.confirm = false
			}
			return nil
		}
		if len(m.form.fields) > 0 {
			m.form.fields[0].handleKey(msg)
		}
		return nil
	}

	// PARENT and SCOPES are selects, not text entries. Space opens the
	// dropdown; any printable key opens it with that text as the filter.
	switch m.form.focus {
	case fieldParent:
		if msg.Code == tea.KeySpace {
			m.openParentPicker("")
			return nil
		}
		if msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			m.openParentPicker(msg.Text)
		}
		return nil
	case fieldScopes:
		if msg.Code == tea.KeySpace {
			return m.openScopePicker("")
		}
		if msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			return m.openScopePicker(msg.Text)
		}
		return nil
	}

	if m.form.focus < 0 || m.form.focus >= len(m.form.fields) {
		return nil
	}
	m.form.fields[m.form.focus].handleKey(msg)
	return nil
}

func (m *Model) cycleFormFocus(back bool) {
	if m.form.kind == formStatus {
		m.form.focus = 1 - m.form.focus
		return
	}
	delta := 1
	if back {
		delta = -1
	}
	count := len(m.form.fields)
	if count == 0 {
		return
	}
	m.form.focus = (m.form.focus + delta + count) % count
}

// handlePaste inserts pasted text into the active text owner.
func (m *Model) handlePaste(msg tea.PasteMsg) tea.Cmd {
	switch {
	case m.searchEditing:
		m.appendSearch(msg.Content)
		return m.searchChangedCmd()
	case m.form.kind == formNone:
		return nil
	case m.form.busy:
		return nil
	case m.form.parentOpen:
		m.appendParentQuery(msg.Content)
		return nil
	case m.form.scopeOpen:
		m.appendScopeQuery(msg.Content)
		return nil
	case m.form.kind == formStatus && m.form.focus == 0:
		return nil
	case m.form.focus == fieldParent:
		m.openParentPicker(msg.Content)
		return nil
	case m.form.focus == fieldScopes:
		return m.openScopePicker(msg.Content)
	case m.form.focus >= 0 && m.form.focus < len(m.form.fields):
		m.form.fields[m.form.focus].insert(msg.Content)
	}
	return nil
}

func (m *Model) submitForm() tea.Cmd {
	if m.form.busy || m.editor == nil {
		return nil
	}
	switch m.form.kind {
	case formNewTask:
		input, err := m.newTaskInput()
		if err != nil {
			m.form.err = err.Error()
			return nil
		}
		m.form.err = ""
		m.form.busy = true
		editor, ctx := m.editor, m.ctx
		return func() tea.Msg {
			created, err := editor.AddTask(ctx, input)
			return mutationMsg{kind: mutationAdd, task: created, err: err}
		}
	case formEditTask:
		input, changed, err := m.editTaskInput()
		if err != nil {
			m.form.err = err.Error()
			return nil
		}
		if !changed {
			m.form = formState{}
			m.focus = FocusTree
			m.relayout()
			return nil
		}
		m.form.err = ""
		m.form.busy = true
		editor, ctx := m.editor, m.ctx
		return func() tea.Msg {
			updated, err := editor.UpdateTaskInfo(ctx, input)
			return mutationMsg{kind: mutationEdit, task: updated, err: err}
		}
	case formStatus:
		status := m.form.choices[m.form.choice]
		if task.IsTerminal(status) && !m.form.confirm {
			m.form.confirm = true
			return nil
		}
		input := task.UpdateStatusInput{
			TaskID:  m.form.taskID,
			Status:  status,
			Summary: m.form.fields[0].value,
		}
		m.form.err = ""
		m.form.busy = true
		editor, ctx := m.editor, m.ctx
		return func() tea.Msg {
			updated, err := editor.UpdateTaskStatus(ctx, input)
			return mutationMsg{kind: mutationStatus, task: updated, err: err}
		}
	default:
		return nil
	}
}

func (m Model) newTaskInput() (task.AddInput, error) {
	parent, err := parseParentField(m.form.fields[fieldParent].value)
	if err != nil {
		return task.AddInput{}, err
	}
	return task.AddInput{
		ProjectID:          m.project.ID,
		ParentID:           parent,
		Title:              m.form.fields[fieldTitle].value,
		Description:        m.form.fields[fieldDescription].value,
		PathScopes:         splitScopes(m.form.fields[fieldScopes].value),
		AcceptanceCriteria: parseCriteria(m.form.fields[fieldCriteria].value),
	}, nil
}

func (m Model) editTaskInput() (task.UpdateInfoInput, bool, error) {
	original := m.form.original
	input := task.UpdateInfoInput{TaskID: original.ID}
	changed := false

	title := m.form.fields[fieldTitle].value
	if strings.TrimSpace(title) != original.Title {
		input.Title = &title
		changed = true
	}
	description := m.form.fields[fieldDescription].value
	if strings.TrimSpace(description) != original.Description {
		input.Description = &description
		changed = true
	}
	scopesText := m.form.fields[fieldScopes].value
	if scopesText != formatScopes(original.PathScopes) {
		scopes := splitScopes(scopesText)
		input.PathScopes = &scopes
		changed = true
	}
	criteriaText := m.form.fields[fieldCriteria].value
	if criteriaText != formatCriteria(original.AcceptanceCriteria) {
		criteria := parseCriteria(criteriaText)
		input.AcceptanceCriteria = &criteria
		changed = true
	}

	parentText := strings.TrimSpace(m.form.fields[fieldParent].value)
	if parentText == "" {
		if original.ParentID != nil {
			input.ClearParent = true
			changed = true
		}
	} else {
		parent, err := core.ParseTaskID(parentText)
		if err != nil {
			return task.UpdateInfoInput{}, false, err
		}
		if original.ParentID == nil || *original.ParentID != parent {
			input.ParentID = &parent
			changed = true
		}
	}
	return input, changed, nil
}

// applyMutation consumes a mutation result. Failures stay inside the open form
// or surface on the inspector; successes reload the ledger from the database.
func (m *Model) applyMutation(msg mutationMsg) tea.Cmd {
	if msg.err != nil {
		if m.form.kind != formNone && formMutation(m.form.kind) == msg.kind {
			m.form.err = msg.err.Error()
			m.form.busy = false
			return nil
		}
		m.actionErr = msg.err.Error()
		return nil
	}

	m.actionErr = ""
	if m.form.kind != formNone && formMutation(m.form.kind) == msg.kind {
		m.form = formState{}
		m.focus = FocusTree
		m.relayout()
	}
	if msg.kind == mutationAdd {
		m.pendingSelect = msg.task.ID
	}
	m.refreshing = true
	return tea.Batch(m.loadCmd(), m.startTicks())
}

func formMutation(kind formKind) taskMutation {
	switch kind {
	case formNewTask:
		return mutationAdd
	case formEditTask:
		return mutationEdit
	case formStatus:
		return mutationStatus
	default:
		return mutationClaim
	}
}

func taskFormFields(t task.Task) []inputField {
	parent := ""
	if t.ParentID != nil {
		parent = t.ParentID.String()
	}
	fields := []inputField{
		{label: "TITLE", value: t.Title},
		{label: "PARENT", value: parent},
		{label: "SCOPES", value: formatScopes(t.PathScopes)},
		{label: "CRITERIA", value: formatCriteria(t.AcceptanceCriteria)},
		{label: "DESC", value: t.Description},
	}
	for i := range fields {
		fields[i].cursor = len([]rune(fields[i].value))
	}
	return fields
}

func (f *inputField) handleKey(msg tea.KeyPressMsg) {
	runes := []rune(f.value)
	switch msg.Code {
	case tea.KeyLeft:
		f.cursor = max(0, f.cursor-1)
		return
	case tea.KeyRight:
		f.cursor = min(len(runes), f.cursor+1)
		return
	case tea.KeyHome:
		f.cursor = 0
		return
	case tea.KeyEnd:
		f.cursor = len(runes)
		return
	case tea.KeyBackspace:
		if f.cursor > 0 {
			f.value = string(runes[:f.cursor-1]) + string(runes[f.cursor:])
			f.cursor--
		}
		return
	case tea.KeyDelete:
		if f.cursor < len(runes) {
			f.value = string(runes[:f.cursor]) + string(runes[f.cursor+1:])
		}
		return
	case tea.KeySpace:
		f.insert(" ")
		return
	}
	if msg.Text == "" || msg.Mod&(tea.ModCtrl|tea.ModAlt) != 0 {
		return
	}
	f.insert(msg.Text)
}

func (f *inputField) insert(text string) {
	text = strings.NewReplacer("\r", " ", "\n", " ").Replace(text)
	if text == "" {
		return
	}
	runes := []rune(f.value)
	at := clamp(f.cursor, 0, len(runes))
	inserted := []rune(text)
	next := make([]rune, 0, len(runes)+len(inserted))
	next = append(next, runes[:at]...)
	next = append(next, inserted...)
	next = append(next, runes[at:]...)
	f.value = string(next)
	f.cursor = at + len(inserted)
}

func parseParentField(value string) (*core.TaskID, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parent, err := core.ParseTaskID(value)
	if err != nil {
		return nil, err
	}
	return &parent, nil
}

func splitScopes(value string) []string {
	parts := strings.Split(value, ",")
	scopes := make([]string, 0, len(parts))
	for _, part := range parts {
		if scope := strings.TrimSpace(part); scope != "" {
			scopes = append(scopes, scope)
		}
	}
	return scopes
}

func formatScopes(scopes []string) string {
	return strings.Join(scopes, ", ")
}

// parseCriteria reads the form's one-line criteria syntax:
// "[x] done thing; [ ] pending thing".
func parseCriteria(value string) []task.AcceptanceCriterion {
	parts := strings.Split(value, ";")
	criteria := make([]task.AcceptanceCriterion, 0, len(parts))
	for _, part := range parts {
		text := strings.TrimSpace(part)
		if text == "" {
			continue
		}
		satisfied := false
		switch {
		case strings.HasPrefix(strings.ToLower(text), "[x]"):
			satisfied = true
			text = strings.TrimSpace(text[3:])
		case strings.HasPrefix(text, "[ ]"):
			text = strings.TrimSpace(text[3:])
		}
		criteria = append(criteria, task.AcceptanceCriterion{Text: text, Satisfied: satisfied})
	}
	return criteria
}

func formatCriteria(criteria []task.AcceptanceCriterion) string {
	parts := make([]string, 0, len(criteria))
	for _, criterion := range criteria {
		mark := "[ ]"
		if criterion.Satisfied {
			mark = "[x]"
		}
		parts = append(parts, mark+" "+criterion.Text)
	}
	return strings.Join(parts, "; ")
}

// formLines renders the editor's card content: errors, fields, the inline scope
// sheet, and the saving state. The card's top edge carries the form's identity.
func (m Model) formLines(width, height int) []string {
	if height <= 0 {
		return nil
	}
	lines := make([]string, 0, height)
	if m.form.err != "" {
		for _, line := range wrapText("! "+m.form.err, width) {
			lines = append(lines, m.styles.Held.Render(line))
		}
	}

	switch m.form.kind {
	case formStatus:
		lines = append(lines, m.statusFormLines(width)...)
	default:
		for i, field := range m.form.fields {
			focused := i == m.form.focus &&
				!(m.form.parentOpen && i == fieldParent) &&
				!(m.form.scopeOpen && i == fieldScopes)
			lines = append(lines, m.formFieldLine(i, field, width, focused))
			if m.form.parentOpen && i == fieldParent {
				lines = append(lines, m.parentPickerLines(width, height)...)
			}
			if m.form.scopeOpen && i == fieldScopes {
				lines = append(lines, m.scopePickerLines(width, height)...)
			}
		}
	}

	if m.form.busy {
		lines = append(lines, "", m.styles.Muted.Render("saving..."))
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return lines[:min(len(lines), height)]
}

// formFieldLine is one label-and-value row. The focused value sits in a well so
// the field owns a visible surface, not just a caret. PARENT renders the chosen
// task as ID and title and reads as a select.
func (m Model) formFieldLine(index int, field inputField, width int, focused bool) string {
	label := m.styles.Muted.Render(fmt.Sprintf("%-*s", labelWidth, field.label)) + "  "
	valueWidth := max(1, width-labelWidth-2)

	value, muted := field.value, false
	if index == fieldParent {
		value, muted = m.parentFieldValue()
	}
	if !focused {
		if muted {
			return label + m.styles.Muted.Render(ansi.Truncate(value, valueWidth, "..."))
		}
		return label + ansi.Truncate(value, valueWidth, "...")
	}
	if index == fieldParent {
		spans := []span{{text: ansi.Truncate(value, max(0, valueWidth-1), "...")}}
		if muted {
			spans[0].style = m.styles.Muted
		}
		spans = append(spans, span{text: " ", style: m.styles.Caret.Underline(false)})
		return label + renderSpans(valueWidth, m.styles.FieldWell, spans...)
	}
	spans := m.inputSpans(field.value, field.cursor, valueWidth, true)
	return label + renderSpans(valueWidth, m.styles.FieldWell, spans...)
}

func (m Model) statusFormLines(width int) []string {
	compact := m.paneRows < compactFormRows
	lines := []string{m.mastheadRow("CURRENT", m.statusChip(m.form.original.Status).render())}
	if !compact {
		lines = append(lines, "")
	}
	lines = append(lines, m.sectionLabel("MOVE TO"))
	for i, status := range m.form.choices {
		base := lipgloss.NewStyle()
		switch {
		case i == m.form.choice && m.form.focus == 0:
			base = m.styles.SelectedRow
		case i == m.form.choice:
			base = m.styles.UnfocusedRow
		}
		lines = append(lines, renderSpans(width, base, span{text: "  " + status.String()}))
	}
	if !compact {
		lines = append(lines, "")
	}
	if m.form.confirm && m.form.choice >= 0 && m.form.choice < len(m.form.choices) {
		message := fmt.Sprintf("! press enter again to mark %s %s", m.form.taskID, m.form.choices[m.form.choice])
		for _, line := range wrapText(message, width) {
			lines = append(lines, m.styles.Held.Render(line))
		}
	}
	field := m.form.fields[0]
	return append(lines, m.formFieldLine(-1, field, width, m.form.focus == 1))
}

// inputSpans lays out a single-line value and, while focused, its caret. The
// window follows the cursor so long values stay editable. Every span holds plain
// text, so an enclosing well or inset style cannot mangle a nested one.
func (m Model) inputSpans(value string, cursor, width int, focused bool) []span {
	if width <= 0 {
		return nil
	}
	if !focused {
		return []span{{text: ansi.Truncate(value, width, "...")}}
	}

	runes := []rune(value)
	cursor = clamp(cursor, 0, len(runes))
	start := 0
	for start < cursor && lipgloss.Width(string(runes[start:cursor])) > width-1 {
		start++
	}
	prefix := string(runes[start:cursor])
	// The caret drops any inherited underline: lipgloss draws a space under
	// an underline without reverse, which would erase the caret's only
	// attribute in a monochrome terminal.
	spans := []span{{text: prefix}, {text: " ", style: m.styles.Caret.Underline(false)}}
	if tailWidth := width - lipgloss.Width(prefix) - 1; cursor < len(runes) && tailWidth > 0 {
		spans = append(spans, span{text: ansi.Truncate(string(runes[cursor:]), tailWidth, "")})
	}
	return spans
}
