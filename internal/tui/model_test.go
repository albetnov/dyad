package tui

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/albetnov/dyad/internal/coordination"
	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/index"
	"github.com/albetnov/dyad/internal/workspace"
	xansi "github.com/charmbracelet/x/ansi"
)

type fakeBackend struct {
	data    Data
	query   string
	results []index.Hit
	actions []Action
}

func (b *fakeBackend) Load(context.Context) (Data, error)  { return b.data, nil }
func (b *fakeBackend) InitWorkspace(context.Context) error { return nil }
func (b *fakeBackend) Search(_ context.Context, query string) (index.SearchResult, error) {
	b.query = query
	return index.SearchResult{Query: query, State: index.State{Fresh: true, Valid: true}, Results: b.results}, nil
}
func (b *fakeBackend) Act(_ context.Context, action Action, _ string) error {
	b.actions = append(b.actions, action)
	return nil
}
func (b *fakeBackend) BootstrapCoordinator(context.Context) error { return nil }
func (b *fakeBackend) RecoverCoordinator(context.Context) error   { return nil }

func TestWorkspaceGlanceOpensTaskAndSearchResult(t *testing.T) {
	backend := fixtureBackend()
	model := New(t.Context(), backend, Options{})
	model.width, model.height = 80, 24
	model, _ = update(t, model, loadedMsg{data: backend.data})
	if model.page != pageGlance {
		t.Fatalf("initial page = %v, want Glance", model.page)
	}
	if header := xansi.Strip(model.header()); !strings.Contains(header, "Dyad / dyad") {
		t.Fatalf("workspace header omits repository identity: %q", header)
	}
	if view := xansi.Strip(model.render()); !strings.Contains(view, "GLANCE") || !strings.Contains(view, "READY TASKS") {
		t.Fatalf("initial view is missing the workspace cover or ready queue:\n%s", view)
	}
	model, _ = update(t, model, key('2'))
	model, _ = update(t, model, key(tea.KeyEnter))
	if model.page != pageTask {
		t.Fatalf("enter on docket opened page %v, want task detail", model.page)
	}
	if view := xansi.Strip(model.render()); !strings.Contains(view, "Ship the preview") || !strings.Contains(view, "Single-agent workflow") {
		t.Fatalf("task detail did not render document content:\n%s", model.render())
	}

	model, _ = update(t, model, key('/'))
	for _, r := range "ownership" {
		model, _ = update(t, model, key(r))
	}
	model, cmd := update(t, model, key(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("search did not return a tea.Cmd")
	}
	model, _ = update(t, model, cmd())
	if backend.query != "ownership" || len(model.searchResult.Results) != 1 {
		t.Fatalf("search query=%q results=%d", backend.query, len(model.searchResult.Results))
	}
	model, _ = update(t, model, key(tea.KeyEnter))
	if model.page != pageTask || model.taskID != backend.results[0].ID {
		t.Fatalf("search result did not open its task: page=%v task=%s", model.page, model.taskID)
	}
}

func TestSearchTwoModeInput(t *testing.T) {
	backend := fixtureBackend()
	backend.results = append(backend.results, index.Hit{ID: fixtureChildTaskID, Kind: "task", Path: "tasks/child.md", Title: "Child task"})
	model := New(t.Context(), backend, Options{})
	model.width, model.height = 80, 24
	model, _ = update(t, model, loadedMsg{data: backend.data})
	model, _ = update(t, model, key('/'))
	for _, r := range "jacket kayak" {
		model, _ = update(t, model, key(r))
	}
	if model.searchQuery != "jacket kayak" || model.searchMove {
		t.Fatalf("type mode: query=%q move=%t, want j/k typed as text", model.searchQuery, model.searchMove)
	}

	// Enter submits and switches to move mode: j/k now navigate and
	// leave the query alone.
	model, cmd := update(t, model, key(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("search did not return a tea.Cmd")
	}
	model, _ = update(t, model, cmd())
	if backend.query != "jacket kayak" {
		t.Fatalf("backend search query = %q, want %q", backend.query, "jacket kayak")
	}
	if !model.searchMove {
		t.Fatal("results did not enter move mode")
	}
	model, _ = update(t, model, key('j'))
	if model.selected != 1 || model.searchQuery != "jacket kayak" {
		t.Fatalf("after j in move mode: selected=%d query=%q, want move with query intact", model.selected, model.searchQuery)
	}
	model, _ = update(t, model, key('k'))
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyDown})
	if model.selected != 1 {
		t.Fatalf("after down: selected=%d, want 1", model.selected)
	}
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyUp})
	if model.selected != 0 {
		t.Fatalf("after up: selected=%d, want 0", model.selected)
	}

	// Esc steps back to type mode with query and results intact;
	// typing then diverges the query, and the results line names the
	// query the displayed results belong to.
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyDown})
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyEscape})
	if model.searchMove || model.page != pageSearch || model.searchQuery != "jacket kayak" || model.selected != 1 {
		t.Fatalf("after esc: move=%t page=%v query=%q selected=%d, want type mode in search with selection kept",
			model.searchMove, model.page, model.searchQuery, model.selected)
	}
	model, _ = update(t, model, key('j'))
	if model.searchQuery != "jacket kayakj" {
		t.Fatalf("query after typing in type mode = %q, want jacket kayakj", model.searchQuery)
	}
	if view := xansi.Strip(model.render()); !strings.Contains(view, `results for "jacket kayak"`) {
		t.Fatalf("diverged results line does not name the searched query:\n%s", view)
	}

	// Backspace in move mode returns to type mode applying the edit.
	model, cmd = update(t, model, key(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("re-search did not return a tea.Cmd")
	}
	model, _ = update(t, model, cmd())
	if backend.query != "jacket kayakj" || !model.searchMove {
		t.Fatalf("re-search: backend query=%q move=%t, want jacket kayakj in move mode", backend.query, model.searchMove)
	}
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyBackspace})
	if model.searchMove || model.searchQuery != "jacket kayak" {
		t.Fatalf("after backspace in move mode: move=%t query=%q, want type mode with jacket kayak", model.searchMove, model.searchQuery)
	}
}

func TestSearchEscReturnsToOrigin(t *testing.T) {
	backend := fixtureBackend()
	model := New(t.Context(), backend, Options{})
	model.width, model.height = 80, 24
	model, _ = update(t, model, loadedMsg{data: backend.data})
	model, _ = update(t, model, key('2'))
	if model.page != pageDocket {
		t.Fatalf("page = %v, want docket", model.page)
	}
	model, _ = update(t, model, key('/'))
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyEscape})
	if model.page != pageDocket {
		t.Fatalf("esc in type mode returned to page %v, want origin docket", model.page)
	}

	model, _ = update(t, model, key('/'))
	for _, r := range "ownership" {
		model, _ = update(t, model, key(r))
	}
	model, cmd := update(t, model, key(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("search did not return a tea.Cmd")
	}
	model, _ = update(t, model, cmd())
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyEscape})
	if model.page != pageSearch || model.searchMove {
		t.Fatalf("first esc: page=%v move=%t, want type mode still in search", model.page, model.searchMove)
	}
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyEscape})
	if model.page != pageDocket {
		t.Fatalf("second esc returned to page %v, want origin docket", model.page)
	}
}

func TestSearchQuestionHitOpensQuestionDetail(t *testing.T) {
	backend := fixtureBackend()
	question := document.Document{
		Path: "questions/ship-without-warning.md", Kind: document.KindQuestion, ID: fixtureQuestionID,
		Fields: map[string]any{
			"question": "Should the preview ship without ownership warnings?", "status": "open", "priority": "critical",
			"task_id": fixtureTaskID, "created_at": "2026-12-06T00:00:00Z",
		},
	}
	backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents, question)
	backend.results = []index.Hit{{ID: fixtureQuestionID, Kind: "question", Path: question.Path,
		Title: "Should the preview ship without ownership warnings?", Snippet: "ownership warnings"}}
	model := New(t.Context(), backend, Options{})
	model.width, model.height = 80, 24
	model, _ = update(t, model, loadedMsg{data: backend.data})
	model, _ = update(t, model, key('/'))
	for _, r := range "ownership" {
		model, _ = update(t, model, key(r))
	}
	model, cmd := update(t, model, key(tea.KeyEnter))
	if cmd == nil {
		t.Fatal("search did not return a tea.Cmd")
	}
	model, _ = update(t, model, cmd())
	model, _ = update(t, model, key(tea.KeyEnter))
	if model.page != pageQuestion || model.questionID != fixtureQuestionID {
		t.Fatalf("question hit opened page=%v question=%s, want question detail %s", model.page, model.questionID, fixtureQuestionID)
	}
}

func TestSearchGoldens(t *testing.T) {
	for _, tc := range []struct {
		name   string
		width  int
		height int
		query  string
	}{
		{name: "search_80x24", width: 80, height: 24, query: "ownership"},
		{name: "search_60x12", width: 60, height: 12, query: "ownership"},
		{name: "search_empty_80x24", width: 80, height: 24, query: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backend := fixtureBackend()
			backend.results = []index.Hit{
				{ID: fixtureTaskID, Kind: "task", Path: "tasks/preview.md", Title: "Ship the preview", Snippet: "Support ownership and dependencies across every registered workspace before the preview ships."},
				{ID: fixtureDecisionID, Kind: "decision", Path: "decisions/identity.md", Title: "Keep documents authoritative", Snippet: "Repository Markdown remains the durable source; the index is derived and disposable."},
				{ID: fixtureQuestionID, Kind: "question", Path: "questions/ship-without-warning.md", Title: "Should the preview ship without ownership warnings?", Snippet: "The preview currently warns on every unowned record."},
				{ID: fixtureReleaseID, Kind: "release", Path: "releases/preview.md", Title: "Preview milestone", Snippet: "Covers the ownership preview work."},
				{ID: fixtureChildTaskID, Kind: "task", Path: "tasks/child.md", Title: "Write tree coverage", Snippet: "Ownership coverage for the tree."},
			}
			model := New(t.Context(), backend, Options{Color: false})
			model.width, model.height = tc.width, tc.height
			model, _ = update(t, model, loadedMsg{data: backend.data})
			model, _ = update(t, model, key('/'))
			if tc.query != "" {
				for _, r := range tc.query {
					model, _ = update(t, model, key(r))
				}
				var cmd tea.Cmd
				model, cmd = update(t, model, key(tea.KeyEnter))
				if cmd == nil {
					t.Fatal("search did not return a tea.Cmd")
				}
				model, _ = update(t, model, cmd())
			}
			actual := model.render()
			if strings.Contains(actual, "\x1b[38;") || strings.Contains(actual, "\x1b[48;") {
				t.Fatal("NO_COLOR render contains ANSI foreground or background color")
			}
			assertPreviewGolden(t, tc.name, actual)
		})
	}
}

