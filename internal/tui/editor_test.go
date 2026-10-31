package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

func TestNewTaskFormCreatesTask(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('a'))
	if m.form.kind != formNewTask || m.focus != FocusInspector {
		t.Fatalf("form kind = %v, focus = %v, want NEW TASK in the inspector", m.form.kind, m.focus)
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "NEW TASK") {
		t.Fatalf("frame is missing the new-task heading:\n%s", frame)
	}

	m = typeText(t, m, "Ledger checklist")
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m = typeText(t, m, "oauth")
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, cmd := send(t, m, specialKey(tea.KeySpace))
	if cmd == nil {
		t.Fatal("opening the scope picker did not request the ledger scopes")
	}
	m, _ = send(t, m, runCmd(t, cmd))
	m = typeText(t, m, "src/**")
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	m = typeText(t, m, "tests/ledger_test.go")
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	m, _ = send(t, m, specialKey(tea.KeyEscape))
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m = typeText(t, m, "[x] tests pass; [ ] docs written")
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m = typeText(t, m, "created from the TUI")

	m, cmd = send(t, m, specialKey(tea.KeyEnter))
	msg, ok := runCmd(t, cmd).(mutationMsg)
	if !ok {
		t.Fatalf("submit returned %T, want mutationMsg", cmd)
	}
	if msg.kind != mutationAdd || msg.err != nil {
		t.Fatalf("mutation = (%v, %v), want a successful add", msg.kind, msg.err)
	}
	if len(loader.added) != 1 {
		t.Fatalf("AddTask calls = %d, want 1", len(loader.added))
	}
	input := loader.added[0]
	if input.ProjectID != 1 || input.Title != "Ledger checklist" || input.Description != "created from the TUI" {
		t.Fatalf("add input = %+v", input)
	}
	if input.ParentID == nil || *input.ParentID != 2 {
		t.Fatalf("parent = %v, want TSK-2", input.ParentID)
	}
	if len(input.PathScopes) != 2 || input.PathScopes[1] != "tests/ledger_test.go" {
		t.Fatalf("scopes = %v", input.PathScopes)
	}
	if len(input.AcceptanceCriteria) != 2 || !input.AcceptanceCriteria[0].Satisfied ||
		input.AcceptanceCriteria[1].Satisfied || input.AcceptanceCriteria[1].Text != "docs written" {
		t.Fatalf("criteria = %+v", input.AcceptanceCriteria)
	}

	m = applyMutationResult(t, m, msg)
	if m.form.kind != formNone || m.selectedID != 6 {
		t.Fatalf("after save: form = %v, selected = %s, want none and TSK-6", m.form.kind, m.selectedID)
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "Ledger checklist") {
		t.Fatalf("tree is missing the created task:\n%s", frame)
	}
}

func TestEditFormUpdatesOnlyChangedFields(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('e'))
	if m.form.kind != formEditTask || m.form.taskID != 2 {
		t.Fatalf("form = (%v, %s), want edit TSK-2", m.form.kind, m.form.taskID)
	}
	if got := m.form.fields[fieldTitle].value; got != "OAuth middleware" {
		t.Fatalf("prefilled title = %q", got)
	}
	if got := m.form.fields[fieldScopes].value; got != "src/auth/**, tests/auth_test.go" {
		t.Fatalf("prefilled scopes = %q", got)
	}
	if got := m.form.fields[fieldCriteria].value; got != "[x] Unit tests pass; [ ] Integration test passes" {
		t.Fatalf("prefilled criteria = %q", got)
	}

	m, _ = send(t, m, specialKey(tea.KeyEnd))
	m = typeText(t, m, " v2")
	for range 4 {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	m = typeText(t, m, " rewritten")

	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	msg := runCmd(t, cmd).(mutationMsg)
	if msg.kind != mutationEdit || msg.err != nil {
		t.Fatalf("mutation = (%v, %v)", msg.kind, msg.err)
	}
	if len(loader.infoUpdates) != 1 {
		t.Fatalf("UpdateTaskInfo calls = %d, want 1", len(loader.infoUpdates))
	}
	input := loader.infoUpdates[0]
	if input.Title == nil || *input.Title != "OAuth middleware v2" {
		t.Fatalf("title = %v, want the edited title", input.Title)
	}
	if input.Description == nil || *input.Description != " rewritten" {
		t.Fatalf("description = %v, want the edited description", input.Description)
	}
	if input.PathScopes != nil || input.AcceptanceCriteria != nil || input.ParentID != nil || input.ClearParent {
		t.Fatalf("unchanged fields were sent: %+v", input)
	}

	m = applyMutationResult(t, m, msg)
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "OAuth middleware v2") {
		t.Fatalf("inspector is missing the edited title:\n%s", frame)
	}
}

