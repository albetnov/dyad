// Package editor renders and drives the task forms: the new, edit, and status
// kinds, plus the searchable parent and scope pickers.
package editor

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/keys"
	"github.com/albetnov/dyad/internal/tui/render"
	"github.com/albetnov/dyad/internal/tui/theme"
)

// Kind identifies the editor shown in the inspector.
type Kind int

const (
	// KindNone means no form is open.
	KindNone Kind = iota
	// KindNew is the create form.
	KindNew
	// KindEdit is the metadata form for an existing task.
	KindEdit
	// KindStatus is the status transition picker.
	KindStatus
	// KindDelete is the leaf-task deletion confirmation.
	KindDelete
)

// Indices of the shared task form fields.
const (
	TitleField = iota
	ParentField
	ScopesField
	CriteriaField
	DescriptionField
)

// compactFormRows is the card height below which the status picker drops its
// blank spacer rows, so the confirmation warning and the summary field stay
// visible at the 60x12 floor.
const compactFormRows = 10

// Backend applies the task mutations the form can request. All calls happen
// inside tea.Cmd, never during Update.
type Backend interface {
	AddTask(ctx context.Context, input task.AddInput) (task.Task, error)
	UpdateTaskInfo(ctx context.Context, input task.UpdateInfoInput) (task.Task, error)
	UpdateTaskStatus(ctx context.Context, input task.UpdateStatusInput) (task.Task, error)
	DeleteTask(ctx context.Context, id core.TaskID) error
}

// Catalog is the record snapshot the scope picker offers as options.
type Catalog struct {
	Decisions []decision.Decision
	Questions []question.Question
	Available bool
	Loaded    bool
	Loading   bool
	Err       error
}

// SavedMsg reports the result of a task mutation executed in a tea.Cmd.
type SavedMsg struct {
	Kind Kind
	Task task.Task
	Err  error
}

// DeletedMsg reports the result of the TUI's confirmed task deletion.
type DeletedMsg struct {
	ID  core.TaskID
	Err error
}

// Model is the editor component: it owns the form fields, the pickers, and the
// save state.
type Model struct {
	ctx     context.Context
	backend Backend
	agent   task.AgentInfo
	styles  theme.Styles
	keys    keys.Map

	projectID core.ProjectID
	tasks     []task.Task
	catalog   Catalog

	kind     Kind
	taskID   core.TaskID
	original task.Task
	fields   []inputField
	focus    int
	scroll   int
	choices  []task.Status
	choice   int
	confirm  bool
	children int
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

	width       int
	height      int
	needCatalog bool

	// preview is the read-only rendered description; previewCache keeps the
	// glamour output between frames.
	preview       bool
	previewScroll int
	previewCache  previewCache
}

// New builds a closed editor bound to the mutation port.
func New(ctx context.Context, backend Backend, agent task.AgentInfo, styles theme.Styles, binds keys.Map) Model {
	return Model{
		ctx:     ctx,
		backend: backend,
		agent:   agent,
		styles:  styles,
		keys:    binds,
		width:   1,
		height:  1,
	}
}

// SetStyles swaps the style tokens after the terminal reported its ground.
func (m *Model) SetStyles(styles theme.Styles) {
	m.styles = styles
	m.previewCache = previewCache{}
}

// SetContext records the project the form saves into and the ledger snapshot
// the pickers search.
func (m *Model) SetContext(projectID core.ProjectID, tasks []task.Task) {
	m.projectID = projectID
	m.tasks = tasks
}

// SetCatalog records the ledger's records for the scope picker.
func (m *Model) SetCatalog(catalog Catalog) {
	m.catalog = catalog
}

// SetGeometry sets the card's text area.
func (m *Model) SetGeometry(width, height int) {
	width = max(1, width)
	height = max(1, height)
	if width != m.width {
		m.previewCache = previewCache{}
	}
	m.width = width
	m.height = height
	if m.preview {
		m.previewScroll = clamp(m.previewScroll, 0, m.previewMaxScroll())
	}
	m.syncScroll()
}

// Open reports whether a form occupies the inspector.
func (m *Model) Open() bool {
	return m.kind != KindNone
}

// Kind is the form currently open.
func (m *Model) Kind() Kind {
	return m.kind
}

