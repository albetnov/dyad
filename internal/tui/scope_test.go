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
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/task"
	"github.com/albetnov/dyad/internal/tui/editor"
)

func openScopes(t *testing.T, m Model) Model {
	t.Helper()
	m, _ = send(t, m, keyPress('a'))
	m = typeText(t, m, "Scoped task")
	m, _ = send(t, m, specialKey(tea.KeyTab)) // PARENT
	m, _ = send(t, m, specialKey(tea.KeyTab)) // SCOPES
	return m
}

func TestScopePickerListsLedgerScopesNotTasks(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m = openScopes(t, m)
	m, cmd := send(t, m, specialKey(tea.KeySpace))
	if cmd == nil {
		t.Fatal("opening the picker did not request ledger records")
	}
	m, _ = send(t, m, runCmd(t, cmd))

	want := []string{"internal/store/**", "src/auth/**", "tests/auth_test.go"}
	got := m.form.FilteredScopes()
	if len(got) != len(want) {
		t.Fatalf("scopes = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("scopes = %v, want %v", got, want)
		}
	}

	picker := ansi.Strip(strings.Join(m.form.ScopePickerLines(m.modalContentWidth(), m.modalContentHeight()), "\n"))
	for _, scope := range want {
		if !strings.Contains(picker, scope) {
			t.Fatalf("picker is missing %q:\n%s", scope, picker)
		}
	}
	for _, title := range []string{"OAuth middleware", "Route wiring", "TUI shell", "Repo contract"} {
		if strings.Contains(picker, title) {
			t.Fatalf("picker lists the task title %q:\n%s", title, picker)
		}
	}
	if !strings.Contains(picker, "[ ]") {
		t.Fatalf("picker is missing its selection marks:\n%s", picker)
	}
}

func TestScopePickerSearchesTogglesAndAdds(t *testing.T) {
	m, loader := sizedLoaded(t, baseOptions(), 80, 24)
	m = openScopes(t, m)
	m, cmd := send(t, m, specialKey(tea.KeySpace))
	m, _ = send(t, m, runCmd(t, cmd))

	m = typeText(t, m, "auth")
	if got := m.form.FilteredScopes(); len(got) != 2 || got[0] != "src/auth/**" || got[1] != "tests/auth_test.go" {
		t.Fatalf("filtered scopes = %v", got)
	}
	if query, ok := m.form.ScopeAddQuery(); !ok || query != "auth" {
		t.Fatalf("partial filter add query = %q, %v", query, ok)
	}

	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if got := m.form.FieldValue(editor.ScopesField); got != "src/auth/**" {
		t.Fatalf("scopes after first toggle = %q", got)
	}
	m, _ = send(t, m, specialKey(tea.KeyDown))
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if got := m.form.FieldValue(editor.ScopesField); got != "src/auth/**, tests/auth_test.go" {
		t.Fatalf("scopes after second toggle = %q", got)
	}
	picker := ansi.Strip(strings.Join(m.form.ScopePickerLines(m.modalContentWidth(), m.modalContentHeight()), "\n"))
	if !strings.Contains(picker, "[x] src/auth/**") || !strings.Contains(picker, "[x] tests/auth_test.go") {
		t.Fatalf("picker does not show both selected scopes:\n%s", picker)
	}

	m, _ = send(t, m, ctrlKey('u'))
	m = typeText(t, m, "docs/**")
	if query, ok := m.form.ScopeAddQuery(); !ok || query != "docs/**" {
		t.Fatalf("add query = %q, %v", query, ok)
	}
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if got := m.form.FieldValue(editor.ScopesField); got != "src/auth/**, tests/auth_test.go, docs/**" {
		t.Fatalf("scopes after custom add = %q", got)
	}

	m, _ = send(t, m, specialKey(tea.KeyEscape))
	if m.form.ScopeOpen() || m.form.Kind() != editor.KindNew {
		t.Fatalf("esc left scopeOpen=%v form=%v", m.form.ScopeOpen(), m.form.Kind())
	}
	if m.form.FocusField() != editor.ScopesField {
		t.Fatalf("focus = %d, want SCOPES after closing the picker", m.form.FocusField())
	}

	m, cmd = send(t, m, specialKey(tea.KeyEnter))
	msg := runCmd(t, cmd).(editor.SavedMsg)
	if msg.Err != nil {
		t.Fatalf("save failed: %v", msg.Err)
	}
	if len(loader.added) != 1 {
		t.Fatalf("AddTask calls = %d, want 1", len(loader.added))
	}
	want := []string{"src/auth/**", "tests/auth_test.go", "docs/**"}
	got := loader.added[0].PathScopes
	if len(got) != len(want) {
		t.Fatalf("saved scopes = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("saved scopes = %v, want %v", got, want)
		}
	}
}

func TestScopePickerOpensWithTypedFilter(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m = openScopes(t, m)

	m, cmd := send(t, m, keyPress('s'))
	if !m.form.ScopeOpen() || m.form.ScopeQuery() != "s" {
		t.Fatalf("typing did not open the picker with a filter")
	}
	if cmd != nil {
		m, _ = send(t, m, runCmd(t, cmd))
	}
	for _, r := range "tore" {
		m, _ = send(t, m, keyPress(r))
	}
	if m.form.ScopeQuery() != "store" {
		t.Fatalf("query = %q, want store", m.form.ScopeQuery())
	}
	if got := m.form.FilteredScopes(); len(got) != 1 || got[0] != "internal/store/**" {
		t.Fatalf("filtered scopes = %v", got)
	}
}