func TestEditFormWithoutChangesDoesNotSubmit(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('e'))
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd != nil {
		t.Fatal("unchanged form returned a command")
	}
	if m.form.kind != formNone || m.focus != FocusTree {
		t.Fatalf("form = %v, focus = %v, want the form closed", m.form.kind, m.focus)
	}
	if len(loader.infoUpdates) != 0 {
		t.Fatalf("UpdateTaskInfo calls = %d, want 0", len(loader.infoUpdates))
	}
}

func TestEditFormClearParent(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('j'))
	if m.selectedID != 3 {
		t.Fatalf("selected = %s, want TSK-3", m.selectedID)
	}
	m, _ = send(t, m, keyPress('e'))
	// Move to PARENT and choose the clear row.
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, _ = send(t, m, specialKey(tea.KeySpace))
	for range m.parentTotal() {
		m, _ = send(t, m, specialKey(tea.KeyUp))
	}
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	msg := runCmd(t, cmd).(mutationMsg)
	if msg.err != nil {
		t.Fatalf("clear parent failed: %v", msg.err)
	}
	input := loader.infoUpdates[0]
	if !input.ClearParent || input.ParentID != nil {
		t.Fatalf("update = %+v, want ClearParent", input)
	}
}

func TestStatusFormAppliesTransition(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('s'))
	if m.form.kind != formStatus {
		t.Fatalf("form = %v, want the status picker", m.form.kind)
	}
	if len(m.form.choices) != 4 || m.form.choices[0] != task.StatusAwaitingReview {
		t.Fatalf("choices = %v, want the in_progress transitions", m.form.choices)
	}
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "STATUS TSK-2") || !strings.Contains(frame, "MOVE TO") ||
		!strings.Contains(frame, "awaiting_review") {
		t.Fatalf("status frame is missing its choices:\n%s", frame)
	}

	m, _ = send(t, m, specialKey(tea.KeyTab))
	m = typeText(t, m, "route wired")
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	msg := runCmd(t, cmd).(mutationMsg)
	if msg.kind != mutationStatus || msg.err != nil {
		t.Fatalf("mutation = (%v, %v)", msg.kind, msg.err)
	}
	if len(loader.statusUpdates) != 1 {
		t.Fatalf("UpdateStatus calls = %d, want 1", len(loader.statusUpdates))
	}
	input := loader.statusUpdates[0]
	if input.Status != task.StatusAwaitingReview || input.Summary != "route wired" {
		t.Fatalf("status input = %+v", input)
	}
	m = applyMutationResult(t, m, msg)
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "REVIEW") {
		t.Fatalf("inspector did not show the new status:\n%s", frame)
	}
}

func TestStatusFormRefusesTerminalTask(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, cmd := send(t, m, keyPress('s'))
	if cmd != nil || m.form.kind != formNone {
		t.Fatalf("terminal task opened a status form")
	}
	if !strings.Contains(m.actionErr, "no further transitions") {
		t.Fatalf("actionErr = %q", m.actionErr)
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "! TSK-1 is done; no further transitions") {
		t.Fatalf("frame is missing the terminal-state error:\n%s", frame)
	}
}

func TestClaimActionRecordsAgent(t *testing.T) {
	options := baseOptions()
	options.Agent = task.AgentInfo{Label: "teatest", Harness: "test-harness", Model: "test-model"}
	m, loader := sizedLoaded(t, options, 80, 24)
	for range 4 {
		m, _ = send(t, m, keyPress('j'))
	}
	if m.selectedID != 5 {
		t.Fatalf("selected = %s, want TSK-5", m.selectedID)
	}

	m, cmd := send(t, m, keyPress('c'))
	msg := runCmd(t, cmd).(mutationMsg)
	if msg.kind != mutationClaim || msg.err != nil {
		t.Fatalf("mutation = (%v, %v)", msg.kind, msg.err)
	}
	if len(loader.claims) != 1 {
		t.Fatalf("Claim calls = %d, want 1", len(loader.claims))
	}
	if got := loader.claims[0].Agent; got.Label != "teatest" || got.Harness != "test-harness" {
		t.Fatalf("claim agent = %+v", got)
	}
	m = applyMutationResult(t, m, msg)
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "teatest · test-harness") {
		t.Fatalf("inspector is missing the claim identity:\n%s", frame)
	}
}

func TestClaimActionSurfacesFailure(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, cmd := send(t, m, keyPress('c'))
	msg := runCmd(t, cmd).(mutationMsg)
	if !errors.Is(msg.err, core.ErrConflict) {
		t.Fatalf("claim error = %v, want conflict", msg.err)
	}
	m, _ = send(t, m, msg)
	if m.actionErr != "conflict" {
		t.Fatalf("actionErr = %q", m.actionErr)
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "! conflict") {
		t.Fatalf("frame is missing the claim error:\n%s", frame)
	}
}