// TaskID is the task the form edits, or zero for a new task.
func (m *Model) TaskID() core.TaskID {
	return m.taskID
}

// OpenNew shows an empty task form. The mutation only runs on submit.
func (m *Model) OpenNew() {
	m.reset(KindNew, 0, task.Task{}, taskFormFields(task.Task{}))
}

// OpenEdit shows the task's editable metadata.
func (m *Model) OpenEdit(t task.Task) {
	m.reset(KindEdit, t.ID, t, taskFormFields(t))
}

// OpenStatus shows the allowed transitions for the task and a status summary
// field. A terminal record has no transitions left, so it cannot be opened.
func (m *Model) OpenStatus(t task.Task) error {
	choices := allowedStatuses(t.Status)
	if len(choices) == 0 {
		return fmt.Errorf("%s is %s; no further transitions", t.Number, t.Status)
	}
	m.reset(KindStatus, t.ID, t, []inputField{{label: "SUMMARY"}})
	m.choices = choices
	return nil
}

// OpenDelete shows the confirmation card for a leaf task. children is the
// number of direct child tasks in the loaded snapshot; a positive count blocks
// the action before the service is called.
func (m *Model) OpenDelete(t task.Task, children int) {
	m.reset(KindDelete, t.ID, t, nil)
	m.children = max(0, children)
}

// reset opens a form kind with the given fields and clears the save state.
func (m *Model) reset(kind Kind, id core.TaskID, original task.Task, fields []inputField) {
	m.kind = kind
	m.taskID = id
	m.original = original
	m.fields = fields
	m.focus = 0
	m.scroll = 0
	m.choices = nil
	m.choice = 0
	m.confirm = false
	m.children = 0
	m.err = ""
	m.busy = false
	m.closeParentPicker()
	m.closeScopePicker()
	m.needCatalog = false
	m.preview = false
	m.previewScroll = 0
	m.previewCache = previewCache{}
}

// Close drops the form and its save state, keeping the dependencies and the
// context.
func (m *Model) Close() {
	m.kind = KindNone
	m.taskID = 0
	m.original = task.Task{}
	m.fields = nil
	m.choices = nil
	m.choice = 0
	m.confirm = false
	m.children = 0
	m.err = ""
	m.busy = false
	m.focus = 0
	m.scroll = 0
	m.closeParentPicker()
	m.closeScopePicker()
	m.needCatalog = false
	m.preview = false
	m.previewScroll = 0
	m.previewCache = previewCache{}
}

// TakeCatalogNeed reports whether the editor opened a picker that needs the
// project's records to fill in.
func (m *Model) TakeCatalogNeed() bool {
	need := m.needCatalog
	m.needCatalog = false
	return need
}

// ClampScopePicker keeps the selection valid after records arrive or a toggle
// changes the option list.
func (m *Model) ClampScopePicker() {
	if !m.scopeOpen {
		return
	}
	total := m.scopeTotal()
	m.scopeIndex = clamp(m.scopeIndex, 0, max(0, total-1))
	m.ensureScopeVisible()
}

// Title is the name set into the card's top edge.
func (m *Model) Title() string {
	switch m.kind {
	case KindNew:
		return "NEW TASK"
	case KindEdit:
		return "EDIT " + m.taskID.String()
	case KindStatus:
		return "STATUS " + m.taskID.String()
	case KindDelete:
		return "DELETE " + m.taskID.String()
	default:
		return "RECORD"
	}
}

// Marker is the content row carrying the status picker's chosen transition.
func (m *Model) Marker() int {
	if m.kind != KindStatus || m.focus != 0 {
		return -1
	}
	offset := 0
	if m.err != "" {
		offset = len(render.Wrap("! "+m.err, max(1, m.width)))
	}
	return offset + m.statusChoiceRow() + m.choice
}

// ParentOpen reports whether the parent dropdown owns the keyboard.
func (m *Model) ParentOpen() bool {
	return m.parentOpen
}

// ParentQuery is the parent dropdown's live filter.
func (m *Model) ParentQuery() string {
	return m.parentQuery
}

// ParentIndex is the highlighted row of the parent dropdown.
func (m *Model) ParentIndex() int {
	return m.parentIndex
}