func TestSearchStateRenders(t *testing.T) {
	backend := fixtureBackend()
	newSearchModel := func(width, height int) Model {
		model := New(t.Context(), backend, Options{Color: false})
		model.data = backend.data
		model.loading = false
		model.width, model.height = width, height
		model.page = pageSearch
		return model
	}

	noMatches := newSearchModel(80, 24)
	noMatches.searchQuery = "zzz"
	noMatches.searchResult = index.SearchResult{Query: "zzz", State: index.State{Fresh: true, Valid: true}}
	if view := xansi.Strip(noMatches.render()); !strings.Contains(view, `No matches for "zzz".`) {
		t.Fatalf("no-results state missing worded empty:\n%s", view)
	}

	stale := newSearchModel(80, 24)
	stale.searchQuery = "ownership"
	stale.searchError = "index synchronization failed"
	stale.searchResult = index.SearchResult{Query: "ownership", State: index.State{Stale: true}}
	view := xansi.Strip(stale.render())
	for _, want := range []string{"! SEARCH UNAVAILABLE", "index synchronization failed", "old hits are withheld", "Leave search and press r to refresh"} {
		if !strings.Contains(view, want) {
			t.Fatalf("stale error state missing %q:\n%s", want, view)
		}
	}

	searching := newSearchModel(80, 24)
	searching.searchQuery = "own"
	searching.searching = true
	view = xansi.Strip(searching.render())
	if !strings.Contains(view, "Searching current workspace…") || !strings.Contains(view, "searching…") {
		t.Fatalf("searching state missing its worded states:\n%s", view)
	}

	scrolled := newSearchModel(60, 12)
	scrolled.searchQuery = "ownership"
	scrolled.searchMove = true
	scrolled.selected = 4
	scrolled.searchResult = index.SearchResult{Query: "ownership", State: index.State{Fresh: true, Valid: true}, Results: []index.Hit{
		{ID: fixtureTaskID, Kind: "task", Path: "tasks/preview.md", Title: "Ship the preview", Snippet: "Support ownership."},
		{ID: fixtureDecisionID, Kind: "decision", Path: "decisions/identity.md", Title: "Keep documents authoritative", Snippet: "Durable source."},
		{ID: fixtureQuestionID, Kind: "question", Path: "questions/ship-without-warning.md", Title: "Ship without warnings?", Snippet: "Warnings everywhere."},
		{ID: fixtureReleaseID, Kind: "release", Path: "releases/preview.md", Title: "Preview milestone", Snippet: "Ownership preview work."},
		{ID: fixtureChildTaskID, Kind: "task", Path: "tasks/child.md", Title: "Write tree coverage", Snippet: "Ownership coverage for the tree."},
	}}
	view = xansi.Strip(scrolled.render())
	if !strings.Contains(view, "+1 above") {
		t.Fatalf("scrolled window does not count hits above:\n%s", view)
	}
	if !strings.Contains(view, "Write tree coverage") {
		t.Fatalf("selected hit at the end is not visible:\n%s", view)
	}

	single := newSearchModel(80, 24)
	single.searchQuery = "ownership"
	single.searchResult = index.SearchResult{Query: "ownership", State: index.State{Fresh: true, Valid: true},
		Results: []index.Hit{{ID: fixtureTaskID, Kind: "task", Path: "tasks/preview.md", Title: "Ship the preview", Snippet: "Ownership."}}}
	if view := xansi.Strip(single.render()); !strings.Contains(view, "1 result ·") || strings.Contains(view, "1 results") {
		t.Fatalf("single-hit summary is not pluralized:\n%s", view)
	}

	long := newSearchModel(60, 12)
	long.searchQuery = strings.Repeat("a", 50) + "tailend"
	if view := xansi.Strip(long.render()); !strings.Contains(view, "tailend▏") {
		t.Fatalf("over-long query loses its tail and caret:\n%s", view)
	}

	idless := newSearchModel(80, 24)
	idless.openSearchHit(index.Hit{Kind: "context", Path: "context/home.md"})
	if idless.message != "This search result has no canonical document ID: context/home.md" {
		t.Fatalf("ID-less hit message = %q, want path appended", idless.message)
	}
}

func TestGlanceSelectionStaysWithinVisibleReadyTasks(t *testing.T) {
	backend := fixtureBackend()
	unready := document.Document{
		Path: "tasks/blocked.md", Kind: document.KindTask, ID: fixtureChildTaskID,
		Fields: map[string]any{"title": "Wait for repository analysis", "status": "blocked"},
	}
	backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents, unready)
	backend.data.Readiness.Tasks = append(backend.data.Readiness.Tasks, coordination.TaskReadiness{
		ID: fixtureChildTaskID, Path: unready.Path, Title: "Wait for repository analysis", Status: "blocked", Ready: false,
	})
	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	model.width, model.height = 80, 24
	model.page = pageDocket
	model.taskID = fixtureChildTaskID

	updated, _ := model.handleKey(key('1'))
	model = updated.(Model)
	if model.page != pageGlance || model.taskID != fixtureTaskID {
		t.Fatalf("Glance focused task = %s, want the visible ready task %s", model.taskID, fixtureTaskID)
	}
	updated, _ = model.handleKey(key('j'))
	model = updated.(Model)
	if task, ok := model.selectedReadyTask(); !ok || task.Document.ID != fixtureTaskID {
		t.Fatalf("Glance moved outside its visible ready queue: %+v, ok=%t", task, ok)
	}
	view := xansi.Strip(model.render())
	// The blocked task is surfaced in ATTENTION, but selection and
	// Enter above stayed within the ready queue.
	if !strings.Contains(view, "ATTENTION") || !strings.Contains(view, "Wait for") {
		t.Fatalf("Glance does not surface the blocked task in ATTENTION:\n%s", view)
	}
	updated, _ = model.handleKey(key(tea.KeyEnter))
	model = updated.(Model)
	if model.page != pageTask || model.taskID != fixtureTaskID {
		t.Fatalf("Glance opened page=%v task=%s, want the ready task detail", model.page, model.taskID)
	}
	model, _ = update(t, model, key('1'))
	backend.data.Readiness.Tasks[0].Ready = false
	backend.data.Readiness.Tasks[1].Ready = true
	model, _ = update(t, model, loadedMsg{data: backend.data})
	if task, ok := model.selectedReadyTask(); !ok || task.Document.ID != fixtureChildTaskID || model.taskID != fixtureChildTaskID {
		t.Fatalf("refresh left Glance focused outside the ready queue: task=%+v ok=%t taskID=%s", task, ok, model.taskID)
	}
}

func TestGlanceReadyFocusRenderEvidence(t *testing.T) {
	backend := fixtureBackend()
	ready := document.Document{
		Path: "tasks/ready-child.md", Kind: document.KindTask, ID: fixtureActiveTaskID,
		Fields: map[string]any{"title": "Review indexed documents", "status": "unassigned", "parent_id": fixtureTaskID},
	}
	unready := document.Document{
		Path: "tasks/blocked.md", Kind: document.KindTask, ID: fixtureBlockedTaskID,
		Fields: map[string]any{"title": "Wait for repository analysis", "status": "blocked", "parent_id": fixtureTaskID},
	}
	backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents, ready, unready)
	backend.data.Readiness.Tasks = append(backend.data.Readiness.Tasks,
		coordination.TaskReadiness{ID: fixtureActiveTaskID, Path: ready.Path, Title: "Review indexed documents", Status: "unassigned", Ready: true},
		coordination.TaskReadiness{ID: fixtureBlockedTaskID, Path: unready.Path, Title: "Wait for repository analysis", Status: "blocked", Ready: false},
	)
	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	model.width, model.height = 80, 24
	model.page = pageDocket
	model.taskID = fixtureBlockedTaskID
	model, _ = update(t, model, key('1'))
	model, _ = update(t, model, key('j'))
	if model.taskID != fixtureActiveTaskID {
		t.Fatalf("Glance focus = %s, want second visible ready task %s", model.taskID, fixtureActiveTaskID)
	}
	assertPreviewGolden(t, "glance_ready_focus_mixed_80x24", model.render())

	backend.data.Readiness.Tasks[1].Ready = false
	backend.data.Readiness.Tasks[2].Ready = true
	backend.data.Readiness.Tasks[2].Status = "unassigned"
	for i := range backend.data.Snapshot.Documents {
		if backend.data.Snapshot.Documents[i].ID == fixtureBlockedTaskID {
			backend.data.Snapshot.Documents[i].Fields["status"] = "unassigned"
		}
	}
	model.message = "Refreshing workspace…"
	model, _ = update(t, model, loadedMsg{data: backend.data})
	if task, ok := model.selectedReadyTask(); !ok || task.Document.ID != fixtureTaskID || model.taskID != fixtureTaskID {
		t.Fatalf("refresh focus = %+v, ok=%t, ID=%s; want the remaining ready task %s", task, ok, model.taskID, fixtureTaskID)
	}
	assertPreviewGolden(t, "glance_refresh_ready_focus_80x24", model.render())
}

