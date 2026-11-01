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
	"github.com/albetnov/dyad/internal/tui/editor"
)

func TestNewTaskFormCreatesTask(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('a'))
	if m.form.Kind() != editor.KindNew || m.focus != FocusInspector {
		t.Fatalf("form kind = %v, focus = %v, want NEW TASK in the inspector", m.form.Kind(), m.focus)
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

	m, cmd = send(t, m, ctrlKey('s'))
	msg, ok := runCmd(t, cmd).(editor.SavedMsg)
	if !ok {
		t.Fatalf("submit returned %T, want editor.SavedMsg", cmd)
	}
	if msg.Kind != editor.KindNew || msg.Err != nil {
		t.Fatalf("mutation = (%v, %v), want a successful add", msg.Kind, msg.Err)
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

	m = applySaved(t, m, msg)
	if m.form.Kind() != editor.KindNone || m.tree.SelectedID() != 6 {
		t.Fatalf("after save: form = %v, selected = %s, want none and TSK-6", m.form.Kind(), m.tree.SelectedID())
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "Ledger checklist") {
		t.Fatalf("tree is missing the created task:\n%s", frame)
	}
}

func TestDescriptionPreviewRendersAndSaves(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('a'))
	m = typeText(t, m, "Markdown task")
	for range 4 {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	if got := m.form.FocusField(); got != editor.DescriptionField {
		t.Fatalf("focus = %d, want DESC", got)
	}
	if line, _ := m.footerLayout(); line != " tab field  enter newline  ctrl+p preview  ctrl+s save  esc cancel" {
		t.Fatalf("description footer = %q", line)
	}

	const draft = "## Context **bold** `code`"
	m = typeText(t, m, draft)
	m, _ = send(t, m, ctrlKey('p'))
	if !m.form.Previewing() {
		t.Fatal("Ctrl+P did not open the preview")
	}
	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{"## Context", "bold", "code", "MARKDOWN"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("preview frame is missing %q:\n%s", want, frame)
		}
	}
	if line, _ := m.footerLayout(); line != " j/k scroll  ctrl+p write  ctrl+s save  esc cancel" {
		t.Fatalf("preview footer = %q", line)
	}

	m = typeText(t, m, "x")
	if got := m.form.FieldValue(editor.DescriptionField); got != draft {
		t.Fatalf("typing in preview changed the draft to %q", got)
	}

	m, cmd := send(t, m, ctrlKey('s'))
	msg, ok := runCmd(t, cmd).(editor.SavedMsg)
	if !ok || msg.Err != nil || msg.Kind != editor.KindNew {
		t.Fatalf("preview save = (%T, %v)", msg, msg.Err)
	}
	if len(loader.added) != 1 || loader.added[0].Description != draft {
		t.Fatalf("saved description = %q, want the Markdown draft", loader.added[0].Description)
	}
}

func TestEditFormUpdatesOnlyChangedFields(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('e'))
	if m.form.Kind() != editor.KindEdit || m.form.TaskID() != 2 {
		t.Fatalf("form = (%v, %s), want edit TSK-2", m.form.Kind(), m.form.TaskID())
	}
	if got := m.form.FieldValue(editor.TitleField); got != "OAuth middleware" {
		t.Fatalf("prefilled title = %q", got)
	}
	if got := m.form.FieldValue(editor.ScopesField); got != "src/auth/**, tests/auth_test.go" {
		t.Fatalf("prefilled scopes = %q", got)
	}
	if got := m.form.FieldValue(editor.CriteriaField); got != "[x] Unit tests pass\n[ ] Integration test passes" {
		t.Fatalf("prefilled criteria = %q", got)
	}

	m, _ = send(t, m, specialKey(tea.KeyEnd))
	m = typeText(t, m, " v2")
	for range 4 {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	m = typeText(t, m, " rewritten")

	m, cmd := send(t, m, ctrlKey('s'))
	msg := runCmd(t, cmd).(editor.SavedMsg)
	if msg.Kind != editor.KindEdit || msg.Err != nil {
		t.Fatalf("mutation = (%v, %v)", msg.Kind, msg.Err)
	}
	if len(loader.infoUpdates) != 1 {
		t.Fatalf("UpdateTaskInfo calls = %d, want 1", len(loader.infoUpdates))
	}
	input := loader.infoUpdates[0]
	if input.Title == nil || *input.Title != "OAuth middleware v2" {
		t.Fatalf("title = %v, want the edited title", input.Title)
	}
	if input.Description == nil || *input.Description != fixtureTasks()[1].Description+" rewritten" {
		t.Fatalf("description = %v, want the edited description", input.Description)
	}
	if input.PathScopes != nil || input.AcceptanceCriteria != nil || input.ParentID != nil || input.ClearParent {
		t.Fatalf("unchanged fields were sent: %+v", input)
	}

	m = applySaved(t, m, msg)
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
	if m.form.Kind() != editor.KindNone || m.focus != FocusTree {
		t.Fatalf("form = %v, focus = %v, want the form closed", m.form.Kind(), m.focus)
	}
	if len(loader.infoUpdates) != 0 {
		t.Fatalf("UpdateTaskInfo calls = %d, want 0", len(loader.infoUpdates))
	}
}

