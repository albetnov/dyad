package main

import (
	"context"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/app"
	"github.com/albetnov/dyad/internal/coordination"
	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/index"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/egoist/mygo/ui"
)

type fakeBackend struct {
	mu        sync.Mutex
	data      app.Data
	acted     []string
	actedCh   chan string
	searched  string
	bootstrap bool
}

func (f *fakeBackend) actedList() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.acted...)
}

func (f *fakeBackend) searchedQuery() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.searched
}

func (f *fakeBackend) Load(context.Context) (app.Data, error) { return f.data, nil }
func (f *fakeBackend) InitWorkspace(context.Context) error    { return nil }
func (f *fakeBackend) Search(_ context.Context, query string) (index.SearchResult, error) {
	f.mu.Lock()
	f.searched = query
	f.mu.Unlock()
	return index.SearchResult{
		Query: query,
		Results: []index.Hit{
			{Kind: "task", ID: "task-alpha", Title: "Alpha task", Path: ".dyad/tasks/alpha.md"},
		},
	}, nil
}
func (f *fakeBackend) Act(_ context.Context, action app.Action, taskID string) error {
	entry := string(action) + ":" + taskID
	f.mu.Lock()
	f.acted = append(f.acted, entry)
	ch := f.actedCh
	f.mu.Unlock()
	if ch != nil {
		ch <- entry
	}
	return nil
}
func (f *fakeBackend) BootstrapCoordinator(context.Context) error {
	f.mu.Lock()
	f.bootstrap = true
	f.mu.Unlock()
	return nil
}
func (f *fakeBackend) RecoverCoordinator(context.Context) error { return nil }

const (
	alphaID = "0190a219-7c00-7000-8000-0000000000a1"
	staleID = "0190a219-7c00-7000-8000-0000000000b2"
	gammaID = "0190a219-7c00-7000-8000-0000000000c3"
	questID = "0190a219-7c00-7000-8000-0000000000d4"
	decID   = "0190a219-7c00-7000-8000-0000000000e5"
)

func taskDoc(id, title, status string) document.Document {
	return document.Document{
		ID: id, Kind: document.KindTask, Path: ".dyad/tasks/" + id + ".md",
		Fields: map[string]any{"title": title, "status": status},
		Body:   []byte("Body of " + title + ".\n"),
	}
}

func sampleData() app.Data {
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	docs := []document.Document{
		taskDoc(alphaID, "Alpha task", "unassigned"),
		taskDoc(staleID, "Stale task", "in_progress"),
		taskDoc(gammaID, "Gamma task", "in_progress"),
		{ID: questID, Kind: document.KindQuestion, Path: ".dyad/questions/q1.md",
			Fields: map[string]any{"question": "Ship the thing?", "priority": "critical", "status": "open"},
			Body:   []byte("Question body.\n")},
		{ID: decID, Kind: document.KindDecision, Path: ".dyad/decisions/d1.md",
			Fields: map[string]any{"title": "Use triage inbox", "status": "accepted"},
			Body:   []byte("Decision body.\n")},
	}
	files := make([]workspace.SourceFile, 0, len(docs))
	for _, doc := range docs {
		files = append(files, workspace.SourceFile{Path: doc.Path, Digest: "digest-" + doc.ID, Document: doc})
	}
	return app.Data{
		Snapshot: workspace.Snapshot{
			Report:    workspace.Report{Valid: true, WorkspaceID: "ws-test"},
			Documents: docs,
			Files:     files,
		},
		Readiness: &coordination.Readiness{Valid: true, Tasks: []coordination.TaskReadiness{
			{ID: alphaID, Ready: true},
			{ID: staleID, Claimed: true, ClaimStale: true},
			{ID: gammaID, Claimed: true},
		}},
		Index: &index.State{Generation: 42, Documents: 5},
		Leases: []coordination.Lease{
			{TaskID: staleID, LeaseID: "lease-stale", ExpiresAt: now.Add(-time.Hour), TaskDigest: "digest-" + staleID},
			{TaskID: gammaID, LeaseID: "lease-gamma", ExpiresAt: now.Add(20 * time.Minute), TaskDigest: "digest-" + gammaID},
		},
	}
}

func newTestModel(f *fakeBackend) *model {
	m := newModel(func(string) backendIface { return f }, ".", "test-session")
	m.now = func() time.Time { return time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC) }
	return m
}