func TestDocketReadyFilterDefaultToggleAndEmpty(t *testing.T) {
	backend := fixtureBackend()
	activeParent := document.Document{
		Path: "tasks/active-parent.md", Kind: document.KindTask, ID: fixtureActiveTaskID,
		Fields: map[string]any{"title": "Active parent task", "status": "in_progress"},
	}
	readyChild := document.Document{
		Path: "tasks/ready-child.md", Kind: document.KindTask, ID: fixtureChildTaskID,
		Fields: map[string]any{"title": "Ready child task", "status": "unassigned", "parent_id": fixtureActiveTaskID},
	}
	blockedSibling := document.Document{
		Path: "tasks/blocked-sibling.md", Kind: document.KindTask, ID: fixtureBlockedTaskID,
		Fields: map[string]any{"title": "Blocked sibling task", "status": "blocked", "parent_id": fixtureTaskID},
	}
	backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents, activeParent, readyChild, blockedSibling)
	backend.data.Readiness.Tasks = append(backend.data.Readiness.Tasks,
		coordination.TaskReadiness{ID: fixtureActiveTaskID, Path: activeParent.Path, Title: "Active parent task", Status: "in_progress"},
		coordination.TaskReadiness{ID: fixtureChildTaskID, Path: readyChild.Path, Title: "Ready child task", Status: "unassigned", Ready: true},
		coordination.TaskReadiness{ID: fixtureBlockedTaskID, Path: blockedSibling.Path, Title: "Blocked sibling task", Status: "blocked"},
	)

	model := New(t.Context(), backend, Options{})
	model.width, model.height = 80, 24
	model, _ = update(t, model, loadedMsg{data: backend.data})
	model, _ = update(t, model, key('2'))
	if model.page != pageDocket {
		t.Fatalf("page = %v, want docket", model.page)
	}
	if model.tasksAll {
		t.Fatal("docket filter should default to ready-only")
	}
	visibleIDs := map[string]bool{}
	for _, task := range model.visibleTasks() {
		visibleIDs[task.Document.ID] = true
	}
	for _, want := range []string{fixtureTaskID, fixtureChildTaskID, fixtureActiveTaskID} {
		if !visibleIDs[want] {
			t.Fatalf("ready filter omitted %s (want ready task or ancestor); visible=%v", want, visibleIDs)
		}
	}
	if visibleIDs[fixtureBlockedTaskID] {
		t.Fatal("ready filter included blocked sibling")
	}
	view := xansi.Strip(model.render())
	for _, want := range []string{"TASKS · READY", "Ship the preview", "Ready child task", "Active pare", "a all"} {
		if !strings.Contains(view, want) {
			t.Fatalf("ready-default view missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Blocked sibling task") {
		t.Fatalf("ready-default view leaked blocked sibling:\n%s", view)
	}

	model, _ = update(t, model, key('a'))
	if !model.tasksAll {
		t.Fatal("a did not enable the all filter")
	}
	allIDs := map[string]bool{}
	for _, task := range model.visibleTasks() {
		allIDs[task.Document.ID] = true
	}
	if !allIDs[fixtureBlockedTaskID] {
		t.Fatalf("all filter omitted blocked sibling; visible=%v", allIDs)
	}
	view = xansi.Strip(model.render())
	for _, want := range []string{"TASKS · ALL", "a ready"} {
		if !strings.Contains(view, want) {
			t.Fatalf("all-filter view missing %q:\n%s", want, view)
		}
	}
	model, _ = update(t, model, key('a'))
	if model.tasksAll {
		t.Fatal("second a did not return to ready-only")
	}

	emptyBackend := fixtureBackend()
	emptyBackend.data.Readiness.Tasks[0].Ready = false
	empty := New(t.Context(), emptyBackend, Options{})
	empty.width, empty.height = 80, 24
	empty, _ = update(t, empty, loadedMsg{data: emptyBackend.data})
	empty, _ = update(t, empty, key('2'))
	if len(empty.visibleTasks()) != 0 {
		t.Fatalf("empty-ready visible tasks = %v, want none", empty.visibleTasks())
	}
	if _, ok := empty.selectedTask(); ok {
		t.Fatal("empty-ready selectedTask resolved a hidden task")
	}
	view = xansi.Strip(empty.render())
	if strings.Contains(view, "Ship the preview") {
		t.Fatalf("empty-ready view leaked hidden task into case file:\n%s", view)
	}
	for _, want := range []string{"TASKS · READY", "No tasks ready to claim.", "press a to show all tasks"} {
		if !strings.Contains(view, want) {
			t.Fatalf("empty-ready view missing %q:\n%s", want, view)
		}
	}
}

func TestTaskStatusStampColorRenderEvidence(t *testing.T) {
	backend := fixtureBackend()
	active := document.Document{
		Path: "tasks/active.md", Kind: document.KindTask, ID: fixtureActiveTaskID,
		Fields: map[string]any{"title": "Review indexed documents", "status": "in_progress", "parent_id": fixtureTaskID},
	}
	blocked := document.Document{
		Path: "tasks/blocked.md", Kind: document.KindTask, ID: fixtureBlockedTaskID,
		Fields: map[string]any{"title": "Wait for repository analysis", "status": "blocked", "parent_id": fixtureTaskID},
	}
	done := document.Document{
		Path: "tasks/done.md", Kind: document.KindTask, ID: fixtureDoneTaskID,
		Fields: map[string]any{"title": "Record workspace baseline", "status": "done", "parent_id": fixtureTaskID},
	}
	backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents, active, blocked, done)
	backend.data.Readiness.Tasks = append(backend.data.Readiness.Tasks,
		coordination.TaskReadiness{ID: fixtureActiveTaskID, Path: active.Path, Title: "Review indexed documents", Status: "in_progress"},
		coordination.TaskReadiness{ID: fixtureBlockedTaskID, Path: blocked.Path, Title: "Wait for repository analysis", Status: "blocked"},
		coordination.TaskReadiness{ID: fixtureDoneTaskID, Path: done.Path, Title: "Record workspace baseline", Status: "done"},
	)
	model := New(t.Context(), backend, Options{Color: true})
	model.data = backend.data
	model.loading = false
	model.width, model.height = 80, 24
	model.page = pageDocket
	model.tasksAll = true
	model.selectInitial()
	actual := model.render()
	for _, color := range []string{"48;5;214", "48;5;43", "48;5;203", "48;5;236"} {
		if !strings.Contains(actual, color) {
			t.Fatalf("status render omits filled palette color %s:\n%s", color, actual)
		}
	}
	assertPreviewGolden(t, "docket_status_stamps_80x24", actual)
}

func TestConfirmationFooterOnlyOffersConfirmationControls(t *testing.T) {
	model := New(t.Context(), fixtureBackend(), Options{})
	model.width, model.height = 80, 24
	model.page = pageTask
	model.confirm = &confirmation{title: "COMPLETE TASK", body: "Review the current task before completing it."}
	footer := xansi.Strip(model.footer())
	if !strings.Contains(footer, "enter confirm  esc cancel") {
		t.Fatalf("confirmation footer omits its controls: %q", footer)
	}
	for _, hint := range []string{"j/k scroll", "c claim", "x complete"} {
		if strings.Contains(footer, hint) {
			t.Fatalf("confirmation footer still advertises %q: %q", hint, footer)
		}
	}
}

func assertPreviewGolden(t *testing.T, name, actual string) {
	t.Helper()
	path := filepath.Join("testdata", name+".golden")
	if os.Getenv("UPDATE_TUI_GOLDENS") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(actual+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if actual+"\n" != string(want) {
		t.Fatalf("render %s changed; run UPDATE_TUI_GOLDENS=1 go test ./internal/tui", name)
	}
}

func TestMarkdownRendererRendersHeadingsInPlace(t *testing.T) {
	source := "# Ship the preview\n\nSupport **ownership** and `dependencies`.\n\n## Notes\n\n- one\n- two\n"
	for _, ground := range []struct {
		name  string
		color bool
		light bool
	}{
		{name: "dark color", color: true},
		{name: "light color", color: true, light: true},
		{name: "no color", color: false},
	} {
		t.Run(ground.name, func(t *testing.T) {
			lines := renderMarkdown(source, 40, ground.color, ground.light)
			joined := xansi.Strip(strings.Join(lines, "\n"))
			for _, want := range []string{"Ship the preview", "Support ownership and dependencies.", "Notes", "one"} {
				if !strings.Contains(joined, want) {
					t.Fatalf("rendered Markdown omitted %q:\n%s", want, joined)
				}
			}
			for _, raw := range []string{"# Ship", "## Notes", "**ownership**", "`dependencies`"} {
				if strings.Contains(joined, raw) {
					t.Fatalf("rendered Markdown still shows raw source %q:\n%s", raw, joined)
				}
			}
			if !ground.color && (strings.Contains(strings.Join(lines, "\n"), "\x1b[38;") || strings.Contains(strings.Join(lines, "\n"), "\x1b[48;")) {
				t.Fatal("NO_COLOR Markdown render contains ANSI foreground or background color")
			}
		})
	}
}

func TestDetailViewsRenderMarkdownInPlace(t *testing.T) {
	backend := fixtureBackend()
	for i := range backend.data.Snapshot.Documents {
		if backend.data.Snapshot.Documents[i].ID == fixtureDecisionID {
			backend.data.Snapshot.Documents[i].Fields["decision"] = "## Repository Markdown\n\nRepository Markdown remains the durable source."
		}
	}
	model := New(t.Context(), backend, Options{Color: false})
	model.data = backend.data
	model.loading = false
	model.width, model.height = 80, 24
	model.selectInitial()

	model.page = pageTask
	view := xansi.Strip(model.render())
	for _, want := range []string{"Ship the preview", "Support ownership and dependencies."} {
		if !strings.Contains(view, want) {
			t.Fatalf("task detail omitted rendered text %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "# Ship the preview") {
		t.Fatalf("task detail still renders raw Markdown heading:\n%s", view)
	}
	if len(model.markdownCache) == 0 {
		t.Fatal("task detail rendering did not populate the Markdown cache")
	}

	model.page = pageDecision
	view = xansi.Strip(model.render())
	if !strings.Contains(view, "Repository Markdown") || strings.Contains(view, "## Repository Markdown") || !strings.Contains(view, "remains the durable source") {
		t.Fatalf("decision detail did not render its Markdown in place:\n%s", view)
	}
}

func TestDecisionNavigationRendersCurrentDecisionDocument(t *testing.T) {
	backend := fixtureBackend()
	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	model.width, model.height = 80, 24
	model.page = pageDecisions
	updated, _ := model.handleKey(key(tea.KeyEnter))
	model = updated.(Model)
	if model.page != pageDecision || model.decisionID != fixtureDecisionID {
		t.Fatalf("decision selection opened page=%v decision=%s", model.page, model.decisionID)
	}
	view := xansi.Strip(model.render())
	if !strings.Contains(view, "Keep documents authoritative") || !strings.Contains(view, "Repository Markdown remains the durable source.") {
		t.Fatalf("decision detail omitted document fields:\n%s", view)
	}
}

func TestDiagnosticsSurfaceSourceCoordinatorAndIndexRecovery(t *testing.T) {
	backend := fixtureBackend()
	backend.data.Snapshot.Report.Diagnostics = []document.Diagnostic{{
		Code: "field_required", Severity: document.SeverityError, Path: ".dyad/tasks/preview.md", Message: "task title is required", Remediation: "Add a title to the task frontmatter.",
	}}
	backend.data.CoordinatorErr = &coordination.Failure{Code: "coordination_unavailable", Message: "coordinator state is unavailable", Remediation: "Confirm workers have stopped, then run coordinator recovery."}
	backend.data.IndexErr = "index synchronization failed"
	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	model.width, model.height = 80, 24
	model.page = pageDiagnostics
	view := xansi.Strip(model.render())
	for _, fragment := range []string{"[field_required]", "Add a title to the task frontmatter.", "Confirm workers have stopped", "index synchronization failed"} {
		if !strings.Contains(view, fragment) {
			t.Fatalf("diagnostics omitted recovery detail %q:\n%s", fragment, view)
		}
	}
}

func TestCompleteActionRequiresConfirmationAndUsesBackend(t *testing.T) {
	backend := fixtureBackend()
	lease := coordination.Lease{TaskID: fixtureTaskID, LeaseID: "lease-1", WorktreeID: "worktree-1"}
	backend.data.Leases = []coordination.Lease{lease}
	backend.data.Readiness.Tasks[0].Ready = false
	backend.data.Readiness.Tasks[0].Claimed = true
	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	model.taskID = fixtureTaskID
	model.page = pageTask
	updated, cmd := model.chooseAction(operation{action: ActionComplete, taskID: fixtureTaskID})
	model = updated.(Model)
	if cmd != nil || model.confirm == nil {
		t.Fatal("completion did not wait for confirmation")
	}
	updated, cmd = model.Update(key(tea.KeyEnter))
	model = updated.(Model)
	if cmd == nil || model.confirm != nil {
		t.Fatal("confirm did not dispatch the guarded operation")
	}
	updated, _ = model.Update(cmd())
	model = updated.(Model)
	if len(backend.actions) != 1 || backend.actions[0] != ActionComplete {
		t.Fatalf("actions = %v", backend.actions)
	}
}

func TestConfirmedActionReturnsToTaskDetailAfterRefresh(t *testing.T) {
	backend := fixtureBackend()
	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	model.taskID = fixtureTaskID
	model.page = pageActions
	model.actions = []operation{{action: ActionComplete, taskID: fixtureTaskID}}
	updated, _ := model.actionKey(key(tea.KeyEnter))
	model = updated.(Model)
	if model.page != pageTask || len(model.actions) != 0 || model.confirm == nil {
		t.Fatalf("confirmed action left stale menu state: page=%v actions=%v confirm=%+v", model.page, model.actions, model.confirm)
	}

	updated, cmd := model.handleKey(key(tea.KeyEnter))
	model = updated.(Model)
	if cmd == nil || model.page != pageTask || len(model.actions) != 0 || model.confirm != nil {
		t.Fatalf("confirmation did not dispatch from task detail: page=%v actions=%v cmd=%v", model.page, model.actions, cmd)
	}
	updated, reload := model.Update(cmd())
	model = updated.(Model)
	if reload == nil || model.page != pageTask || len(model.actions) != 0 {
		t.Fatalf("successful action did not keep refreshed task detail: page=%v actions=%v reload=%v", model.page, model.actions, reload)
	}
}

func TestConfirmationTextWrapsAtMinimumTerminalSize(t *testing.T) {
	model := New(t.Context(), fixtureBackend(), Options{})
	model.width, model.height = 60, 12
	model.confirm = &confirmation{
		title: "ACCEPT CURRENT REVISION",
		body:  "The task file changed outside Dyad. Confirm that you reviewed the current file; the coordinator will bind your lease to its exact digest without rewriting the source.",
	}
	view := strings.Join(strings.Fields(xansi.Strip(model.render())), " ")
	for _, fragment := range []string{"The task file changed outside Dyad.", "bind your lease to its exact digest", "rewriting the source.", "ENTER confirm"} {
		if !strings.Contains(view, fragment) {
			t.Fatalf("confirmation clipped %q at 60x12:\n%s", fragment, view)
		}
	}
}

func TestExternalRevisionBlocksLifecycleUntilAccepted(t *testing.T) {
	backend := fixtureBackend()
	lease := coordination.Lease{TaskID: fixtureTaskID, LeaseID: "lease-1", WorktreeID: "worktree-1", TaskDigest: "old-digest"}
	backend.data.Leases = []coordination.Lease{lease}
	backend.data.Snapshot.Files = []workspace.SourceFile{{
		Path: "tasks/preview.md", Digest: "new-digest", Document: backend.data.Snapshot.Documents[1],
	}}
	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	model.taskID = fixtureTaskID
	model.page = pageTask

	if task, ok := model.selectedTask(); !ok || !task.RevisionChanged {
		t.Fatalf("selected task did not report revision change: %+v, found=%v", task, ok)
	}
	updated, cmd := model.handleKey(key('x'))
	model = updated.(Model)
	if cmd != nil || model.confirm != nil || !strings.Contains(model.message, "accept the current task revision") {
		t.Fatalf("completion was not blocked pending revision review: cmd=%v confirm=%+v message=%q", cmd, model.confirm, model.message)
	}

	model.message = ""
	model.openActions()
	available := map[Action]bool{}
	for _, op := range model.actions {
		available[op.action] = true
	}
	if !available[ActionAcceptRevision] || available[ActionComplete] || available[ActionReview] || available[ActionBlock] || available[ActionRelease] {
		t.Fatalf("revision-changed task has unsafe actions: %v", model.actions)
	}
}

func TestNarrowDocketTabSwitchesListAndDetail(t *testing.T) {
	backend := fixtureBackend()
	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	model.width, model.height = 60, 12
	model.page = pageDocket
	model.selectInitial()
	updated, _ := model.handleKey(tea.KeyPressMsg{Code: tea.KeyTab})
	model = updated.(Model)
	if model.page != pageTask {
		t.Fatalf("Tab from narrow docket opened page %v, want task detail", model.page)
	}
	updated, _ = model.handleKey(tea.KeyPressMsg{Code: tea.KeyTab})
	model = updated.(Model)
	if model.page != pageDocket {
		t.Fatalf("Tab from task detail opened page %v, want docket", model.page)
	}
}

func TestTaskShortcutsDoNotFireFromDecisionScreens(t *testing.T) {
	for _, scenario := range []struct {
		name string
		page page
		key  rune
	}{
		{name: "decisions", page: pageDecisions, key: 'c'},
		{name: "glance", page: pageGlance, key: 'x'},
		{name: "docket", page: pageDocket, key: 'x'},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			backend := fixtureBackend()
			model := New(t.Context(), backend, Options{})
			model.data = backend.data
			model.loading = false
			model.taskID = fixtureTaskID
			model.page = scenario.page
			updated, cmd := model.handleKey(key(scenario.key))
			model = updated.(Model)
			if cmd != nil || model.confirm != nil || model.page != scenario.page || len(backend.actions) != 0 {
				t.Fatalf("task shortcut fired outside task detail: page=%v actions=%v confirm=%+v cmd=%v", model.page, backend.actions, model.confirm, cmd)
			}
		})
	}
}

func TestDocketPreservesAndFoldsTaskHierarchy(t *testing.T) {
	backend := fixtureBackend()
	child := document.Document{
		Path: "tasks/child.md", Kind: document.KindTask, ID: fixtureChildTaskID,
		Fields: map[string]any{"title": "Write tree coverage", "status": "unassigned", "parent_id": fixtureTaskID},
	}
	backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents, child)
	backend.data.Readiness.Tasks = append(backend.data.Readiness.Tasks, coordination.TaskReadiness{ID: fixtureChildTaskID, Path: child.Path, Title: "Write tree coverage", Status: "unassigned", Ready: true})
	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	model.page = pageDocket
	model.taskID = fixtureTaskID

	tasks := model.tasks()
	if len(tasks) != 2 || tasks[0].Document.ID != fixtureTaskID || tasks[1].Document.ID != fixtureChildTaskID || tasks[1].Depth != 1 || tasks[1].TreePrefix != "└─ " {
		t.Fatalf("task tree = %+v", tasks)
	}
	updated, _ := model.handleKey(key(' '))
	model = updated.(Model)
	if tasks = model.tasks(); len(tasks) != 1 || tasks[0].Document.ID != fixtureTaskID || !strings.Contains(model.taskRow(tasks[0], 0, 50), "[+]") {
		t.Fatalf("folded task tree = %+v", tasks)
	}
	updated, _ = model.handleKey(key(' '))
	model = updated.(Model)
	if tasks = model.tasks(); len(tasks) != 2 || tasks[0].Collapsed {
		t.Fatalf("unfolded task tree = %+v", tasks)
	}
}