// ScopeOpen reports whether the scope dropdown owns the keyboard.
func (m *Model) ScopeOpen() bool {
	return m.scopeOpen
}

// ScopeQuery is the scope dropdown's live filter.
func (m *Model) ScopeQuery() string {
	return m.scopeQuery
}

// ScopeIndex is the highlighted row of the scope dropdown.
func (m *Model) ScopeIndex() int {
	return m.scopeIndex
}

// Picking reports whether a dropdown owns the keyboard.
func (m *Model) Picking() bool {
	return m.parentOpen || m.scopeOpen
}

// OnSelectField reports whether the focused field opens a picker.
func (m *Model) OnSelectField() bool {
	return (m.kind == KindNew || m.kind == KindEdit) && !m.preview &&
		(m.focus == ParentField || m.focus == ScopesField)
}

// Update applies one message to the open form and returns the save command the
// submit produced, if any.
func (m *Model) Update(msg tea.Msg) tea.Cmd {
	if !m.Open() || m.busy {
		return nil
	}
	switch msg := msg.(type) {
	case tea.PasteMsg:
		m.paste(msg)
		return nil
	case tea.KeyPressMsg:
		return m.key(msg)
	default:
		return nil
	}
}

// ApplySaved consumes a save result. It reports whether the message belonged to
// the open form.
func (m *Model) ApplySaved(msg SavedMsg) bool {
	if !m.Open() || msg.Kind != m.kind {
		return false
	}
	if msg.Err != nil {
		m.err = msg.Err.Error()
		m.busy = false
		m.preview = false
		m.scroll = 0
		m.syncScroll()
		return true
	}
	m.Close()
	return true
}

// ApplyDeleted consumes a deletion result. It reports whether the message
// belonged to the open delete card.
func (m *Model) ApplyDeleted(msg DeletedMsg) bool {
	if m.kind != KindDelete || msg.ID != m.taskID {
		return false
	}
	if msg.Err != nil {
		m.err = msg.Err.Error()
		m.busy = false
		return true
	}
	m.Close()
	return true
}

// FieldValue is the raw value of one form field.
func (m *Model) FieldValue(index int) string {
	if index < 0 || index >= len(m.fields) {
		return ""
	}
	return m.fields[index].value
}

// FocusField is the index of the focused form field.
func (m *Model) FocusField() int {
	return m.focus
}

// FocusAtModalRow focuses a task form field at a visible content row. row is
// relative to the modal body, below its title frame. It reports whether the
// row belongs to a field.
func (m *Model) FocusAtModalRow(row int) bool {
	if !m.Modal() || m.preview || m.busy || row < 0 {
		return false
	}
	layout := m.buildModal()
	documentRow := row + m.scroll
	for i := range layout.fieldStart {
		if documentRow < layout.fieldStart[i] || documentRow >= layout.fieldEnd[i] {
			continue
		}
		m.focus = i
		m.closeParentPicker()
		m.closeScopePicker()
		m.syncScroll()
		return true
	}
	return false
}

// FocusAtContentRow focuses the status choice or summary field at a row in the
// inline status form. It reports whether the row belongs to an editable item.
func (m *Model) FocusAtContentRow(row int) bool {
	if m.kind != KindStatus || m.busy || row < 0 {
		return false
	}
	errorRows := len(render.Wrap("! "+m.err, max(1, m.width)))
	if m.err == "" {
		errorRows = 0
	}
	choiceStart := errorRows + m.statusChoiceRow()
	if row >= choiceStart && row < choiceStart+len(m.choices) {
		m.focus = 0
		m.choice = row - choiceStart
		m.confirm = false
		return true
	}
	fieldRow := errorRows + len(m.statusLines(m.width)) - 1
	if row == fieldRow {
		m.focus = 1
		return true
	}
	return false
}

// Choices are the allowed status transitions the picker offers.
func (m *Model) Choices() []task.Status {
	return m.choices
}

// Choice is the highlighted status transition.
func (m *Model) Choice() int {
	return m.choice
}

// Confirming reports whether a terminal transition or deletion is waiting for
// its second enter.
func (m *Model) Confirming() bool {
	return m.confirm
}

// DeleteBlocked reports whether the loaded snapshot shows direct children.
func (m *Model) DeleteBlocked() bool {
	return m.kind == KindDelete && m.children > 0
}