func TestScopePickerKeepsCurrentScopesSelected(t *testing.T) {
	m, _ := sizedLoaded(t, baseOptions(), 80, 24)
	m, _ = send(t, m, keyPress('j'))
	m, _ = send(t, m, keyPress('e'))
	m, _ = send(t, m, specialKey(tea.KeyTab)) // PARENT
	m, _ = send(t, m, specialKey(tea.KeyTab)) // SCOPES
	m, cmd := send(t, m, specialKey(tea.KeySpace))
	m, _ = send(t, m, runCmd(t, cmd))

	picker := ansi.Strip(strings.Join(m.form.ScopePickerLines(m.modalContentWidth(), m.modalContentHeight()), "\n"))
	if !strings.Contains(picker, "[x] src/auth/**") || !strings.Contains(picker, "[x] tests/auth_test.go") {
		t.Fatalf("current scopes are not selected:\n%s", picker)
	}

	// Sorted options are internal/store/**, src/auth/**, tests/auth_test.go.
	m, _ = send(t, m, specialKey(tea.KeyDown))
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if got := m.form.FieldValue(editor.ScopesField); got != "tests/auth_test.go" {
		t.Fatalf("scopes after removing one = %q", got)
	}
}

func TestScopePickerEmptyLedgerOffersCustomScope(t *testing.T) {
	loader := &fakeLoader{project: fixtureProject()}
	m := New(t.Context(), Backend{Loader: loader}, baseOptions())
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = send(t, m, loadedMsg{project: fixtureProject()})
	m, _ = send(t, m, keyPress('a'))
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, cmd := send(t, m, specialKey(tea.KeySpace))
	if cmd != nil {
		t.Fatal("a missing catalog requested records")
	}
	picker := ansi.Strip(strings.Join(m.form.ScopePickerLines(m.modalContentWidth(), m.modalContentHeight()), "\n"))
	if !strings.Contains(picker, "no known scopes; type to add one") {
		t.Fatalf("empty picker is missing its hint:\n%s", picker)
	}
	m = typeText(t, m, "docs/**")
	if query, ok := m.form.ScopeAddQuery(); !ok || query != "docs/**" {
		t.Fatalf("add query = %q, %v", query, ok)
	}
	m, _ = send(t, m, specialKey(tea.KeyEnter))
	if got := m.form.FieldValue(editor.ScopesField); got != "docs/**" {
		t.Fatalf("scopes after add = %q", got)
	}
}

func TestScopePickerBoundsLongLists(t *testing.T) {
	tasks := make([]task.Task, 0, 12)
	for i := 1; i <= 12; i++ {
		tasks = append(tasks, task.Task{
			ID:        core.TaskID(i),
			ProjectID: 1,
			Title:     "Task",
			PathScopes: []string{
				fmt.Sprintf("area/%02d/**", i),
			},
			Status: task.StatusUnassigned,
		})
	}
	loader := &fakeLoader{project: fixtureProject(), tasks: tasks}
	m := New(t.Context(), Backend{Loader: loader}, baseOptions())
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = send(t, m, loadedMsg{project: fixtureProject(), tasks: tasks})
	m, _ = send(t, m, keyPress('a'))
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, _ = send(t, m, specialKey(tea.KeySpace))

	lines := m.form.ScopePickerLines(m.modalContentWidth(), m.modalContentHeight())
	if len(lines) != 8 {
		t.Fatalf("picker rendered %d lines, want a sheet with the filter and the five-row cap", len(lines))
	}
	sheet := ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(sheet, "1/12") {
		t.Fatalf("sheet status is missing 1/12:\n%s", sheet)
	}
	if !strings.Contains(sheet, "area/01/**") {
		t.Fatalf("picker is missing the first scope:\n%s", sheet)
	}

	for range 6 {
		m, _ = send(t, m, specialKey(tea.KeyDown))
	}
	lines = m.form.ScopePickerLines(m.modalContentWidth(), m.modalContentHeight())
	sheet = ansi.Strip(strings.Join(lines, "\n"))
	if !strings.Contains(sheet, "7/12") {
		t.Fatalf("sheet status is missing 7/12 after moving:\n%s", sheet)
	}
	if strings.Contains(sheet, "area/01/**") {
		t.Fatalf("the window did not scroll past the first scope:\n%s", sheet)
	}
}

type failingScopeCatalog struct{ *fakeLoader }

func (f failingScopeCatalog) Decisions(context.Context) ([]decision.Decision, error) {
	return nil, errors.New("catalog offline")
}

func TestScopePickerSurvivesCatalogFailure(t *testing.T) {
	loader := newFakeLoader()
	m := New(t.Context(), Backend{Loader: loader, Catalog: failingScopeCatalog{loader}}, baseOptions())
	m, _ = send(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = send(t, m, loadedMsgFor(t, loader))
	m, _ = send(t, m, keyPress('a'))
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, _ = send(t, m, specialKey(tea.KeyTab))
	m, cmd := send(t, m, specialKey(tea.KeySpace))
	if cmd == nil {
		t.Fatal("opening the picker did not request records")
	}
	m, _ = send(t, m, runCmd(t, cmd))
	if m.recordsErr == nil {
		t.Fatal("catalog failure was not recorded")
	}

	picker := ansi.Strip(strings.Join(m.form.ScopePickerLines(m.modalContentWidth(), m.modalContentHeight()), "\n"))
	if !strings.Contains(picker, "! catalog") {
		t.Fatalf("picker is missing the catalog error:\n%s", picker)
	}
	if !strings.Contains(picker, "src/auth/**") {
		t.Fatalf("picker lost the task scopes after the catalog failed:\n%s", picker)
	}
}