func TestTerminalSizeGoldensAndNoColor(t *testing.T) {
	for _, size := range []struct {
		name          string
		width, height int
		page          page
		confirmation  bool
	}{
		{name: "glance_60x12", width: 60, height: 12},
		{name: "glance_80x24", width: 80, height: 24},
		{name: "glance_120x30", width: 120, height: 30},
		{name: "docket_60x12", width: 60, height: 12, page: pageDocket},
		{name: "docket_80x24", width: 80, height: 24, page: pageDocket},
		{name: "task_80x24", width: 80, height: 24, page: pageTask},
		{name: "confirm_60x12", width: 60, height: 12, page: pageTask, confirmation: true},
	} {
		t.Run(size.name, func(t *testing.T) {
			backend := fixtureBackend()
			model := New(t.Context(), backend, Options{Color: false})
			model.data = backend.data
			model.loading = false
			model.width, model.height = size.width, size.height
			model.page = size.page
			model.selectInitial()
			if size.confirmation {
				model.confirm = &confirmation{
					title: "ACCEPT CURRENT REVISION",
					body:  "The task file changed outside Dyad. Confirm that you reviewed the current file; the coordinator will bind your lease to its exact digest without rewriting the source.",
				}
			}
			actual := model.render()
			if strings.Contains(actual, "\x1b[38;") || strings.Contains(actual, "\x1b[48;") {
				t.Fatal("NO_COLOR render contains ANSI foreground or background color")
			}
			path := filepath.Join("testdata", size.name+".golden")
			if os.Getenv("UPDATE_TUI_GOLDENS") == "1" {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(actual+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if actual+"\n" != string(want) {
				t.Fatalf("render changed; run UPDATE_TUI_GOLDENS=1 go test ./internal/tui -run TestTerminalSizeGoldensAndNoColor/%s", size.name)
			}
		})
	}
}

func fixtureBackend() *fakeBackend {
	task := document.Document{
		Path: "tasks/preview.md", Kind: document.KindTask, ID: fixtureTaskID,
		Fields: map[string]any{
			"title": "Ship the preview", "status": "unassigned", "path_scopes": []any{"internal/tui/**"},
			"acceptance_criteria": []any{map[string]any{"text": "Single-agent workflow", "satisfied": true}},
		},
		Body: []byte("# Ship the preview\n\nSupport **ownership** and dependencies.\n"),
	}
	decision := document.Document{
		Path: "decisions/identity.md", Kind: document.KindDecision, ID: fixtureDecisionID,
		Fields: map[string]any{"title": "Keep documents authoritative", "status": "accepted", "decision": "Repository Markdown remains the durable source."},
		Body:   []byte("Local SQLite is derived state."),
	}
	project := document.Document{Path: ".dyad/PROJECT.md", Kind: document.KindProject, ID: fixtureProjectID, Fields: map[string]any{"title": "Dyad"}, Body: []byte("# Dyad\n")}
	ready := coordination.Readiness{Valid: true, Tasks: []coordination.TaskReadiness{{ID: fixtureTaskID, Path: task.Path, Title: "Ship the preview", Status: "unassigned", Ready: true}}}
	return &fakeBackend{
		data: Data{
			Snapshot:  workspace.Snapshot{Report: workspace.Report{Root: "/work/dyad", WorkspaceID: "workspace-1", Valid: true}, Documents: []document.Document{project, task, decision}},
			Readiness: &ready, Index: &index.State{Valid: true, Fresh: true, Documents: 3},
		},
		results: []index.Hit{{ID: fixtureTaskID, Kind: "task", Path: task.Path, Title: "Ship the preview", Snippet: "Support ownership and dependencies."}},
	}
}

func update(t *testing.T, model Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	updated, cmd := model.Update(msg)
	return updated.(Model), cmd
}

func key(value rune) tea.KeyPressMsg {
	if value == tea.KeyEnter {
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	}
	return tea.KeyPressMsg{Code: value, Text: string(value)}
}

const (
	fixtureTaskID        = "0190a219-7c00-7000-8000-000000000101"
	fixtureChildTaskID   = "0190a219-7c00-7000-8000-000000000104"
	fixtureActiveTaskID  = "0190a219-7c00-7000-8000-000000000105"
	fixtureBlockedTaskID = "0190a219-7c00-7000-8000-000000000106"
	fixtureDoneTaskID    = "0190a219-7c00-7000-8000-000000000107"
	fixtureDecisionID    = "0190a219-7c00-7000-8000-000000000102"
	fixtureProjectID     = "0190a219-7c00-7000-8000-000000000103"
	fixtureQuestionID    = "0190a219-7c00-7000-8000-000000000108"
	fixtureQuestion2ID   = "0190a219-7c00-7000-8000-000000000109"
	fixtureQuestion3ID   = "0190a219-7c00-7000-8000-00000000010a"
	fixtureReleaseID     = "0190a219-7c00-7000-8000-00000000010b"
	fixtureRelease2ID    = "0190a219-7c00-7000-8000-00000000010c"
	fixtureRelease3ID    = "0190a219-7c00-7000-8000-00000000010d"
)

func TestGlanceSurfacesOpenQuestions(t *testing.T) {
	backend := fixtureBackend()
	critical := document.Document{
		Path: "questions/ship-without-warning.md", Kind: document.KindQuestion, ID: fixtureQuestionID,
		Fields: map[string]any{
			"question": "Ship without warning?", "priority": "critical", "status": "open",
			"task_id": fixtureTaskID, "release_id": nil, "created_at": "2026-12-06T00:00:00Z",
		},
	}
	high := document.Document{
		Path: "questions/storage-engine.md", Kind: document.KindQuestion, ID: fixtureQuestion2ID,
		Fields: map[string]any{
			"question": "Which cache storage engine?", "priority": "high", "status": "open",
			"created_at": "2026-12-06T01:00:00Z",
		},
	}
	resolved := document.Document{
		Path: "questions/old-question.md", Kind: document.KindQuestion, ID: fixtureQuestion3ID,
		Fields: map[string]any{
			"question": "Old resolved question?", "priority": "critical", "status": "resolved",
			"resolution_decision_id": fixtureDecisionID, "created_at": "2026-12-06T02:00:00Z",
		},
	}
	backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents, high, resolved, critical)

	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	open, criticalCount := model.questionCounts()
	if open != 2 || criticalCount != 1 {
		t.Fatalf("question counts = %d open, %d critical; want 2 and 1", open, criticalCount)
	}
	questions := model.openQuestions()
	if len(questions) != 2 || questions[0].ID != fixtureQuestionID {
		t.Fatalf("open question order = %+v, want critical first", questions)
	}

	model.width, model.height = 80, 24
	view := xansi.Strip(model.render())
	if !strings.Contains(view, "2 questions") || !strings.Contains(view, "1 critical") || !strings.Contains(view, "OPEN QUESTIONS") {
		t.Fatalf("wide Glance does not surface the question counts or section:\n%s", view)
	}
	if !strings.Contains(view, "[critical]") || !strings.Contains(view, "Ship wit") {
		t.Fatalf("wide Glance does not list the critical question:\n%s", view)
	}
	if strings.Contains(view, "Old resolved question?") {
		t.Fatalf("Glance lists a resolved question:\n%s", view)
	}

	model.width, model.height = 60, 24
	view = xansi.Strip(model.render())
	if !strings.Contains(view, "2 questions") || !strings.Contains(view, "1 critical") {
		t.Fatalf("narrow Glance does not surface the question counts:\n%s", view)
	}
	if !strings.Contains(view, "Ship without warning?") {
		t.Fatalf("narrow Glance does not list the full critical question text:\n%s", view)
	}
}

func TestGlanceActivityTally(t *testing.T) {
	backend := fixtureBackend()
	day := func(offset int) string {
		return time.Date(2026, 12, 11-offset, 12, 0, 0, 0, time.Local).Format(time.RFC3339)
	}
	add := func(id, created string) {
		backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents, document.Document{
			Path: "tasks/" + id + ".md", Kind: document.KindTask, ID: id,
			Fields: map[string]any{"title": "T", "status": "open", "created_at": created},
		})
	}
	add("tally-today", day(0))
	add("tally-yesterday-1", day(1))
	add("tally-yesterday-2", day(1))
	add("tally-yesterday-3", day(1))
	add("tally-oldest", day(13))
	add("tally-outside", day(14))
	add("tally-invalid", "not-a-time")

	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	model.now = func() time.Time { return time.Date(2026, 12, 11, 12, 0, 0, 0, time.Local) }
	counts := model.glanceActivityCounts()
	if counts[0] != 1 || counts[12] != 3 || counts[13] != 1 {
		t.Fatalf("activity counts = %v, want oldest 1, yesterday 3, today 1", counts)
	}
	for day, count := range counts {
		if day != 0 && day != 12 && day != 13 && count != 0 {
			t.Fatalf("activity counts[%d] = %d, want 0 in %v", day, count, counts)
		}
	}

	model.width, model.height = 80, 24
	view := xansi.Strip(model.render())
	if !strings.Contains(view, "ACTIVITY") || !strings.Contains(view, "14D +5 · peak 3/day") {
		t.Fatalf("wide Glance does not render the activity tally caption:\n%s", view)
	}
	if !strings.Contains(view, "█") {
		t.Fatalf("wide Glance activity tally has no bars:\n%s", view)
	}

	// Without created_at records the tally collapses to its zero line.
	empty := New(t.Context(), fixtureBackend(), Options{})
	empty.data = empty.backend.(*fakeBackend).data
	empty.loading = false
	empty.width, empty.height = 80, 24
	if view := xansi.Strip(empty.render()); !strings.Contains(view, "nothing new in 14 days") {
		t.Fatalf("zero-window Glance omits the tally empty line:\n%s", view)
	}
}