func TestInboxRankingAndStamps(t *testing.T) {
	f := &fakeBackend{data: sampleData()}
	m := newTestModel(f)
	items := m.inboxItems(f.data)
	wantKeys := []string{"task:" + staleID, "question:" + questID, "task:" + alphaID, "task:" + gammaID}
	if len(items) != len(wantKeys) {
		t.Fatalf("inbox items = %d, want %d: %+v", len(items), len(wantKeys), items)
	}
	for i, key := range wantKeys {
		if items[i].Key != key {
			t.Errorf("item %d key = %s, want %s (stamp %s)", i, items[i].Key, key, items[i].Stamp)
		}
	}
	if items[0].Stamp != "STALE" || items[0].Primary != app.ActionRecoverTask {
		t.Errorf("stale row = stamp %q primary %q, want STALE/recover", items[0].Stamp, items[0].Primary)
	}
	if items[2].Stamp != "READY" || items[2].Primary != app.ActionClaim || items[2].PrimaryLabel != "Claim" {
		t.Errorf("ready row = stamp %q primary %q label %q", items[2].Stamp, items[2].Primary, items[2].PrimaryLabel)
	}
	if items[3].Stamp != "ACTIVE" || items[3].Primary != app.ActionHeartbeat {
		t.Errorf("active row = stamp %q primary %q, want ACTIVE/heartbeat", items[3].Stamp, items[3].Primary)
	}
	// HELD rows get an honest navigation label, not Heartbeat.
	blocked := stampForTask(app.Task{
		Document: taskDoc("task-blocked", "Blocked thing", "blocked"),
		Status:   "blocked",
		Lease:    &coordination.Lease{TaskID: "task-blocked", ExpiresAt: time.Date(2026, 12, 11, 16, 0, 0, 0, time.UTC)},
	}, time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC), false)
	if strings.Contains(blocked.Why, "coordinator unavailable") {
		t.Errorf("blocked why %q must not claim coordinator unavailable when healthy", blocked.Why)
	}
	if blocked.Stamp != "HELD" || blocked.Primary != "" || blocked.PrimaryLabel != "Unblock…" {
		t.Errorf("blocked row = stamp %q primary %q label %q, want HELD/(none)/Unblock…", blocked.Stamp, blocked.Primary, blocked.PrimaryLabel)
	}
	if q := items[1]; q.Kind != "question" || q.PrimaryLabel != "Read" {
		t.Errorf("question row = kind %q label %q, want question/Read", q.Kind, q.PrimaryLabel)
	}
	if !strings.Contains(items[0].Why, "self-reported") {
		t.Errorf("stale why lacks self-reported marking: %q", items[0].Why)
	}
}

func TestFilteredViews(t *testing.T) {
	f := &fakeBackend{data: sampleData()}
	m := newTestModel(f)
	data := f.data
	if got := m.itemsForView(data, viewReady, false); len(got) != 1 || got[0].ID != alphaID {
		t.Errorf("ready view = %+v", got)
	}
	if got := m.itemsForView(data, viewFlight, false); len(got) != 2 {
		t.Errorf("flight view = %d items, want 2", len(got))
	}
	if got := m.itemsForView(data, viewDecisions, false); len(got) != 1 || got[0].Title != "Use triage inbox" {
		t.Errorf("decisions view = %+v", got)
	}
	counts := deriveCounts(data, m)
	if counts.Inbox != 4 || counts.Ready != 1 || counts.Flight != 2 || counts.Questions != 1 {
		t.Errorf("counts = %+v", counts)
	}
}

func waitForAction(t *testing.T, tt *ui.Tester, f *fakeBackend, want string) {
	t.Helper()
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	for {
		select {
		case got := <-f.actedCh:
			if got != want {
				continue
			}
			tt.Advance(50 * time.Millisecond)
			return
		case <-timer.C:
			t.Fatalf("acted = %v, want %s", f.actedList(), want)
		}
	}
}

func waitForText(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if tt.HasText(text) {
			return
		}
		tt.Advance(50 * time.Millisecond)
	}
	t.Fatalf("text %q never appeared; texts=%q", text, tt.Texts())
}

