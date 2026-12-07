package previewcli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/albetnov/dyad/internal/previewtui"
	"github.com/albetnov/dyad/internal/workspace"
)

func TestPreviewTUISingleAgentWorkflow(t *testing.T) {
	root := initGitRepo(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(t.TempDir(), "state"))
	backend := previewTUIBackend{git: gitCLI{}, start: root, session: "tui-session"}

	if err := backend.InitWorkspace(t.Context()); err != nil {
		t.Fatalf("initialize workspace: %v", err)
	}
	data, err := backend.Load(t.Context())
	if err != nil || !data.Snapshot.Report.Valid {
		t.Fatalf("initial workspace view: valid=%v err=%v diagnostics=%v", data.Snapshot.Report.Valid, err, data.Snapshot.Report.Diagnostics)
	}
	initialDigests := make(map[string]string, len(data.Snapshot.Files))
	for _, file := range data.Snapshot.Files {
		initialDigests[file.Path] = file.Digest
	}
	refreshed, err := backend.Load(t.Context())
	if err != nil {
		t.Fatalf("read workspace again: %v", err)
	}
	for _, file := range refreshed.Snapshot.Files {
		if initialDigests[file.Path] != file.Digest {
			t.Fatalf("workspace read changed source %s", file.Path)
		}
	}
	if data.CoordinatorErr == nil || data.CoordinatorErr.Code != "coordination_unavailable" {
		t.Fatalf("first-use coordination did not fail closed: %+v", data.CoordinatorErr)
	}

	const taskID = "0190a219-7c00-7000-8000-000000000151"
	taskPath := writeCLITask(t, root, "phase4.md", taskID, "Implement preview workflow", "Searchable phase4-workflow-token")
	search, err := backend.Search(t.Context(), "phase4-workflow-token")
	if err != nil || len(search.Results) != 1 || search.Results[0].ID != taskID {
		t.Fatalf("search from the TUI backend: result=%+v err=%v", search.Results, err)
	}

	if err := backend.BootstrapCoordinator(t.Context()); err != nil {
		t.Fatalf("confirm and initialize coordinator: %v", err)
	}
	data, err = backend.Load(t.Context())
	if err != nil || data.Readiness == nil || len(data.Readiness.Tasks) != 1 || !data.Readiness.Tasks[0].Ready {
		t.Fatalf("ready view after coordinator init: readiness=%+v err=%v", data.Readiness, err)
	}
	if err := backend.Act(t.Context(), previewtui.ActionClaim, taskID); err != nil {
		t.Fatalf("claim task: %v", err)
	}

	// Simulate the user doing work in the authoritative Markdown file. The TUI
	// must make the new source visible, then require explicit digest acceptance
	// before the existing lease can complete it.
	content, err := os.ReadFile(taskPath)
	if err != nil {
		t.Fatal(err)
	}
	updated := bytes.Replace(content, []byte("satisfied: false"), []byte("satisfied: true"), 1)
	updated = bytes.Replace(updated, []byte("Searchable phase4-workflow-token"), []byte("Searchable phase4-workflow-token. Work recorded."), 1)
	if bytes.Equal(content, updated) {
		t.Fatal("task fixture did not change")
	}
	if err := os.WriteFile(taskPath, updated, 0o644); err != nil {
		t.Fatal(err)
	}
	data, err = backend.Load(t.Context())
	if err != nil {
		t.Fatalf("refresh current external edit: %v", err)
	}
	var currentDigest, leaseDigest string
	for _, file := range data.Snapshot.Files {
		if file.Document.ID == taskID {
			currentDigest = file.Digest
		}
	}
	for _, lease := range data.Leases {
		if lease.TaskID == taskID {
			leaseDigest = lease.TaskDigest
		}
	}
	if currentDigest == "" || leaseDigest == "" || currentDigest == leaseDigest {
		t.Fatalf("external task edit was not reflected against the active lease: current=%q lease=%q", currentDigest, leaseDigest)
	}
	search, err = backend.Search(t.Context(), "Work recorded")
	if err != nil || len(search.Results) != 1 || search.Results[0].ID != taskID {
		t.Fatalf("search did not reflect the current task edit: results=%+v err=%v", search.Results, err)
	}
	if err := backend.Act(t.Context(), previewtui.ActionAcceptRevision, taskID); err != nil {
		t.Fatalf("accept inspected task revision: %v", err)
	}
	if err := backend.Act(t.Context(), previewtui.ActionComplete, taskID); err != nil {
		t.Fatalf("guarded completion: %v", err)
	}

	snapshot, err := workspace.NewService(gitCLI{}).Read(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.Report.Valid {
		t.Fatalf("completed workspace is invalid: %v", snapshot.Report.Diagnostics)
	}
	completed := false
	for _, doc := range snapshot.Documents {
		if doc.ID == taskID {
			completed = doc.Fields["status"] == "done"
		}
	}
	if !completed {
		t.Fatal("guarded TUI workflow did not mark the task done")
	}
}