func TestFormTextKeysDoNotTriggerCommands(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('a'))
	m, cmd := send(t, m, keyPress('q'))
	if cmd != nil {
		t.Fatalf("q in a text field returned a command")
	}
	if got := m.form.fields[fieldTitle].value; got != "q" {
		t.Fatalf("title = %q, want q", got)
	}

	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.form.kind != formNone {
		t.Fatal("esc did not cancel the form")
	}
}

func TestInputFieldEditing(t *testing.T) {
	field := inputField{value: "abc", cursor: 3}
	field.handleKey(keyPress('d'))
	field.handleKey(specialKey(tea.KeyLeft))
	field.handleKey(keyPress('X'))
	if field.value != "abcXd" || field.cursor != 4 {
		t.Fatalf("value = %q cursor = %d, want abcXd at 4", field.value, field.cursor)
	}
	field.handleKey(specialKey(tea.KeyBackspace))
	if field.value != "abcXd"[:3]+"d" || field.cursor != 3 {
		t.Fatalf("after backspace value = %q cursor = %d", field.value, field.cursor)
	}
	field.handleKey(specialKey(tea.KeyHome))
	field.handleKey(keyPress('Z'))
	if field.value != "Zabcd" || field.cursor != 1 {
		t.Fatalf("after home insert value = %q cursor = %d", field.value, field.cursor)
	}
	field.handleKey(specialKey(tea.KeyEnd))
	field.handleKey(specialKey(tea.KeyDelete))
	if field.value != "Zabcd" {
		t.Fatalf("delete at end changed the value to %q", field.value)
	}
	field.insert(" multi\nline")
	if strings.ContainsAny(field.value, "\n") {
		t.Fatalf("insert kept a newline: %q", field.value)
	}
}

func TestFormCycleFocusBackwards(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('a'))
	m, _ = send(t, m, specialKey(tea.KeyTab))
	if m.form.focus != fieldParent {
		t.Fatalf("focus = %d, want PARENT", m.form.focus)
	}
	m, _ = send(t, m, tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if m.form.focus != fieldTitle {
		t.Fatalf("focus = %d, want TITLE after shift+tab", m.form.focus)
	}
}

// failingEditor rejects creates so the form's error path can be exercised.
type failingEditor struct{ *fakeLoader }

func (f failingEditor) AddTask(context.Context, task.AddInput) (task.Task, error) {
	return task.Task{}, fmt.Errorf("%w: title is required", core.ErrInvalidInput)
}

func TestFormKeepsValidationError(t *testing.T) {
	loader := newFakeLoader()
	backend := Backend{Loader: loader, Editor: failingEditor{loader}, Catalog: loader}
	m := New(context.Background(), backend, baseOptions())
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = send(t, m, loadedMsgFor(t, loader))

	m, _ = send(t, m, keyPress('a'))
	m = typeText(t, m, "bad")
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	msg := runCmd(t, cmd).(mutationMsg)
	if !errors.Is(msg.err, core.ErrInvalidInput) {
		t.Fatalf("error = %v, want invalid input", msg.err)
	}
	m, _ = send(t, m, msg)
	if m.form.kind != formNewTask || m.form.busy {
		t.Fatalf("form = %v busy = %v, want the form open and idle", m.form.kind, m.form.busy)
	}
	if !strings.Contains(m.form.err, "title is required") {
		t.Fatalf("form error = %q", m.form.err)
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "! invalid input: title is required") {
		t.Fatalf("frame is missing the form error:\n%s", frame)
	}
}

func TestStatusFormConfirmsTerminalTransition(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('s'))
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('j'))
	if got := m.form.choices[m.form.choice]; got != task.StatusDone {
		t.Fatalf("choice = %s, want done", got)
	}

	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd != nil || !m.form.confirm {
		t.Fatalf("first enter did not arm the confirmation: cmd=%v confirm=%v", cmd != nil, m.form.confirm)
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "press enter again to mark TSK-2 done") {
		t.Fatalf("frame is missing the confirmation:\n%s", frame)
	}

	m, _ = send(t, m, keyPress('k'))
	if m.form.confirm {
		t.Fatal("changing the choice did not clear the confirmation")
	}
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	m, cmd = send(t, m, specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("confirmed enter returned no command")
	}
	msg := runCmd(t, cmd).(mutationMsg)
	if msg.kind != mutationStatus || msg.err != nil {
		t.Fatalf("mutation = (%v, %v)", msg.kind, msg.err)
	}
	if len(loader.statusUpdates) != 1 || loader.statusUpdates[0].Status != task.StatusDone {
		t.Fatalf("status updates = %+v", loader.statusUpdates)
	}

}