func TestEditFormClearParent(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('j'))
	if m.tree.SelectedID() != 3 {
		t.Fatalf("selected = %s, want TSK-3", m.tree.SelectedID())
	}
	m, _ = send(t, m, keyPress('e'))
	// Move to PARENT and choose the clear row.
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, _ = send(t, m, specialKey(tea.KeySpace))
	for range m.form.ParentTotal() {
		m, _ = send(t, m, specialKey(tea.KeyUp))
	}
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	msg := runCmd(t, cmd).(editor.SavedMsg)
	if msg.Err != nil {
		t.Fatalf("clear parent failed: %v", msg.Err)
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
	if m.form.Kind() != editor.KindStatus {
		t.Fatalf("form = %v, want the status picker", m.form.Kind())
	}
	if len(m.form.Choices()) != 4 || m.form.Choices()[0] != task.StatusAwaitingReview {
		t.Fatalf("choices = %v, want the in_progress transitions", m.form.Choices())
	}
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "STATUS TSK-2") || !strings.Contains(frame, "MOVE TO") ||
		!strings.Contains(frame, "awaiting_review") {
		t.Fatalf("status frame is missing its choices:\n%s", frame)
	}

	m, _ = send(t, m, specialKey(tea.KeyTab))
	m = typeText(t, m, "route wired")
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	msg := runCmd(t, cmd).(editor.SavedMsg)
	if msg.Kind != editor.KindStatus || msg.Err != nil {
		t.Fatalf("mutation = (%v, %v)", msg.Kind, msg.Err)
	}
	if len(loader.statusUpdates) != 1 {
		t.Fatalf("UpdateStatus calls = %d, want 1", len(loader.statusUpdates))
	}
	input := loader.statusUpdates[0]
	if input.Status != task.StatusAwaitingReview || input.Summary != "route wired" {
		t.Fatalf("status input = %+v", input)
	}
	m = applySaved(t, m, msg)
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "REVIEW") {
		t.Fatalf("inspector did not show the new status:\n%s", frame)
	}
}

func TestStatusFormRefusesTerminalTask(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, cmd := send(t, m, keyPress('s'))
	if cmd != nil || m.form.Kind() != editor.KindNone {
		t.Fatalf("terminal task opened a status form")
	}
	if !strings.Contains(m.inspect.ActionError(), "no further transitions") {
		t.Fatalf("actionErr = %q", m.inspect.ActionError())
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
	if m.tree.SelectedID() != 5 {
		t.Fatalf("selected = %s, want TSK-5", m.tree.SelectedID())
	}

	m, cmd := send(t, m, keyPress('c'))
	msg := runCmd(t, cmd).(claimMsg)
	if msg.err != nil {
		t.Fatalf("claim error = %v", msg.err)
	}
	if len(loader.claims) != 1 {
		t.Fatalf("Claim calls = %d, want 1", len(loader.claims))
	}
	if got := loader.claims[0].Agent; got.Label != "teatest" || got.Harness != "test-harness" {
		t.Fatalf("claim agent = %+v", got)
	}
	m = applyClaim(t, m, msg)
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "teatest · test-harness") {
		t.Fatalf("inspector is missing the claim identity:\n%s", frame)
	}
}

