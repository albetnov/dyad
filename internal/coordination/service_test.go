package coordination_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/coordination"
	coordsqlite "github.com/albetnov/dyad/internal/coordination/sqlite"
	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/workspace"
)

type serviceGit struct{ root string }

func (g serviceGit) TopLevel(context.Context, string) (string, error)      { return g.root, nil }
func (serviceGit) IsIgnored(context.Context, string, string) (bool, error) { return false, nil }

type failFirstCommit struct {
	coordination.Repository
	failed bool
}

func (r *failFirstCommit) CommitOperation(ctx context.Context, id string) error {
	if !r.failed {
		r.failed = true
		return errors.New("simulated process interruption after file replacement")
	}
	return r.Repository.CommitOperation(ctx, id)
}

func TestClaimEditAcceptRevisionAndGuardedCompletion(t *testing.T) {
	ctx := context.Background()
	root, ws, taskID := coordinationWorkspace(t)
	store := coordinationStore(t)
	defer store.Close()
	service := coordination.NewService(ws, store)

	lease, err := service.Claim(ctx, root, taskID, "worktree-1", "session-1", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := workspace.ReadTaskFile(ctx, root, ".dyad/tasks/task.md")
	if err != nil {
		t.Fatal(err)
	}
	doc, diagnostics := document.ParseMarkdown(".dyad/tasks/task.md", raw)
	if doc.Fields["status"] != "in_progress" || documentHasErrors(diagnostics) {
		t.Fatalf("claim did not update a valid task document: %#v %#v", doc.Fields, diagnostics)
	}
	if _, err := service.Transition(ctx, root, taskID, lease.LeaseID, "done"); !errors.Is(err, coordination.ErrNotReady) {
		t.Fatalf("completion with unmet criteria error = %v", err)
	}

	path := filepath.Join(root, ".dyad", "tasks", "task.md")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	updated := bytes.Replace(content, []byte("satisfied: false"), []byte("satisfied: true"), 1)
	if bytes.Equal(updated, content) {
		t.Fatal("task fixture did not contain an unsatisfied criterion")
	}
	if err := os.WriteFile(path, updated, 0o644); err != nil {
		t.Fatal(err)
	}
	snapshot, err := ws.Read(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.Report.Valid {
		t.Fatalf("edited workspace invalid: %#v", snapshot.Report.Diagnostics)
	}
	var currentDigest string
	for _, file := range snapshot.Files {
		if file.Path == ".dyad/tasks/task.md" {
			currentDigest = file.Digest
		}
	}
	if _, err := service.Transition(ctx, root, taskID, lease.LeaseID, "done"); !errors.Is(err, coordination.ErrConflict) {
		t.Fatalf("external task edit should cause a revision conflict, got %v", err)
	}
	lease, err = service.AcceptRevision(ctx, root, taskID, lease.LeaseID, currentDigest, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if lease.TaskDigest != currentDigest {
		t.Fatalf("lease digest=%s, want current %s", lease.TaskDigest, currentDigest)
	}
	if _, err := service.Transition(ctx, root, taskID, lease.LeaseID, "done"); err != nil {
		t.Fatalf("guarded completion failed after accepting revision: %v", err)
	}
	if _, ok, err := store.Lease(ctx, taskID); err != nil || ok {
		t.Fatalf("done transition should release lease: ok=%t err=%v", ok, err)
	}
	snapshot, err = ws.Read(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	var completedDigest string
	for _, file := range snapshot.Files {
		if file.Path == ".dyad/tasks/task.md" {
			completedDigest = file.Digest
		}
	}
	if _, err := service.Reopen(ctx, root, taskID, "stale-digest"); !errors.Is(err, coordination.ErrConflict) {
		t.Fatalf("reopen with stale digest error = %v, want conflict", err)
	}
	if _, err := service.Reopen(ctx, root, taskID, completedDigest); err != nil {
		t.Fatalf("guarded reopen failed: %v", err)
	}
	snapshot, err = ws.Read(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	var reopenedStatus any
	for _, doc := range snapshot.Documents {
		if doc.ID == taskID {
			reopenedStatus = doc.Fields["status"]
		}
	}
	if !snapshot.Report.Valid || reopenedStatus != "unassigned" {
		t.Fatalf("reopened task is invalid or not unassigned: status=%v report=%+v", reopenedStatus, snapshot.Report)
	}
}

func TestClaimJournalRecoversAfterFileWriteBeforeCommit(t *testing.T) {
	ctx := context.Background()
	root, ws, taskID := coordinationWorkspace(t)
	store := coordinationStore(t)
	defer store.Close()
	crashing := &failFirstCommit{Repository: store}
	service := coordination.NewService(ws, crashing)
	if _, err := service.Claim(ctx, root, taskID, "worktree-1", "session-1", time.Minute); !errors.Is(err, coordination.ErrUnavailable) {
		t.Fatalf("claim should surface uncertain journal result, got %v", err)
	}
	if _, ok, err := store.Lease(ctx, taskID); err != nil || ok {
		t.Fatalf("lease should await journal reconciliation: ok=%t err=%v", ok, err)
	}
	result, err := service.Readiness(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Tasks) != 1 || result.Tasks[0].Ready || !result.Tasks[0].Claimed {
		t.Fatalf("journal recovery did not finalize the claimed task: %+v", result.Tasks)
	}
	if result.Tasks[0].Status != "in_progress" || result.Tasks[0].TaskDigest == "" {
		t.Fatalf("recovered source task = %+v", result.Tasks[0])
	}
}

func coordinationWorkspace(t *testing.T) (string, *workspace.Service, string) {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	git := serviceGit{root: root}
	ws := workspace.NewService(git)
	if _, err := ws.Init(ctx, root, false); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".dyad", "tasks"), 0o755); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "document", "testdata", "valid-task.md"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".dyad", "tasks", "task.md")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	snapshot, err := ws.Read(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.Report.Valid {
		t.Fatalf("test workspace is invalid: %#v", snapshot.Report.Diagnostics)
	}
	if len(snapshot.Documents) == 0 {
		t.Fatal("test workspace has no task")
	}
	for _, doc := range snapshot.Documents {
		if doc.Kind == document.KindTask {
			return root, ws, doc.ID
		}
	}
	t.Fatal("test workspace has no task document")
	return "", nil, ""
}

func coordinationStore(t *testing.T) *coordsqlite.Store {
	t.Helper()
	store, err := coordsqlite.Create(context.Background(), filepath.Join(t.TempDir(), "coordinator.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func documentHasErrors(diagnostics []document.Diagnostic) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity == document.SeverityError {
			return true
		}
	}
	return false
}

func flipCriteriaSatisfied(t *testing.T, root string) {
	t.Helper()
	path := filepath.Join(root, ".dyad", "tasks", "task.md")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	updated := bytes.Replace(content, []byte("satisfied: false"), []byte("satisfied: true"), 1)
	if bytes.Equal(updated, content) {
		t.Fatal("task fixture did not contain an unsatisfied criterion")
	}
	if err := os.WriteFile(path, updated, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTransitionAcceptRevisionRebindsAfterCriteriaFlip(t *testing.T) {
	ctx := context.Background()
	root, ws, taskID := coordinationWorkspace(t)
	store := coordinationStore(t)
	defer store.Close()
	service := coordination.NewService(ws, store)

	lease, err := service.Claim(ctx, root, taskID, "worktree-1", "session-1", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	flipCriteriaSatisfied(t, root)

	if _, err := service.Transition(ctx, root, taskID, lease.LeaseID, "done"); !errors.Is(err, coordination.ErrConflict) {
		t.Fatalf("strict completion after edit error = %v, want conflict", err)
	} else if !strings.Contains(err.Error(), "task revision changed since claim") {
		t.Fatalf("conflict should name the revision change, got %v", err)
	}
	if _, err := service.Transition(ctx, root, taskID, lease.LeaseID, "done", coordination.WithAcceptRevision()); err != nil {
		t.Fatalf("completion with accept-revision failed: %v", err)
	}
	if _, ok, err := store.Lease(ctx, taskID); err != nil || ok {
		t.Fatalf("done transition should release lease: ok=%t err=%v", ok, err)
	}
}

func TestHeartbeatAcceptRevisionRebinds(t *testing.T) {
	ctx := context.Background()
	root, ws, taskID := coordinationWorkspace(t)
	store := coordinationStore(t)
	defer store.Close()
	service := coordination.NewService(ws, store)

	lease, err := service.Claim(ctx, root, taskID, "worktree-1", "session-1", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	flipCriteriaSatisfied(t, root)

	if _, err := service.Heartbeat(ctx, root, taskID, lease.LeaseID, time.Minute); !errors.Is(err, coordination.ErrConflict) {
		t.Fatalf("strict heartbeat after edit error = %v, want conflict", err)
	}
	rebound, err := service.Heartbeat(ctx, root, taskID, lease.LeaseID, time.Minute, coordination.WithAcceptRevision())
	if err != nil {
		t.Fatalf("heartbeat with accept-revision failed: %v", err)
	}
	stored, ok, err := store.Lease(ctx, taskID)
	if err != nil || !ok || stored.TaskDigest != rebound.TaskDigest || rebound.TaskDigest == lease.TaskDigest {
		t.Fatalf("rebound lease digest=%s stored=%+v ok=%t err=%v", rebound.TaskDigest, stored, ok, err)
	}
}

func TestRecoverSameWorktreeReclaimsLiveLease(t *testing.T) {
	ctx := context.Background()
	root, ws, taskID := coordinationWorkspace(t)
	store := coordinationStore(t)
	defer store.Close()
	service := coordination.NewService(ws, store)

	if _, err := service.Claim(ctx, root, taskID, "worktree-1", "session-1", time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := service.Recover(ctx, root, taskID, true, coordination.WithCallerWorktree("worktree-2")); !errors.Is(err, coordination.ErrConflict) {
		t.Fatalf("foreign recover of live lease error = %v, want conflict", err)
	}
	if err := service.Recover(ctx, root, taskID, true, coordination.WithCallerWorktree("worktree-1")); err != nil {
		t.Fatalf("same-worktree reclaim of live lease failed: %v", err)
	}
	if _, ok, err := store.Lease(ctx, taskID); err != nil || ok {
		t.Fatalf("self-reclaim should release lease: ok=%t err=%v", ok, err)
	}
}
