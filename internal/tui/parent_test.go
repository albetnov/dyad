package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/editor"
)

// openParents opens the new-task form and focuses PARENT.
func openParents(t *testing.T, m Model) Model {
	t.Helper()
	m, _ = send(t, m, keyPress('a'))
	m = typeText(t, m, "Child task")
	m, _ = send(t, m, specialKey(tea.KeyTab))
	return m
}

func parentIDs(tasks []task.Task) []core.TaskID {
	ids := make([]core.TaskID, 0, len(tasks))
	for _, t := range tasks {
		ids = append(ids, t.ID)
	}
	return ids
}

func TestParentPickerSelectsATaskBySearch(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m = openParents(t, m)

	m, _ = send(t, m, specialKey(tea.KeySpace))
	if !m.form.ParentOpen() {
		t.Fatal("space did not open the parent dropdown")
	}
	picker := ansi.Strip(strings.Join(m.form.ParentPickerLines(m.inspectorContentWidth(), m.paneRows), "\n"))
	for _, want := range []string{"no parent", "TSK-1", "Repo contract", "TSK-2", "OAuth middleware"} {
		if !strings.Contains(picker, want) {
			t.Fatalf("parent picker is missing %q:\n%s", want, picker)
		}
	}
	if !strings.Contains(picker, "[x] no parent") {
		t.Fatalf("the empty parent is not marked:\n%s", picker)
	}

	m = typeText(t, m, "oauth")
	options := m.form.FilteredParents()
	if len(options) != 1 || options[0].ID != 2 {
		t.Fatalf("filtered parents = %v, want only TSK-2", parentIDs(options))
	}
	picker = ansi.Strip(strings.Join(m.form.ParentPickerLines(m.inspectorContentWidth(), m.paneRows), "\n"))
	if strings.Contains(picker, "no parent") {
		t.Fatalf("the clear row survived a typed filter:\n%s", picker)
	}

	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if m.form.ParentOpen() {
		t.Fatal("choosing a parent left the dropdown open")
	}
	if got := m.form.FieldValue(editor.ParentField); got != "TSK-2" {
		t.Fatalf("parent field = %q, want TSK-2", got)
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "TSK-2  OAuth middleware") {
		t.Fatalf("the field does not show the parent's title:\n%s", frame)
	}

	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	msg := runCmd(t, cmd).(editor.SavedMsg)
	if msg.Err != nil {
		t.Fatalf("save failed: %v", msg.Err)
	}
	if len(loader.added) != 1 || loader.added[0].ParentID == nil || *loader.added[0].ParentID != 2 {
		t.Fatalf("add input = %+v, want parent TSK-2", loader.added)
	}
}

func TestParentPickerExcludesSelfAndDescendants(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('e'))
	if m.form.TaskID() != 2 {
		t.Fatalf("editing = %s, want TSK-2", m.form.TaskID())
	}
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, _ = send(t, m, specialKey(tea.KeySpace))

	got := parentIDs(m.form.FilteredParents())
	if len(got) != 2 || got[0] != 1 || got[1] != 5 {
		t.Fatalf("candidates = %v, want TSK-1 and TSK-5", got)
	}
	picker := ansi.Strip(strings.Join(m.form.ParentPickerLines(m.inspectorContentWidth(), m.paneRows), "\n"))
	for _, banned := range []string{"OAuth middleware", "Route wiring", "FTS search"} {
		if strings.Contains(picker, banned) {
			t.Fatalf("picker lists %q, which would create a cycle:\n%s", banned, picker)
		}
	}
}