func TestGlanceBandLabels(t *testing.T) {
	backend := fixtureBackend()
	for i := range backend.data.Snapshot.Documents {
		if backend.data.Snapshot.Documents[i].Kind == document.KindTask {
			backend.data.Snapshot.Documents[i].Fields["status"] = "in_progress"
		}
	}
	backend.data.Readiness.Tasks[0].Ready = false
	backend.data.Readiness.Tasks[0].Status = "in_progress"
	backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents,
		document.Document{Path: "tasks/open.md", Kind: document.KindTask, ID: fixtureChildTaskID,
			Fields: map[string]any{"title": "Open", "status": "unassigned"}},
		document.Document{Path: "tasks/done.md", Kind: document.KindTask, ID: fixtureDoneTaskID,
			Fields: map[string]any{"title": "Done", "status": "done"}},
	)

	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	model.width, model.height = 80, 24

	// Equal shares: every segment carries its centered "33%" label
	// exactly once, stamped (segment background, dark ink) in the
	// single bar row with no terminal ground showing through.
	lines := model.glanceBand(32)
	if len(lines) != 2 {
		t.Fatalf("glanceBand = %d lines, want bar+legend:\n%q", len(lines), lines)
	}
	first := xansi.Strip(lines[0])
	if strings.Count(first, "33%") != 3 {
		t.Fatalf("bar row should carry three 33%% labels:\n%s", first)
	}
	if strings.Count(strings.Join(lines, "\n"), "33%") != 3 {
		t.Fatalf("labels duplicated somewhere in the band:\n%q", lines)
	}
	if !strings.Contains(lines[0], "\x1b[1;7m33%") {
		t.Fatalf("labels should render as reverse-video stamps:\n%q", lines[0])
	}
	if legend := xansi.Strip(lines[1]); !strings.Contains(legend, "OPEN 1") || !strings.Contains(legend, "DONE 1") {
		t.Fatalf("legend missing worded counts:\n%s", legend)
	}

	// Band labels are deterministic: repeated renders are identical.
	if again := model.glanceBand(32); strings.Join(again, "\n") != strings.Join(lines, "\n") {
		t.Fatal("glanceBand render is not deterministic")
	}

	// All done: the single segment reads "100%".
	for i := range backend.data.Snapshot.Documents {
		if backend.data.Snapshot.Documents[i].Kind == document.KindTask {
			backend.data.Snapshot.Documents[i].Fields["status"] = "done"
		}
	}
	model.data = backend.data
	if line := xansi.Strip(model.glanceBand(32)[0]); !strings.Contains(line, "100%") {
		t.Fatalf("all-done bar should read 100%%:\n%s", line)
	}

	// A 1% sliver still fits its label: allocation reserves label
	// width before distributing the rest, so "1%" never overflows
	// into the neighbouring segment.
	many := fixtureBackend()
	for i := 0; i < 99; i++ {
		many.data.Snapshot.Documents = append(many.data.Snapshot.Documents, document.Document{
			Path: "tasks/done/" + string(rune(i/26+65)) + string(rune(i%26+97)) + ".md", Kind: document.KindTask,
			ID:     "done-" + string(rune(i)),
			Fields: map[string]any{"title": "Done", "status": "done"},
		})
	}
	for i := range many.data.Snapshot.Documents {
		if many.data.Snapshot.Documents[i].Kind == document.KindTask && many.data.Snapshot.Documents[i].Fields["status"] == "unassigned" {
			many.data.Snapshot.Documents[i].Fields["status"] = "done"
		}
	}
	many.data.Snapshot.Documents = append(many.data.Snapshot.Documents, document.Document{
		Path: "tasks/lone-open.md", Kind: document.KindTask, ID: "lone-open",
		Fields: map[string]any{"title": "Lone open", "status": "unassigned"},
	})
	sliver := New(t.Context(), many, Options{})
	sliver.data = many.data
	sliver.loading = false
	sliver.width, sliver.height = 80, 24
	line := xansi.Strip(sliver.glanceBand(32)[0])
	openIdx := strings.Index(line, "1%")
	doneIdx := strings.Index(line, "99%")
	if openIdx < 0 || doneIdx < 0 {
		t.Fatalf("sliver bar missing labels:\n%s", line)
	}
	if openIdx > doneIdx {
		t.Fatalf("OPEN label should precede DONE label:\n%s", line)
	}
	if width := xansi.StringWidth(line); width != 32 {
		t.Fatalf("sliver bar width = %d, want exactly 32 (no overflow):\n%s", width, line)
	}
}

func TestGlanceDashboardModel(t *testing.T) {
	backend := fixtureBackend()
	backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents,
		document.Document{Path: "tasks/blocked.md", Kind: document.KindTask, ID: fixtureBlockedTaskID,
			Fields: map[string]any{"title": "Wait for analysis", "status": "blocked",
				"created_at": "2026-12-11T12:00:00Z"}},
		document.Document{Path: "questions/critical.md", Kind: document.KindQuestion, ID: fixtureQuestionID,
			Fields: map[string]any{"question": "Ship without warning?", "priority": "critical", "status": "open"}},
		document.Document{Path: "questions/plain.md", Kind: document.KindQuestion, ID: fixtureQuestion2ID,
			Fields: map[string]any{"question": "Which cache engine?", "priority": "high", "status": "open"}},
	)

	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	model.now = func() time.Time { return time.Date(2026, 12, 11, 12, 0, 0, 0, time.Local) }
	model.width, model.height = 80, 24

	dash := model.glanceDashboard()
	if len(dash.segments) != 4 || dash.labels[0] != "50%" || dash.labels[2] != "50%" || dash.labels[1] != "" {
		t.Fatalf("dashboard segments/labels = %+v / %v, want OPEN 50%%, ACTIVE —, HELD 50%%, DONE —", dash.segments, dash.labels)
	}
	if len(dash.attentionItems) != 2 || dash.attentionItems[0].task == nil || dash.attentionItems[1].question == nil {
		t.Fatalf("attention items = %+v, want blocked task then critical question", dash.attentionItems)
	}
	attention := strings.Join(model.attentionDisplayLines(32, dash), "\n")
	if !strings.Contains(xansi.Strip(attention), "BLOCKED") || !strings.Contains(attention, "[critical]") {
		t.Fatalf("attention panel missing blocked/critical rows:\n%s", attention)
	}
	if joined := strings.Join(dash.questions, "\n"); !strings.Contains(joined, "Which cache engine?") || strings.Contains(joined, "Ship without warning?") {
		t.Fatalf("questions panel should hold only non-critical questions:\n%s", joined)
	}
	if joined := strings.Join(dash.activity, "\n"); !strings.Contains(joined, "14D +1 · peak 1/day") {
		t.Fatalf("activity panel caption missing:\n%s", joined)
	}
	if joined := xansi.Strip(strings.Join(dash.health, "\n")); !strings.Contains(joined, "VALID") || !strings.Contains(joined, "2 questions") {
		t.Fatalf("health panel missing facts:\n%s", joined)
	}

	// Load path caches the dashboard at the current width; resize and
	// background changes invalidate it.
	model, _ = update(t, model, loadedMsg{data: backend.data})
	if model.dashboard == nil || model.dashboardW != 80 {
		t.Fatalf("loadedMsg did not cache dashboard (dashboard=%v width=%d)", model.dashboard != nil, model.dashboardW)
	}
	model, _ = update(t, model, tea.WindowSizeMsg{Width: 120, Height: 30})
	if model.dashboard != nil {
		t.Fatal("WindowSizeMsg did not invalidate the dashboard cache")
	}
	model, _ = update(t, model, loadedMsg{data: backend.data})
	model, _ = update(t, model, tea.BackgroundColorMsg{Color: color.Black})
	if model.dashboard != nil {
		t.Fatal("BackgroundColorMsg did not invalidate the dashboard cache")
	}
	// Lazy rebuild at the new width still renders the band header.
	if view := xansi.Strip(model.render()); !strings.Contains(view, "GLANCE") || !strings.Contains(view, "OVERVIEW") || !strings.Contains(view, "50%") {
		t.Fatalf("render after cache invalidation missing dashboard header:\n%s", view)
	}
}