func TestUnclaimActionClearsClaim(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	if m.tree.SelectedID() != 2 {
		t.Fatalf("selected = %s, want TSK-2", m.tree.SelectedID())
	}

	m, cmd := send(t, m, keyPress('U'))
	msg, ok := runCmd(t, cmd).(unclaimMsg)
	if !ok {
		t.Fatalf("unclaim returned %T, want unclaimMsg", msg)
	}
	if msg.err != nil {
		t.Fatalf("unclaim error = %v", msg.err)
	}
	if len(loader.unclaims) != 1 || loader.unclaims[0] != 2 {
		t.Fatalf("Unclaim calls = %+v, want TSK-2", loader.unclaims)
	}

	m = applyUnclaim(t, m, msg)
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, "OPEN") {
		t.Fatalf("inspector is missing the reopened status:\n%s", frame)
	}
	if strings.Contains(frame, "CLAIM     agent-a") {
		t.Fatalf("inspector still shows the cleared claim:\n%s", frame)
	}
}

func TestUnclaimActionSurfacesFailure(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	done := loader.tasks[0]
	done.Status = task.StatusDone
	loader.tasks[0] = done
	m, _ = send(t, m, loadedMsgFor(t, loader))
	if m.tree.SelectedID() != 1 {
		t.Fatalf("selected = %s, want TSK-1", m.tree.SelectedID())
	}

	m, cmd := send(t, m, keyPress('U'))
	msg := runCmd(t, cmd).(unclaimMsg)
	if !errors.Is(msg.err, core.ErrConflict) {
		t.Fatalf("unclaim error = %v, want ErrConflict", msg.err)
	}
	m = applyUnclaim(t, m, msg)
	frame := ansi.Strip(m.View().Content)
	if !strings.Contains(frame, core.ErrConflict.Error()) {
		t.Fatalf("frame is missing the unclaim error:\n%s", frame)
	}
}

func TestClaimActionSurfacesFailure(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, cmd := send(t, m, keyPress('c'))
	msg := runCmd(t, cmd).(claimMsg)
	if !errors.Is(msg.err, core.ErrConflict) {
		t.Fatalf("claim error = %v, want conflict", msg.err)
	}
	m, _ = send(t, m, msg)
	if m.inspect.ActionError() != "conflict" {
		t.Fatalf("actionErr = %q", m.inspect.ActionError())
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
	if got := m.form.FieldValue(editor.TitleField); got != "q" {
		t.Fatalf("title = %q, want q", got)
	}

	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.form.Kind() != editor.KindNone {
		t.Fatal("esc did not cancel the form")
	}
}

func TestFormCycleFocusBackwards(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('a'))
	m, _ = send(t, m, specialKey(tea.KeyTab))
	if m.form.FocusField() != editor.ParentField {
		t.Fatalf("focus = %d, want PARENT", m.form.FocusField())
	}
	m, _ = send(t, m, tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if m.form.FocusField() != editor.TitleField {
		t.Fatalf("focus = %d, want TITLE after shift+tab", m.form.FocusField())
	}
}

func TestTaskFormIsAModalWithRequiredAndChevrons(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 120, 30)
	m, _ = send(t, m, keyPress('a'))

	lines := strings.Split(ansi.Strip(m.View().Content), "\n")
	// The deck is 28 rows on a 30-row terminal; the 25-row form card is centred
	// over it, so the desk's top edges stay visible above the card.
	if !strings.Contains(lines[1], "TASKS") || !strings.Contains(lines[1], "Repo contract and module path") {
		t.Fatalf("the desk is not visible above the modal:\n%s", ansi.Strip(m.View().Content))
	}
	if strings.Contains(lines[1], "╔") {
		t.Fatalf("a deck card is still focused behind the modal:\n%s", ansi.Strip(m.View().Content))
	}
	if !strings.Contains(lines[2], "NEW TASK") {
		t.Fatalf("form is not drawn over the deck:\n%s", ansi.Strip(m.View().Content))
	}
	if idx := strings.Index(lines[2], "╔═ NEW TASK"); idx <= 0 || !strings.Contains(lines[2][:idx], "│") {
		t.Fatalf("the deck does not show beside the modal:\n%s", ansi.Strip(m.View().Content))
	}

	frame := ansi.Strip(m.View().Content)
	for _, want := range []string{"TITLE", "REQUIRED", "PARENT", "SCOPES", "CRITERIA", "DESC", "▾"} {
		if !strings.Contains(frame, want) {
			t.Fatalf("form is missing %q:\n%s", want, frame)
		}
	}

	narrow, _ := sizedLoaded(t, baseOptions(), 80, 24)
	narrow, _ = send(t, narrow, keyPress('a'))
	lines = strings.Split(ansi.Strip(narrow.View().Content), "\n")
	if !strings.Contains(lines[1], "TASKS") || !strings.Contains(lines[1], "Repo contract and module path") {
		t.Fatalf("the desk is not visible above the 80-column modal:\n%s", ansi.Strip(narrow.View().Content))
	}
	if !strings.Contains(lines[2], "NEW TASK") {
		t.Fatalf("the 80-column modal is not drawn over the deck:\n%s", ansi.Strip(narrow.View().Content))
	}
	if strings.Contains(lines[1], "╔") {
		t.Fatalf("an 80-column deck card is focused behind the modal:\n%s", ansi.Strip(narrow.View().Content))
	}

	slim, _ := sizedLoaded(t, baseOptions(), 60, 24)
	slim, _ = send(t, slim, keyPress('a'))
	lines = strings.Split(ansi.Strip(slim.View().Content), "\n")
	if strings.Contains(lines[1], "╔") {
		t.Fatalf("the narrow deck card is focused behind the modal:\n%s", ansi.Strip(slim.View().Content))
	}
}