func TestParentPickerClearsTheParent(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('e'))
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, _ = send(t, m, specialKey(tea.KeySpace))

	if m.form.ParentIndex() != 2 {
		t.Fatalf("opened on row %d, want the current parent row", m.form.ParentIndex())
	}
	for range m.form.ParentTotal() {
		m, _ = send(t, m, specialKey(tea.KeyUp))
	}
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if got := m.form.FieldValue(editor.ParentField); got != "" {
		t.Fatalf("parent field = %q, want empty", got)
	}
	if frame := ansi.Strip(m.View().Content); !strings.Contains(frame, "PARENT") || !strings.Contains(frame, "none") {
		t.Fatalf("the cleared field does not read none:\n%s", frame)
	}

	m, cmd := send(t, m, specialKey(tea.KeyEnter))
	msg := runCmd(t, cmd).(editor.SavedMsg)
	if msg.Err != nil {
		t.Fatalf("save failed: %v", msg.Err)
	}
	input := loader.infoUpdates[0]
	if !input.ClearParent || input.ParentID != nil {
		t.Fatalf("update = %+v, want ClearParent", input)
	}
}

func TestParentPickerEscapeKeepsTheParent(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('e'))
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, _ = send(t, m, specialKey(tea.KeySpace))
	m = typeText(t, m, "auth")
	m, _ = send(t, m, specialKey(tea.KeyEscape))

	if m.form.ParentOpen() || m.form.Kind() != editor.KindEdit {
		t.Fatalf("esc left parentOpen=%v form=%v", m.form.ParentOpen(), m.form.Kind())
	}
	if got := m.form.FieldValue(editor.ParentField); got != "TSK-2" {
		t.Fatalf("parent field = %q, want the untouched TSK-2", got)
	}
	if m.form.FocusField() != editor.ParentField {
		t.Fatalf("focus = %d, want PARENT", m.form.FocusField())
	}
}

func TestParentPickerBoundsLongLists(t *testing.T) {
	tasks := make([]task.Task, 0, 12)
	for i := 1; i <= 12; i++ {
		tasks = append(tasks, task.Task{
			ID:        core.TaskID(i),
			ProjectID: 1,
			Title:     fmt.Sprintf("Task %02d", i),
			Status:    task.StatusUnassigned,
		})
	}
	loader := &fakeLoader{project: fixtureProject(), tasks: tasks}
	m := New(context.Background(), Backend{Loader: loader}, baseOptions())
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = send(t, m, loadedMsg{project: fixtureProject(), tasks: tasks})
	m = openParents(t, m)
	m, _ = send(t, m, specialKey(tea.KeySpace))

	lines := m.form.ParentPickerLines(m.inspectorContentWidth(), m.paneRows)
	if len(lines) != 8 {
		t.Fatalf("picker rendered %d lines, want a sheet with the filter and the five-row cap", len(lines))
	}
	sheet := ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(sheet, "1/13") {
		t.Fatalf("sheet status is missing 1/13:\n%s", sheet)
	}
	if !strings.Contains(sheet, "no parent") || !strings.Contains(sheet, "Task 01") {
		t.Fatalf("picker is missing its first rows:\n%s", sheet)
	}

	for range 6 {
		m, _ = send(t, m, specialKey(tea.KeyDown))
	}
	sheet = ansi.Strip(strings.Join(m.form.ParentPickerLines(m.inspectorContentWidth(), m.paneRows), "\n"))
	if !strings.Contains(sheet, "7/13") {
		t.Fatalf("sheet status is missing 7/13 after moving:\n%s", sheet)
	}
	if strings.Contains(sheet, "Task 01") || strings.Contains(sheet, "no parent") {
		t.Fatalf("the window did not scroll past the first rows:\n%s", sheet)
	}
}

func TestFlatParentPickerKeepsItsStatus(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 60, 18)
	m = openParents(t, m)
	m, _ = send(t, m, specialKey(tea.KeySpace))
	if m.paneRows >= 16 {
		t.Fatalf("paneRows = %d, want the flat picker", m.paneRows)
	}

	lines := m.form.ParentPickerLines(m.inspectorContentWidth(), m.paneRows)
	picker := ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(picker, "1/6") || !strings.Contains(picker, "FILTER") {
		t.Fatalf("the flat parent picker lost its filter or position:\n%s", picker)
	}
}