func TestGlanceDashboardFloorAndRailTrim(t *testing.T) {
	backend := fixtureBackend()
	second := document.Document{Path: "tasks/second.md", Kind: document.KindTask, ID: fixtureChildTaskID,
		Fields: map[string]any{"title": "Second ready task", "status": "unassigned"}}
	backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents,
		second,
		document.Document{Path: "tasks/blocked.md", Kind: document.KindTask, ID: fixtureBlockedTaskID,
			Fields: map[string]any{"title": "Blocked work", "status": "blocked"}},
		document.Document{Path: "questions/plain.md", Kind: document.KindQuestion, ID: fixtureQuestion2ID,
			Fields: map[string]any{"question": "Which cache engine?", "priority": "high", "status": "open"}},
	)
	backend.data.Readiness.Tasks = append(backend.data.Readiness.Tasks, coordination.TaskReadiness{
		ID: fixtureChildTaskID, Path: second.Path, Title: "Second ready task", Status: "unassigned", Ready: true,
	})

	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false

	// Wide rail: the first section follows the card edge directly,
	// with no leading blank separator row.
	model.width, model.height = 80, 24
	view := xansi.Strip(model.render())
	lines := strings.Split(view, "\n")
	for i, line := range lines {
		if strings.Contains(line, "OVERVIEW") {
			if i+1 >= len(lines) || !strings.Contains(lines[i+1], "ATTENTION") {
				t.Fatalf("rail should start with ATTENTION heading, got:\n%s", lines[min(i+1, len(lines)-1)])
			}
			break
		}
	}

	// Floor: ready rows survive, health yields, and the dropped
	// attention + questions rows are counted in the ATTENTION heading.
	model.width, model.height = 60, 12
	view = xansi.Strip(model.render())
	for _, want := range []string{"Ship the preview", "Second ready task", "ATTENTION · +2 more"} {
		if !strings.Contains(view, want) {
			t.Fatalf("floor Glance missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "VALID") {
		t.Fatalf("health strip should yield at the floor when attention exists:\n%s", view)
	}
}

func TestDocketTilesAndFold(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.Local)
	lease := coordination.Lease{TaskID: fixtureTaskID, AcquiredAt: now.Add(-2 * time.Hour), Heartbeat: now.Add(-42 * time.Minute)}
	task := Task{
		Document: document.Document{Path: "tasks/preview.md", Kind: document.KindTask, ID: fixtureTaskID,
			Fields: map[string]any{"title": "Ship the preview", "status": "in_progress",
				"completion_ratio": 0.6, "release_id": "rel-2", "updated_at": now.Add(-6 * time.Minute).Format(time.RFC3339),
				"path_scopes":         []any{"internal/tui/**"},
				"acceptance_criteria": []any{map[string]any{"text": "A", "satisfied": true}, map[string]any{"text": "B", "satisfied": false}}}},
		Status: "in_progress", Lease: &lease,
	}
	model := New(t.Context(), fixtureBackend(), Options{})
	model.now = func() time.Time { return now }
	model.width, model.height = 80, 24
	model.taskID = fixtureTaskID
	scale := 15 * time.Minute

	expanded := model.tileBlockLines(task, 64, 5, scale)
	if len(expanded) != 5 {
		t.Fatalf("expanded tile lines = %d, want 5:\n%q", len(expanded), expanded)
	}
	plain := xansi.Strip(strings.Join(expanded, "\n"))
	for _, want := range []string{"0190a219", "SELF-REPORTED", "claimed", "━━", "PARTIAL 60%", "ACCEPT 1/2", "REL-rel-2", "1 SCOPES", "MOVED 6m"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("expanded tile missing %q:\n%s", want, plain)
		}
	}
	compact := model.tileBlockLines(task, 28, 2, scale)
	if len(compact) != 2 || strings.Contains(xansi.Strip(strings.Join(compact, "\n")), "╭") {
		t.Fatalf("compact tile should be 2 unframed rows:\n%q", compact)
	}
	model.height = 12
	floor := model.tileBlockLines(task, 28, 4, scale)
	if len(floor) != 4 || strings.Contains(xansi.Strip(strings.Join(floor, "\n")), "PARTIAL") {
		t.Fatalf("floor tile should drop the folio row:\n%q", floor)
	}

	// Fold is instant: collapsing hides children immediately with no
	// animation state, and expanding brings them straight back.
	backend := fixtureBackend()
	backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents,
		document.Document{Path: "tasks/child.md", Kind: document.KindTask, ID: fixtureChildTaskID,
			Fields: map[string]any{"title": "Child", "status": "unassigned", "parent_id": fixtureTaskID}},
	)
	foldModel := New(t.Context(), backend, Options{})
	foldModel.width, foldModel.height = 80, 24
	foldModel, _ = update(t, foldModel, loadedMsg{data: backend.data})
	foldModel.page = pageDocket
	foldModel.tasksAll = true
	if _, ok := foldModel.selectedTask(); !ok {
		t.Fatal("no selected parent task")
	}
	// Parent needs children: fixture task is a root; child appended above.
	flatten := func(blocks [][]string) string {
		var lines []string
		for _, block := range blocks {
			lines = append(lines, block...)
		}
		return xansi.Strip(strings.Join(lines, "\n"))
	}
	_, blocks, _ := foldModel.tileBlocks(28)
	if !strings.Contains(flatten(blocks), "Child") {
		t.Fatal("child tile should render before folding")
	}
	foldModel, _ = update(t, foldModel, key(' '))
	if got := foldModel.tileTargets()[fixtureChildTaskID]; got != 0 {
		t.Fatalf("collapsed child target = %v, want 0", got)
	}
	_, blocks, _ = foldModel.tileBlocks(28)
	if strings.Contains(flatten(blocks), "Child") {
		t.Fatalf("collapsed child should not render:\n%q", blocks)
	}
	foldModel, _ = update(t, foldModel, key(' '))
	_, blocks, _ = foldModel.tileBlocks(28)
	if !strings.Contains(flatten(blocks), "Child") {
		t.Fatal("expanded child should render again")
	}
}

func TestGlanceAttentionFocus(t *testing.T) {
	backend := fixtureBackend()
	backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents,
		document.Document{Path: "tasks/blocked.md", Kind: document.KindTask, ID: fixtureBlockedTaskID,
			Fields: map[string]any{"title": "Blocked work", "status": "blocked"}},
		document.Document{Path: "questions/critical.md", Kind: document.KindQuestion, ID: fixtureQuestionID,
			Fields: map[string]any{"question": "Ship without warning?", "priority": "critical", "status": "open",
				"task_id": fixtureTaskID}},
	)
	model := New(t.Context(), backend, Options{})
	model.width, model.height = 80, 24
	model, _ = update(t, model, loadedMsg{data: backend.data})
	tab := tea.KeyPressMsg{Code: tea.KeyTab}
	if view := xansi.Strip(model.render()); !strings.Contains(view, "tab attention") {
		t.Fatalf("footer should advertise tab attention when items exist:\n%s", view)
	}

	// Tab moves focus to ATTENTION; j/k move within it.
	model, _ = update(t, model, tab)
	if !model.focusAttention || model.attentionIndex != 0 {
		t.Fatalf("after tab: focusAttention=%v index=%d, want true/0", model.focusAttention, model.attentionIndex)
	}
	// The focused ATTENTION row is filled; the ready row drops to an
	// underlined (unfocused) selection.
	for _, line := range strings.Split(model.render(), "\n") {
		if strings.Contains(line, "Blocked work") && !strings.Contains(line, "7m") {
			t.Fatalf("focused attention row should be filled:\n%q", line)
		}
		if strings.Contains(line, "Ship the preview") && !strings.Contains(line, "[4m") {
			t.Fatalf("ready row should be underlined while ATTENTION is focused:\n%q", line)
		}
	}
	model, _ = update(t, model, key('j'))
	if model.attentionIndex != 1 {
		t.Fatalf("after j: attentionIndex=%d, want 1 (critical question)", model.attentionIndex)
	}
	// Enter opens the anchored task of the critical question.
	model, _ = update(t, model, key(tea.KeyEnter))
	if model.page != pageTask || model.taskID != fixtureTaskID {
		t.Fatalf("enter on critical question opened page=%v task=%s, want task detail %s", model.page, model.taskID, fixtureTaskID)
	}

	// Back on Glance via 1: focus returns to the ready queue.
	model, _ = update(t, model, key('1'))
	if model.focusAttention {
		t.Fatal("returning to Glance should restore ready focus")
	}
	// Tab again, Enter on the blocked task opens its detail.
	model, _ = update(t, model, tab)
	model, _ = update(t, model, key(tea.KeyEnter))
	if model.page != pageTask || model.taskID != fixtureBlockedTaskID {
		t.Fatalf("enter on blocked task opened page=%v task=%s, want %s", model.page, model.taskID, fixtureBlockedTaskID)
	}

	// With no attention items, Tab is a no-op, focus stays ready, and
	// the footer does not advertise a switch that cannot happen.
	empty := New(t.Context(), fixtureBackend(), Options{})
	empty.width, empty.height = 80, 24
	empty, _ = update(t, empty, loadedMsg{data: fixtureBackend().data})
	if view := xansi.Strip(empty.render()); strings.Contains(view, "tab attention") {
		t.Fatalf("footer advertises tab attention with no attention items:\n%s", view)
	}
	empty, _ = update(t, empty, tab)
	if empty.focusAttention {
		t.Fatal("tab focused ATTENTION with no attention items")
	}
}

func TestDocketTerminalTaskPresentation(t *testing.T) {
	backend := fixtureBackend()
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.Local)
	for i := range backend.data.Snapshot.Documents {
		if backend.data.Snapshot.Documents[i].Kind == document.KindTask {
			backend.data.Snapshot.Documents[i].Fields["status"] = "done"
			backend.data.Snapshot.Documents[i].Fields["updated_at"] = now.Add(-time.Hour).Format(time.RFC3339)
		}
	}
	backend.data.Readiness.Tasks[0].Ready = false
	backend.data.Readiness.Tasks[0].Status = "done"
	backend.data.Readiness.Tasks[0].Reasons = []string{"task status is not unassigned", "task has an active ownership lease"}
	backend.data.Leases = append(backend.data.Leases, coordination.Lease{
		TaskID: fixtureTaskID, AcquiredAt: now.Add(-2 * time.Hour), Heartbeat: now.Add(-30 * time.Minute),
	})

	model := New(t.Context(), backend, Options{})
	model.data = backend.data
	model.loading = false
	model.now = func() time.Time { return now }
	model.width, model.height = 80, 24
	model.selectInitial()

	lines := model.taskSummaryLines(48)
	plain := xansi.Strip(strings.Join(lines, "\n"))
	if strings.Contains(plain, "NOT READY") || strings.Contains(plain, "not unassigned") {
		t.Fatalf("done task inspector should not headline readiness reasons:\n%s", plain)
	}
	first := xansi.Strip(lines[0])
	if !strings.Contains(first, "DONE") || strings.Contains(first, "CLAIMED") {
		t.Fatalf("done stamp row = %q, want plain DONE without CLAIMED", first)
	}
	if !strings.Contains(plain, "CLAIM") || !strings.Contains(plain, "completed") || strings.Contains(plain, "[SELF-REPORTED]") {
		t.Fatalf("done CLAIM should read completed without a live-claim mark:\n%s", plain)
	}
	task, ok := model.selectedTask()
	if !ok {
		t.Fatal("no selected task")
	}
	if got := xansi.Strip(model.tileClaimantLine(task, 48)); !strings.Contains(got, "completed") || strings.Contains(got, "claimed ·") {
		t.Fatalf("tile claimant line = %q, want completed", got)
	}
}

