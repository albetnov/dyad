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