// Error is the validation or save failure shown above the fields.
func (m *Model) Error() string {
	return m.err
}

// Busy reports whether a save is in flight.
func (m *Model) Busy() bool {
	return m.busy
}

// paste inserts pasted text into the active text owner.
func (m *Model) paste(msg tea.PasteMsg) {
	if m.preview {
		return
	}
	switch {
	case m.parentOpen:
		m.appendParentQuery(msg.Content)
	case m.scopeOpen:
		m.appendScopeQuery(msg.Content)
	case m.kind == KindStatus && m.focus == 0:
		return
	case m.focus == ParentField:
		m.openParentPicker(msg.Content)
		m.syncScroll()
	case m.focus == ScopesField:
		m.openScopePicker(msg.Content)
		m.syncScroll()
	case m.focus >= 0 && m.focus < len(m.fields):
		m.fields[m.focus].insert(msg.Content)
		m.syncScroll()
	}
}

// key routes keys to the open editor. Tab moves between fields; Enter submits,
// except in a textarea where it adds a line and Ctrl+S saves; Esc cancels.
func (m *Model) key(msg tea.KeyPressMsg) tea.Cmd {
	if m.parentOpen {
		m.parentKey(msg)
		m.syncScroll()
		return nil
	}
	if m.scopeOpen {
		cmd := m.scopeKey(msg)
		m.syncScroll()
		return cmd
	}
	if m.preview {
		return m.previewKey(msg)
	}
	if m.kind == KindDelete {
		switch msg.Code {
		case tea.KeyEscape:
			m.Close()
		case tea.KeyEnter:
			return m.submit()
		}
		return nil
	}
	if msg.Code == 'p' && msg.Mod.Contains(tea.ModCtrl) {
		m.togglePreview()
		return nil
	}
	if msg.Code == 's' && msg.Mod.Contains(tea.ModCtrl) {
		return m.submit()
	}
	if msg.Code == 't' && msg.Mod.Contains(tea.ModCtrl) && m.ChecklistFocused() {
		m.fields[m.focus].toggleCheck()
		m.syncScroll()
		return nil
	}
	switch msg.Code {
	case tea.KeyEscape:
		m.Close()
		return nil
	case tea.KeyTab:
		m.cycleFocus(msg.Mod.Contains(tea.ModShift))
		m.syncScroll()
		return nil
	case tea.KeyEnter:
		if msg.Mod.Contains(tea.ModCtrl) {
			return m.submit()
		}
		if m.TextareaFocused() {
			m.fields[m.focus].handleKey(msg, m.fieldWidth())
			m.syncScroll()
			return nil
		}
		return m.submit()
	}

	if m.kind == KindStatus {
		if m.focus == 0 {
			switch {
			case key.Matches(msg, m.keys.Up):
				m.choice = clamp(m.choice-1, 0, len(m.choices)-1)
				m.confirm = false
			case key.Matches(msg, m.keys.Down):
				m.choice = clamp(m.choice+1, 0, len(m.choices)-1)
				m.confirm = false
			}
			return nil
		}
		if len(m.fields) > 0 {
			m.fields[0].handleKey(msg, m.fieldWidth())
		}
		return nil
	}

	// PARENT and SCOPES are selects, not text entries. Space opens the
	// dropdown; any printable key opens it with that text as the filter.
	switch m.focus {
	case ParentField:
		if msg.Code == tea.KeySpace {
			m.openParentPicker("")
			m.syncScroll()
			return nil
		}
		if msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			m.openParentPicker(msg.Text)
			m.syncScroll()
		}
		return nil
	case ScopesField:
		if msg.Code == tea.KeySpace {
			cmd := m.openScopePicker("")
			m.syncScroll()
			return cmd
		}
		if msg.Text != "" && msg.Mod&(tea.ModCtrl|tea.ModAlt) == 0 {
			cmd := m.openScopePicker(msg.Text)
			m.syncScroll()
			return cmd
		}
		return nil
	}

	if m.focus < 0 || m.focus >= len(m.fields) {
		return nil
	}
	m.fields[m.focus].handleKey(msg, m.fieldWidth())
	m.syncScroll()
	return nil
}