func TestOpenQuestionView(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.Local)
	critical := document.Document{Path: "questions/critical.md", Kind: document.KindQuestion, ID: fixtureQuestionID,
		Fields: map[string]any{"question": "Ship without warning?", "priority": "critical", "status": "open",
			"task_id": fixtureTaskID, "created_at": now.Add(-2 * time.Hour).Format(time.RFC3339),
			"path_scopes": []any{"internal/**"}},
		Body: []byte("Context body here.")}
	high := document.Document{Path: "questions/plain.md", Kind: document.KindQuestion, ID: fixtureQuestion2ID,
		Fields: map[string]any{"question": "Which cache engine?", "priority": "high", "status": "open",
			"created_at": now.Add(-26 * time.Hour).Format(time.RFC3339)}}
	resolved := document.Document{Path: "questions/old.md", Kind: document.KindQuestion, ID: fixtureQuestion3ID,
		Fields: map[string]any{"question": "Old resolved question?", "priority": "critical", "status": "resolved",
			"resolution_decision_id": fixtureDecisionID}}
	backend := fixtureBackend()
	backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents, high, resolved, critical)

	model := New(t.Context(), backend, Options{})
	model.width, model.height = 80, 24
	model.now = func() time.Time { return now }
	model, _ = update(t, model, loadedMsg{data: backend.data})
	if view := xansi.Strip(model.render()); !strings.Contains(view, "Q questions") {
		t.Fatalf("glance footer should advertise Q when questions are open:\n%s", view)
	}

	// Q opens the queue at the critical question; split preview shows it.
	model, _ = update(t, model, key('Q'))
	if model.page != pageQuestions {
		t.Fatalf("Q opened page %v, want questions", model.page)
	}
	view := xansi.Strip(model.render())
	for _, want := range []string{"QUESTIONS", "CRITICAL", "Ship without warning?", "CONTEXT", "Context body here.", "TASK"} {
		if !strings.Contains(view, want) {
			t.Fatalf("questions split missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Old resolved question?") {
		t.Fatalf("resolved question listed in the open queue:\n%s", view)
	}
	assertPreviewGolden(t, "questions_80x24", model.render())

	// j moves to the high question; Enter opens its detail; Enter
	// there explains the missing anchor instead of jumping.
	model, _ = update(t, model, key('j'))
	if doc, _ := model.selectedQuestion(); doc.ID != fixtureQuestion2ID {
		t.Fatalf("after j selected question = %s, want high %s", doc.ID, fixtureQuestion2ID)
	}
	model, _ = update(t, model, key(tea.KeyEnter))
	if model.page != pageQuestion {
		t.Fatalf("enter opened page %v, want question detail", model.page)
	}
	model, _ = update(t, model, key(tea.KeyEnter))
	if model.page != pageQuestion || !strings.Contains(model.message, "no anchored task") {
		t.Fatalf("unanchored detail enter: page=%v message=%q", model.page, model.message)
	}

	// Esc returns to the list; back up to the critical question and
	// jump to its anchored task from the detail.
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyEsc})
	if model.page != pageQuestions {
		t.Fatalf("esc from detail opened %v, want questions list", model.page)
	}
	model, _ = update(t, model, key('k'))
	model, _ = update(t, model, key(tea.KeyEnter))
	model, _ = update(t, model, key(tea.KeyEnter))
	if model.page != pageTask || model.taskID != fixtureTaskID {
		t.Fatalf("anchor jump opened page=%v task=%s, want task %s", model.page, model.taskID, fixtureTaskID)
	}

	// Esc from the list returns to the origin page (here: docket).
	model, _ = update(t, model, key('2'))
	model, _ = update(t, model, key('Q'))
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyEsc})
	if model.page != pageDocket {
		t.Fatalf("esc from questions list opened %v, want return to docket", model.page)
	}

	// A help round-trip must not clobber the questions origin:
	// Q (origin docket) -> ? -> esc (list) -> esc (docket again).
	model, _ = update(t, model, key('Q'))
	model, _ = update(t, model, key('?'))
	if view := xansi.Strip(model.render()); !strings.Contains(view, "Q  Open questions") {
		t.Fatalf("help should document Q:\n%s", view)
	}
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyEsc})
	if model.page != pageQuestions {
		t.Fatalf("esc from help opened %v, want questions list", model.page)
	}
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyEsc})
	if model.page != pageDocket {
		t.Fatalf("esc after help round-trip opened %v, want origin docket", model.page)
	}

	// A question anchored to a missing task explains itself and stays.
	missingBackend := fixtureBackend()
	missingBackend.data.Snapshot.Documents = append(missingBackend.data.Snapshot.Documents,
		document.Document{Path: "questions/missing.md", Kind: document.KindQuestion, ID: fixtureQuestion2ID,
			Fields: map[string]any{"question": "Anchored nowhere?", "priority": "medium", "status": "open",
				"task_id": "missing-task-id"}})
	missing := New(t.Context(), missingBackend, Options{})
	missing.width, missing.height = 80, 24
	missing, _ = update(t, missing, loadedMsg{data: missingBackend.data})
	missing, _ = update(t, missing, key('Q'))
	missing, _ = update(t, missing, key(tea.KeyEnter))
	missing, _ = update(t, missing, key(tea.KeyEnter))
	if missing.page != pageQuestion || !strings.Contains(missing.message, "not found") {
		t.Fatalf("missing anchor: page=%v message=%q, want detail + not found", missing.page, missing.message)
	}

	// Narrow golden: single list at 60x12 with the critical row first.
	narrow := New(t.Context(), backend, Options{})
	narrow.data = backend.data
	narrow.loading = false
	narrow.now = func() time.Time { return now }
	narrow.width, narrow.height = 60, 12
	narrow.page = pageQuestions
	assertPreviewGolden(t, "questions_60x12", narrow.render())

	// Filter toggle: a shows resolved entries after the open ones,
	// titled ALL, with resolved detail stamps.
	toggle := New(t.Context(), backend, Options{})
	toggle.width, toggle.height = 80, 24
	toggle.now = func() time.Time { return now }
	toggle, _ = update(t, toggle, loadedMsg{data: backend.data})
	toggle, _ = update(t, toggle, key('Q'))
	if view := xansi.Strip(toggle.render()); strings.Contains(view, "Old resolved question?") {
		t.Fatalf("resolved question listed before toggle:\n%s", view)
	}
	toggle, _ = update(t, toggle, key('a'))
	if !toggle.questionsAll {
		t.Fatal("a did not enable the all filter")
	}
	view = xansi.Strip(toggle.render())
	for _, want := range []string{"QUESTIONS · ALL", "Old re", "a open-only"} {
		if !strings.Contains(view, want) {
			t.Fatalf("all-filter view missing %q:\n%s", want, view)
		}
	}
	toggle, _ = update(t, toggle, key('j'))
	toggle, _ = update(t, toggle, key('j'))
	if doc, _ := toggle.selectedQuestion(); doc.ID != fixtureQuestion3ID {
		t.Fatalf("after jj selected = %s, want resolved %s", doc.ID, fixtureQuestion3ID)
	}
	toggle, _ = update(t, toggle, key(tea.KeyEnter))
	if view := xansi.Strip(toggle.render()); !strings.Contains(view, "RESOLVED") || !strings.Contains(view, "RESOLVED") {
		t.Fatalf("resolved detail missing RESOLVED stamp:\n%s", view)
	}
	toggle, _ = update(t, toggle, key('a'))
	if !toggle.questionsAll || toggle.page != pageQuestion {
		t.Fatalf("a on detail should be a no-op: all=%v page=%v", toggle.questionsAll, toggle.page)
	}

	// Empty queue renders its teaching empty state.
	emptyModel := New(t.Context(), fixtureBackend(), Options{})
	emptyModel.width, emptyModel.height = 80, 24
	emptyModel, _ = update(t, emptyModel, loadedMsg{data: fixtureBackend().data})
	emptyModel, _ = update(t, emptyModel, key('Q'))
	if view := xansi.Strip(emptyModel.render()); !strings.Contains(view, "No open questions.") {
		t.Fatalf("empty questions view missing empty state:\n%s", view)
	}
}