func TestTextareaKeepsNewlinesAndSavesWithCtrlS(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('a'))
	m = typeText(t, m, "Child task")
	for range 3 {
		m, _ = send(t, m, specialKey(tea.KeyTab))
	}
	if m.form.FocusField() != editor.CriteriaField {
		t.Fatalf("focus = %d, want CRITERIA", m.form.FocusField())
	}

	m = typeText(t, m, "first")
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	m = typeText(t, m, "second")
	m, _ = send(t, m, ctrlKey('t'))
	if got := m.form.FieldValue(editor.CriteriaField); got != "[ ] first\n[x] second" {
		t.Fatalf("criteria = %q, want seeded items and a toggled second", got)
	}

	m, cmd := send(t, m, ctrlKey('s'))
	msg := runCmd(t, cmd).(editor.SavedMsg)
	if msg.Err != nil {
		t.Fatalf("save failed: %v", msg.Err)
	}
	criteria := loader.added[0].AcceptanceCriteria
	if len(criteria) != 2 || criteria[0].Text != "first" || !criteria[1].Satisfied {
		t.Fatalf("criteria = %+v", criteria)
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
	m := docketModel(New(context.Background(), backend, baseOptions()))
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = send(t, m, loadedMsgFor(t, loader))

	m, _ = send(t, m, keyPress('a'))
	m = typeText(t, m, "bad")
	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	msg := runCmd(t, cmd).(editor.SavedMsg)
	if !errors.Is(msg.Err, core.ErrInvalidInput) {
		t.Fatalf("error = %v, want invalid input", msg.Err)
	}
	m, _ = send(t, m, msg)
	if m.form.Kind() != editor.KindNew || m.form.Busy() {
		t.Fatalf("form = %v busy = %v, want the form open and idle", m.form.Kind(), m.form.Busy())
	}
	if !strings.Contains(m.form.Error(), "title is required") {
		t.Fatalf("form error = %q", m.form.Error())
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
	if got := m.form.Choices()[m.form.Choice()]; got != task.StatusDone {
		t.Fatalf("choice = %s, want done", got)
	}

	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	if cmd != nil || !m.form.Confirming() {
		t.Fatalf("first enter did not arm the confirmation: cmd=%v confirm=%v", cmd != nil, m.form.Confirming())
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "press enter again to mark TSK-2 done") {
		t.Fatalf("frame is missing the confirmation:\n%s", frame)
	}

	m, _ = send(t, m, keyPress('k'))
	if m.form.Confirming() {
		t.Fatal("changing the choice did not clear the confirmation")
	}
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	m, cmd = send(t, m, specialKey(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("confirmed enter returned no command")
	}
	msg := runCmd(t, cmd).(editor.SavedMsg)
	if msg.Kind != editor.KindStatus || msg.Err != nil {
		t.Fatalf("mutation = (%v, %v)", msg.Kind, msg.Err)
	}
	if len(loader.statusUpdates) != 1 || loader.statusUpdates[0].Status != task.StatusDone {
		t.Fatalf("status updates = %+v", loader.statusUpdates)
	}

}
