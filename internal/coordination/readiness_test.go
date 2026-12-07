package coordination

import (
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/workspace"
)

func TestComputeReadinessUsesDependenciesAndLeaseState(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	doneID := "0190a219-7c00-7000-8000-000000000001"
	readyID := "0190a219-7c00-7000-8000-000000000002"
	blockedID := "0190a219-7c00-7000-8000-000000000003"
	staleID := "0190a219-7c00-7000-8000-000000000004"
	activeID := "0190a219-7c00-7000-8000-000000000005"
	invalidID := "0190a219-7c00-7000-8000-000000000006"
	missingID := "0190a219-7c00-7000-8000-000000000007"

	snapshot := readinessSnapshot(
		taskDocument(doneID, ".dyad/tasks/done.md", "done", nil),
		taskDocument(readyID, ".dyad/tasks/ready.md", "unassigned", []any{doneID}),
		taskDocument(blockedID, ".dyad/tasks/blocked.md", "unassigned", []any{staleID}),
		taskDocument(staleID, ".dyad/tasks/stale.md", "unassigned", nil),
		taskDocument(activeID, ".dyad/tasks/active.md", "unassigned", nil),
		taskDocument(invalidID, ".dyad/tasks/invalid.md", "unassigned", nil),
		taskDocument(missingID, ".dyad/tasks/missing.md", "unassigned", []any{"0190a219-7c00-7000-8000-000000000008"}),
	)
	for i := range snapshot.Files {
		if snapshot.Files[i].Path == ".dyad/tasks/invalid.md" {
			snapshot.Files[i].Valid = false
		}
	}
	snapshot.Report.Diagnostics = append(snapshot.Report.Diagnostics, document.Diagnostic{
		Code: "reference_missing", Severity: document.SeverityError,
		Path: ".dyad/tasks/missing.md", Field: "depends_on",
	})

	leases := map[string]Lease{
		staleID:  {TaskID: staleID, ExpiresAt: now},
		activeID: {TaskID: activeID, ExpiresAt: now.Add(time.Minute)},
	}
	result := ComputeReadiness(snapshot, leases, now)
	byID := make(map[string]TaskReadiness, len(result.Tasks))
	for _, task := range result.Tasks {
		byID[task.ID] = task
	}
	if !byID[readyID].Ready {
		t.Fatalf("task with completed dependency should be ready: %+v", byID[readyID])
	}
	for _, id := range []string{doneID, blockedID, staleID, activeID, invalidID, missingID} {
		if byID[id].Ready {
			t.Errorf("task %s unexpectedly ready: %+v", id, byID[id])
		}
	}
	if !byID[staleID].Claimed || !byID[staleID].ClaimStale {
		t.Fatalf("expired lease must remain reserved and be labeled stale: %+v", byID[staleID])
	}
}

func TestComputeReadinessDoesNotTreatParentAsDependency(t *testing.T) {
	parentID := "0190a219-7c00-7000-8000-000000000011"
	childID := "0190a219-7c00-7000-8000-000000000012"
	parent := taskDocument(parentID, ".dyad/tasks/parent.md", "in_progress", nil)
	child := taskDocument(childID, ".dyad/tasks/child.md", "unassigned", nil)
	child.Fields["parent_id"] = parentID

	result := ComputeReadiness(readinessSnapshot(parent, child), nil, time.Now())
	for _, task := range result.Tasks {
		if task.ID == childID && !task.Ready {
			t.Fatalf("parent-child structure must not block the child: %+v", task)
		}
	}
}

func readinessSnapshot(docs ...document.Document) workspace.Snapshot {
	files := make([]workspace.SourceFile, 0, len(docs))
	for _, doc := range docs {
		files = append(files, workspace.SourceFile{Path: doc.Path, Digest: "digest-" + doc.ID, Document: doc, Valid: true})
	}
	return workspace.Snapshot{
		Report:    workspace.Report{Root: "/repo", WorkspaceID: "workspace", Valid: true},
		Documents: docs,
		Files:     files,
	}
}

func taskDocument(id, path, status string, dependencies []any) document.Document {
	return document.Document{
		Path: path,
		Kind: document.KindTask,
		ID:   id,
		Fields: map[string]any{
			"title":      path,
			"status":     status,
			"depends_on": dependencies,
		},
	}
}