func TestReleasesRegisterBrowsesPlannedBeforeCut(t *testing.T) {
	backend := fixtureBackend()
	planned := document.Document{
		Path: "releases/first-preview.md", Kind: document.KindRelease, ID: fixtureReleaseID,
		Fields: map[string]any{
			"name": "First preview", "version_tag": "0.2.0", "status": "planned",
			"task_ids": []any{fixtureTaskID}, "question_ids": []any{fixtureQuestionID},
			"created_at": "2026-12-05T00:00:00Z",
		},
	}
	plannedFree := document.Document{
		Path: "releases/empty-milestone.md", Kind: document.KindRelease, ID: fixtureRelease2ID,
		Fields: map[string]any{
			"name": "Empty milestone", "version_tag": "0.3.0", "status": "planned",
			"task_ids": []any{}, "question_ids": []any{},
			"created_at": "2026-12-06T00:00:00Z",
		},
	}
	cut := document.Document{
		Path: "releases/initial-import.md", Kind: document.KindRelease, ID: fixtureRelease3ID,
		Fields: map[string]any{
			"name": "Initial import", "version_tag": "0.1.0", "status": "cut",
			"task_ids": []any{fixtureTaskID}, "question_ids": []any{},
			"cut_at": "2026-12-01T00:00:00Z", "git_commit": "0123456789abcdef0123",
			"git_tag": "v0.1.0", "git_remote_url": "https://example.invalid/dyad.git",
			"created_at": "2026-12-01T00:00:00Z",
		},
	}
	critical := document.Document{
		Path: "questions/ship-without-warning.md", Kind: document.KindQuestion, ID: fixtureQuestionID,
		Fields: map[string]any{
			"question": "Ship without warning?", "priority": "critical", "status": "open",
			"release_id": fixtureReleaseID, "created_at": "2026-12-06T00:00:00Z",
		},
	}
	// Deliberately unordered input: the register sorts planned
	// before cut, newest first within each group.
	backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents, cut, planned, critical, plannedFree)

	model := New(t.Context(), backend, Options{})
	model.width, model.height = 80, 24
	model.now = func() time.Time { return time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC) }
	model, _ = update(t, model, loadedMsg{data: backend.data})

	releases := model.releases()
	if len(releases) != 3 || releases[0].ID != fixtureRelease2ID || releases[1].ID != fixtureReleaseID || releases[2].ID != fixtureRelease3ID {
		t.Fatalf("release order = %+v, want planned newest-first then cut", releases)
	}
	for doc, want := range map[string]string{
		fixtureReleaseID: "BLOCKED", fixtureRelease2ID: "PLANNED", fixtureRelease3ID: "CUT",
	} {
		found := false
		for _, candidate := range releases {
			if candidate.ID == doc {
				label, _ := model.releaseStamp(candidate)
				if label != want {
					t.Fatalf("release %s stamp = %s, want %s", doc, label, want)
				}
				found = true
			}
		}
		if !found {
			t.Fatalf("release %s missing from register", doc)
		}
	}

	// Glance advertises 3 only when releases exist; 3 opens the
	// register and Esc returns to the origin.
	if view := xansi.Strip(model.render()); !strings.Contains(view, "3 releases") {
		t.Fatalf("glance footer does not advertise releases:\n%s", view)
	}
	model, _ = update(t, model, key('3'))
	if model.page != pageReleases {
		t.Fatalf("3 opened page %v, want releases list", model.page)
	}
	view := xansi.Strip(model.render())
	for _, want := range []string{"RELEASES", "0.3.0  Empty mile", "0.2.0  First prev", "BLOCKED"} {
		if !strings.Contains(view, want) {
			t.Fatalf("wide releases view missing %q:\n%s", want, view)
		}
	}
	assertPreviewGolden(t, "releases_80x24", model.render())

	// j moves to the blocked planned release; Enter opens its case
	// file with the work set, blockers, and open question.
	model, _ = update(t, model, key('j'))
	if doc, _ := model.selectedRelease(); doc.ID != fixtureReleaseID {
		t.Fatalf("after j selected release = %s, want planned %s", doc.ID, fixtureReleaseID)
	}
	model, _ = update(t, model, key(tea.KeyEnter))
	if model.page != pageRelease {
		t.Fatalf("enter opened page %v, want release detail", model.page)
	}
	view = xansi.Strip(model.render())
	for _, want := range []string{"BLOCKED", "VERSION", "0.2.0", "TASKS", "Ship the preview", "BLOCKERS", "OPEN QUESTIONS", "Ship without warning?"} {
		if !strings.Contains(view, want) {
			t.Fatalf("blocked release detail missing %q:\n%s", want, view)
		}
	}

	// Esc returns to the list, then to the origin page.
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyEsc})
	if model.page != pageReleases {
		t.Fatalf("esc from detail opened %v, want releases list", model.page)
	}
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyEsc})
	if model.page != pageGlance {
		t.Fatalf("esc from list opened %v, want origin glance", model.page)
	}

	// The origin is remembered from the docket too, and a help
	// round-trip does not clobber it.
	model, _ = update(t, model, key('2'))
	model, _ = update(t, model, key('3'))
	model, _ = update(t, model, key('?'))
	if view := xansi.Strip(model.render()); !strings.Contains(view, "3  Release records (read-only)") {
		t.Fatalf("help should document 3:\n%s", view)
	}
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyEsc})
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyEsc})
	if model.page != pageDocket {
		t.Fatalf("esc after help round-trip opened %v, want origin docket", model.page)
	}

	// The cut release's detail carries its passive cut record.
	model, _ = update(t, model, key('3'))
	model, _ = update(t, model, key('j'))
	model, _ = update(t, model, key('j'))
	model, _ = update(t, model, key(tea.KeyEnter))
	view = xansi.Strip(model.render())
	for _, want := range []string{"CUT", "2026-12-01", "COMMIT", "01234567", "TAG", "v0.1.0", "REMOTE"} {
		if !strings.Contains(view, want) {
			t.Fatalf("cut release detail missing %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "BLOCKERS") {
		t.Fatalf("cut release detail lists blockers:\n%s", view)
	}

	// Narrow golden: single register list at 60x12.
	narrow := New(t.Context(), backend, Options{})
	narrow.data = backend.data
	narrow.loading = false
	narrow.now = func() time.Time { return time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC) }
	narrow.width, narrow.height = 60, 12
	narrow.page = pageReleases
	assertPreviewGolden(t, "releases_60x12", narrow.render())

	// Empty register renders its empty state.
	emptyModel := New(t.Context(), fixtureBackend(), Options{})
	emptyModel.width, emptyModel.height = 80, 24
	emptyModel, _ = update(t, emptyModel, loadedMsg{data: fixtureBackend().data})
	emptyModel, _ = update(t, emptyModel, key('3'))
	if view := xansi.Strip(emptyModel.render()); !strings.Contains(view, "No release documents found") {
		t.Fatalf("empty releases view missing empty state:\n%s", view)
	}
}

func TestGlanceAttentionSurfacesBlockedRelease(t *testing.T) {
	backend := fixtureBackend()
	blocked := document.Document{
		Path: "releases/first-preview.md", Kind: document.KindRelease, ID: fixtureReleaseID,
		Fields: map[string]any{
			"name": "First preview", "version_tag": "0.2.0", "status": "planned",
			"task_ids": []any{fixtureTaskID}, "question_ids": []any{},
			"created_at": "2026-12-05T00:00:00Z",
		},
	}
	clean := document.Document{
		Path: "releases/empty-milestone.md", Kind: document.KindRelease, ID: fixtureRelease2ID,
		Fields: map[string]any{
			"name": "Empty milestone", "version_tag": "0.3.0", "status": "planned",
			"task_ids": []any{}, "question_ids": []any{},
			"created_at": "2026-12-06T00:00:00Z",
		},
	}
	cut := document.Document{
		Path: "releases/initial-import.md", Kind: document.KindRelease, ID: fixtureRelease3ID,
		Fields: map[string]any{
			"name": "Initial import", "version_tag": "0.1.0", "status": "cut",
			"task_ids": []any{fixtureTaskID}, "question_ids": []any{},
			"cut_at": "2026-12-01T00:00:00Z", "created_at": "2026-12-01T00:00:00Z",
		},
	}
	backend.data.Snapshot.Documents = append(backend.data.Snapshot.Documents, blocked, clean, cut)

	model := New(t.Context(), backend, Options{})
	model.width, model.height = 80, 24
	model, _ = update(t, model, loadedMsg{data: backend.data})
	if model.page != pageGlance {
		t.Fatalf("loaded page = %v, want glance", model.page)
	}

	// Seed a stale register origin (opened from the docket earlier):
	// the attention jump below must reset it to Glance.
	model, _ = update(t, model, key('2'))
	model, _ = update(t, model, key('3'))
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyEsc})
	if model.page != pageDocket || model.releasesReturn != pageDocket {
		t.Fatalf("stale origin setup: page=%v return=%v, want docket/docket", model.page, model.releasesReturn)
	}
	model, _ = update(t, model, key('1'))

	// Only the blocked planned release earns an ATTENTION row.
	dash := model.glanceDashboard()
	releaseRows := 0
	for _, item := range dash.attentionItems {
		if item.release != nil {
			releaseRows++
			if item.release.ID != fixtureReleaseID {
				t.Fatalf("attention release = %s, want blocked %s", item.release.ID, fixtureReleaseID)
			}
		}
	}
	if releaseRows != 1 {
		t.Fatalf("attention release rows = %d, want exactly the blocked planned release", releaseRows)
	}
	view := xansi.Strip(model.render())
	for _, want := range []string{"ATTENTION", "BLOCKED", "0.2.0", "First pre", "tab attention"} {
		if !strings.Contains(view, want) {
			t.Fatalf("glance missing blocked-release attention %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Empty milestone") {
		t.Fatalf("clean planned release surfaced on glance:\n%s", view)
	}

	// Tab focuses ATTENTION (landing on the release, the only row);
	// Enter opens its case file.
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyTab})
	if !model.focusAttention {
		t.Fatal("tab did not focus attention")
	}
	model, _ = update(t, model, key(tea.KeyEnter))
	if model.page != pageRelease || model.releaseID != fixtureReleaseID {
		t.Fatalf("attention enter opened page=%v release=%s, want release detail %s", model.page, model.releaseID, fixtureReleaseID)
	}
	if model.focusAttention {
		t.Fatal("opening the release detail left attention focused")
	}
	if view := xansi.Strip(model.render()); !strings.Contains(view, "BLOCKERS") {
		t.Fatalf("release detail from attention missing blockers:\n%s", view)
	}

	// Esc returns detail -> list -> the Glance origin, not the
	// stale docket origin seeded above.
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyEsc})
	if model.page != pageReleases {
		t.Fatalf("esc from attention-opened detail opened %v, want releases list", model.page)
	}
	model, _ = update(t, model, tea.KeyPressMsg{Code: tea.KeyEsc})
	if model.page != pageGlance {
		t.Fatalf("esc from list opened %v, want glance origin (stale docket must not win)", model.page)
	}
}

func TestTaskDetailShowsArtifactRefs(t *testing.T) {
	backend := fixtureBackend()
	for i := range backend.data.Snapshot.Documents {
		if backend.data.Snapshot.Documents[i].Kind == document.KindTask {
			backend.data.Snapshot.Documents[i].Fields["artifact_refs"] = []any{
				map[string]any{
					"path": ".dyad/artifacts/timeout-flow.png", "visibility": "durable",
					"caption": "Timeout flow", "media_type": "image/png",
				},
				map[string]any{
					"path": ".dyad/local/run.log", "visibility": "local",
				},
			}
		}
	}

	model := New(t.Context(), backend, Options{})
	model.width, model.height = 80, 24
	model, _ = update(t, model, loadedMsg{data: backend.data})

	// The docket tile folio counts the refs at the normal 80-column
	// width (the token outranks REL/SCOPES, which yield instead);
	// the case file lists each path with its visibility word and
	// caption.
	model, _ = update(t, model, key('2'))
	if view := xansi.Strip(model.render()); !strings.Contains(view, "2 ARTIFACTS") {
		t.Fatalf("docket folio missing artifact count:\n%s", view)
	}
	model, _ = update(t, model, key(tea.KeyEnter))
	if model.page != pageTask {
		t.Fatalf("enter opened page %v, want task detail", model.page)
	}
	view := xansi.Strip(model.render())
	for _, want := range []string{"ARTIFACTS", ".dyad/artifacts/timeout-flow.png", "DURABLE", "Timeout flow", ".dyad/local/run.log", "LOCAL"} {
		if !strings.Contains(view, want) {
			t.Fatalf("task detail missing artifact %q:\n%s", want, view)
		}
	}

	// A task without refs shows no artifacts section, and the
	// parser tolerates missing or malformed frontmatter.
	plain := New(t.Context(), fixtureBackend(), Options{})
	plain.width, plain.height = 80, 24
	plain.data = fixtureBackend().data
	plain.loading = false
	plain.page = pageTask
	plain.selectInitial()
	if view := xansi.Strip(plain.render()); strings.Contains(view, "ARTIFACTS") {
		t.Fatalf("task without refs lists an artifacts section:\n%s", view)
	}
	if refs := artifactRefs(map[string]any{"artifact_refs": "not-a-list"}); refs != nil {
		t.Fatalf("malformed artifact_refs parsed as %+v, want nil", refs)
	}
	if refs := artifactRefs(map[string]any{}); refs != nil {
		t.Fatalf("missing artifact_refs parsed as %+v, want nil", refs)
	}
}