func TestViewFlow(t *testing.T) {
	f := &fakeBackend{data: sampleData(), actedCh: make(chan string, 4)}
	m := newTestModel(f)
	tt := ui.NewTester(m.view, 1220, 800)

	waitForText(t, tt, "Alpha task")
	waitForText(t, tt, "INDEX FRESH")

	// Claim the ready task straight from its row (no confirmation needed).
	if err := tt.Click("Claim"); err != nil {
		t.Fatalf("click Claim: %v", err)
	}
	waitForAction(t, tt, f, "claim:"+alphaID)
	if got := f.actedList(); len(got) == 0 || got[0] != "claim:"+alphaID {
		t.Fatalf("acted = %v, want claim of alpha", got)
	}
	waitForText(t, tt, "Claim done")

	// Open the in-flight task: detail shows its body and guarded actions.
	if err := tt.Click("Gamma task"); err != nil {
		t.Fatalf("click Gamma task: %v", err)
	}
	waitForText(t, tt, "Body of Gamma task")
	if err := tt.Click("Complete"); err != nil {
		t.Fatalf("click Complete: %v", err)
	}
	waitForText(t, tt, "Complete task?")
	if err := tt.Click("Confirm"); err != nil {
		t.Fatalf("click Confirm: %v", err)
	}
	waitForAction(t, tt, f, "complete:"+gammaID)
	waitForText(t, tt, "Complete done")
	found := false
	for _, acted := range f.actedList() {
		if acted == "complete:"+gammaID {
			found = true
		}
	}
	if !found {
		t.Fatalf("acted = %v, want complete of gamma after confirmation", f.actedList())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}

func TestSearchFlow(t *testing.T) {
	f := &fakeBackend{data: sampleData()}
	m := newTestModel(f)
	tt := ui.NewTester(m.view, 1220, 800)
	waitForText(t, tt, "Alpha task")

	if err := tt.Click("Search"); err != nil {
		t.Fatalf("click rail Search: %v", err)
	}
	tt.Advance(50 * time.Millisecond)
	if err := tt.Focus("Search tasks, decisions, questions…"); err != nil {
		t.Fatalf("focus search input: %v (texts=%q)", err, tt.Texts())
	}
	tt.Type("alpha")
	if err := tt.Click("Search workspace"); err != nil {
		t.Fatalf("click Search button: %v", err)
	}
	waitForText(t, tt, "Alpha task")
	if got := f.searchedQuery(); got != "alpha" {
		t.Errorf("searched %q, want alpha", got)
	}
}

type recordingFactory struct {
	mu    sync.Mutex
	paths []string
	fake  *fakeBackend
}

func (r *recordingFactory) make(path string) backendIface {
	r.mu.Lock()
	r.paths = append(r.paths, path)
	r.mu.Unlock()
	return r.fake
}

func (r *recordingFactory) called() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.paths...)
}

func TestBrowseFlow(t *testing.T) {
	f := &fakeBackend{data: sampleData()}
	rec := &recordingFactory{fake: f}
	m := newModel(rec.make, ".", "test-session")
	m.now = func() time.Time { return time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC) }
	m.pickDir = func(current string) (string, bool) { return "/tmp/other-ws", true }
	tt := ui.NewTester(m.view, 1220, 800)
	waitForText(t, tt, "Alpha task")

	if err := tt.Click("Browse…"); err != nil {
		t.Fatalf("click Browse: %v", err)
	}
	// browse() runs the picker on a real goroutine and posts the result
	// back; virtual Advance alone does not wait for it under load (the
	// -race/-count=2 flake). Poll on wall-clock deadline, advancing virtual
	// frames so posted callbacks drain.
	deadline := time.Now().Add(30 * time.Second)
	for {
		paths := rec.called()
		if len(paths) >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("factory paths = %v, want second call /tmp/other-ws (timed out)", paths)
		}
		tt.Advance(50 * time.Millisecond)
		runtime.Gosched()
		time.Sleep(2 * time.Millisecond)
	}
	paths := rec.called()
	if len(paths) < 2 || paths[1] != "/tmp/other-ws" {
		t.Fatalf("factory paths = %v, want second call /tmp/other-ws", paths)
	}
}

func TestBrowseCancelLeavesWorkspace(t *testing.T) {
	f := &fakeBackend{data: sampleData()}
	rec := &recordingFactory{fake: f}
	m := newModel(rec.make, ".", "test-session")
	m.now = func() time.Time { return time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC) }
	m.pickDir = func(current string) (string, bool) { return "", false }
	tt := ui.NewTester(m.view, 1220, 800)
	waitForText(t, tt, "Alpha task")

	if err := tt.Click("Browse…"); err != nil {
		t.Fatalf("click Browse: %v", err)
	}
	// Give the picker goroutine wall-clock time to run and post back, so the
	// absence assertion below is meaningful (not merely "not yet run").
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Advance(50 * time.Millisecond)
		runtime.Gosched()
		if paths := rec.called(); len(paths) != 1 {
			t.Fatalf("factory paths = %v, want only the initial load", paths)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// The subtitle sits below the heading (left-aligned under it) on its own
// line, so multi-word headings like "In flight" never wrap beside it.
func TestStreamHeadingStackedSubtitle(t *testing.T) {
	f := &fakeBackend{data: sampleData()}
	m := newTestModel(f)
	tt := ui.NewTester(m.view, 760, 600)
	waitForText(t, tt, "Alpha task")

	if err := tt.Click("In flight"); err != nil {
		t.Fatalf("click In flight rail: %v", err)
	}
	tt.Advance(50 * time.Millisecond)
	rect, ok := tt.Find("Leased work · self-reported owners")
	if !ok {
		t.Fatalf("subtitle not found; texts=%q", tt.Texts())
	}
	if rect.H > 24 {
		t.Errorf("subtitle rect height %v > 24: subtitle wrapped at 760px", rect.H)
	}
	// Below the heading means left-aligned under it at the main column's
	// left edge (rail 232 + padding 24 ≈ 256), not pushed beside the
	// heading into its column (x >= 460 in the old inline layout).
	if rect.X > 300 {
		t.Errorf("subtitle x=%v > 300: subtitle is beside the heading, not below it", rect.X)
	}
}