// fieldWidth is the visible cell width of a field value: inside the boxed
// modal or beside the inspector's label column.
func (m *Model) fieldWidth() int {
	if m.Modal() {
		return max(1, m.width-4)
	}
	return max(1, m.width-render.LabelWidth-2)
}

func (m *Model) cycleFocus(back bool) {
	if m.kind == KindStatus {
		m.focus = 1 - m.focus
		return
	}
	delta := 1
	if back {
		delta = -1
	}
	count := len(m.fields)
	if count == 0 {
		return
	}
	m.focus = (m.focus + delta + count) % count
}

// submit builds the mutation input and, unless it is invalid, returns the
// command that applies it.
func (m *Model) submit() tea.Cmd {
	if m.kind == KindDelete {
		if m.children > 0 {
			return nil
		}
		if !m.confirm {
			m.confirm = true
			return nil
		}
	}
	if m.backend == nil {
		return nil
	}
	backend, ctx := m.backend, m.ctx
	switch m.kind {
	case KindNew:
		input, err := m.newTaskInput()
		if err != nil {
			return m.fail(err)
		}
		m.err = ""
		m.busy = true
		return func() tea.Msg {
			created, err := backend.AddTask(ctx, input)
			return SavedMsg{Kind: KindNew, Task: created, Err: err}
		}
	case KindEdit:
		input, changed, err := m.editTaskInput()
		if err != nil {
			return m.fail(err)
		}
		if !changed {
			m.Close()
			return nil
		}
		m.err = ""
		m.busy = true
		return func() tea.Msg {
			updated, err := backend.UpdateTaskInfo(ctx, input)
			return SavedMsg{Kind: KindEdit, Task: updated, Err: err}
		}
	case KindStatus:
		status := m.choices[m.choice]
		if task.IsTerminal(status) && !m.confirm {
			m.confirm = true
			return nil
		}
		input := task.UpdateStatusInput{
			TaskID:  m.taskID,
			Status:  status,
			Summary: m.fields[0].value,
		}
		m.err = ""
		m.busy = true
		return func() tea.Msg {
			updated, err := backend.UpdateTaskStatus(ctx, input)
			return SavedMsg{Kind: KindStatus, Task: updated, Err: err}
		}
	case KindDelete:
		id := m.taskID
		m.err = ""
		m.busy = true
		return func() tea.Msg {
			return DeletedMsg{ID: id, Err: backend.DeleteTask(ctx, id)}
		}
	default:
		return nil
	}
}

// fail returns to the form with a validation message, so an error raised from
// the preview is never hidden behind the rendered document.
func (m *Model) fail(err error) tea.Cmd {
	m.err = err.Error()
	m.preview = false
	m.syncScroll()
	return nil
}

func (m *Model) newTaskInput() (task.AddInput, error) {
	parent, err := parseParentField(m.fields[ParentField].value)
	if err != nil {
		return task.AddInput{}, err
	}
	return task.AddInput{
		ProjectID:          m.projectID,
		ParentID:           parent,
		Title:              m.fields[TitleField].value,
		Description:        m.fields[DescriptionField].value,
		PathScopes:         splitScopes(m.fields[ScopesField].value),
		AcceptanceCriteria: parseCriteria(m.fields[CriteriaField].value),
	}, nil
}

func (m *Model) editTaskInput() (task.UpdateInfoInput, bool, error) {
	original := m.original
	input := task.UpdateInfoInput{TaskID: original.ID}
	changed := false

	title := m.fields[TitleField].value
	if strings.TrimSpace(title) != original.Title {
		input.Title = &title
		changed = true
	}
	description := m.fields[DescriptionField].value
	if strings.TrimSpace(description) != original.Description {
		input.Description = &description
		changed = true
	}
	scopesText := m.fields[ScopesField].value
	if scopesText != formatScopes(original.PathScopes) {
		scopes := splitScopes(scopesText)
		input.PathScopes = &scopes
		changed = true
	}
	criteriaText := m.fields[CriteriaField].value
	if criteriaText != formatCriteria(original.AcceptanceCriteria) {
		criteria := parseCriteria(criteriaText)
		input.AcceptanceCriteria = &criteria
		changed = true
	}

	parentText := strings.TrimSpace(m.fields[ParentField].value)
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

// allowedStatuses lists the transitions the status machine permits.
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
