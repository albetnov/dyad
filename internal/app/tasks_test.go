package app

import (
	"testing"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/workspace"
)

// workspaceSnapshot builds a Snapshot carrying the given task documents in
// the given order (mirroring ReadDir order from the filesystem).
func workspaceSnapshot(docs ...document.Document) workspace.Snapshot {
	return workspace.Snapshot{Documents: docs}
}

func taskDoc(id, parent, created, updated string) document.Document {
	fields := map[string]any{
		"title":      "Task " + id,
		"status":     "unassigned",
		"created_at": created,
		"updated_at": updated,
	}
	if parent != "" {
		fields["parent_id"] = parent
	} else {
		fields["parent_id"] = nil
	}
	return document.Document{Kind: document.KindTask, ID: id, Path: ".dyad/tasks/" + id + ".md", Fields: fields}
}

func TestTasksSortNewestFirstAmongSiblings(t *testing.T) {
	const (
		parentA = "01a00000-0000-7000-8000-00000000000a"
		parentB = "01a00000-0000-7000-8000-00000000000b"
		childA1 = "01a00000-0000-7000-8000-00000000001a"
		childA2 = "01a00000-0000-7000-8000-00000000002a"
		childB1 = "01a00000-0000-7000-8000-00000000001b"
	)
	data := Data{Snapshot: workspaceSnapshot(
		// Deliberately oldest-first input order (ReadDir order); output must
		// reverse siblings by updated_at, then created_at, then ID.
		taskDoc(parentA, "", "2026-01-01T00:00:00Z", "2026-01-02T00:00:00Z"),
		taskDoc(childA1, parentA, "2026-01-01T00:00:00Z", "2026-01-01T00:00:00Z"),
		taskDoc(childA2, parentA, "2026-01-03T00:00:00Z", "2026-01-04T00:00:00Z"),
		taskDoc(parentB, "", "2026-01-05T00:00:00Z", "2026-01-06T00:00:00Z"),
		taskDoc(childB1, parentB, "2026-01-05T00:00:00Z", "2026-01-05T00:00:00Z"),
	)}
	ordered := Tasks(data, nil)
	want := []string{parentB, childB1, parentA, childA2, childA1}
	if len(ordered) != len(want) {
		t.Fatalf("got %d tasks, want %d", len(ordered), len(want))
	}
	for i, task := range ordered {
		if task.Document.ID != want[i] {
			t.Fatalf("position %d = %s, want %s (full order: %v)", i, task.Document.ID, want[i], idsOf(ordered))
		}
	}
	// Tree shape unchanged: children stay under their parents at depth 1.
	if ordered[1].Depth != 1 || ordered[0].HasChildren != true || ordered[1].ParentID != parentB {
		t.Fatalf("tree shape changed: %+v", ordered)
	}
}

func TestTasksSortTiebreakByCreatedThenID(t *testing.T) {
	const (
		tieOld = "01a00000-0000-7000-8000-0000000000aa"
		tieNew = "01a00000-0000-7000-8000-0000000000bb"
		tieMid = "01a00000-0000-7000-8000-0000000000cc"
	)
	data := Data{Snapshot: workspaceSnapshot(
		taskDoc(tieOld, "", "2026-01-01T00:00:00Z", "2026-02-01T00:00:00Z"),
		taskDoc(tieNew, "", "2026-01-03T00:00:00Z", "2026-02-01T00:00:00Z"),
		taskDoc(tieMid, "", "2026-01-03T00:00:00Z", "2026-02-01T00:00:00Z"),
	)}
	ordered := Tasks(data, nil)
	// Equal updated_at: created_at DESC (tieNew/tieMid > tieOld), then ID DESC.
	want := []string{tieMid, tieNew, tieOld}
	for i, task := range ordered {
		if task.Document.ID != want[i] {
			t.Fatalf("position %d = %s, want %s (order: %v)", i, task.Document.ID, want[i], idsOf(ordered))
		}
	}
}

func idsOf(tasks []Task) []string {
	ids := make([]string, len(tasks))
	for i, task := range tasks {
		ids[i] = task.Document.ID
	}
	return ids
}
