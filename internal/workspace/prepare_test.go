package workspace

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const prepareExistingTaskID = "0190a219-7c00-7000-8000-000000000081"

func prepareTestService(t *testing.T) (*Service, string) {
	t.Helper()
	root := newTestRepo(t)
	if _, err := testService(root).Init(context.Background(), root, false); err != nil {
		t.Fatal(err)
	}
	tasksDir := filepath.Join(root, ".dyad", "tasks")
	if err := os.MkdirAll(tasksDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTask(t, tasksDir, "existing.md", prepareExistingTaskID, "")
	return questionTestService(root), root
}

func TestPrepareTask(t *testing.T) {
	service, root := prepareTestService(t)
	ctx := context.Background()

	if _, err := service.PrepareTask(ctx, root, TaskInput{Title: "No criteria"}); err == nil {
		t.Fatal("prepare without criteria succeeded")
	}
	if _, err := service.PrepareTask(ctx, root, TaskInput{AcceptanceCriteria: []string{"x"}}); err == nil {
		t.Fatal("prepare without title succeeded")
	}
	if _, err := service.PrepareTask(ctx, root, TaskInput{Title: "Bad parent", AcceptanceCriteria: []string{"x"}, ParentID: "0190a219-7c00-7000-8000-000000000099"}); err == nil {
		t.Fatal("prepare with missing parent succeeded")
	}
	if _, err := service.PrepareTask(ctx, root, TaskInput{Title: "Bad ref kind", AcceptanceCriteria: []string{"x"}, DecisionRefs: []string{prepareExistingTaskID}}); err == nil {
		t.Fatal("prepare with task ID as decision ref succeeded")
	}
	if _, err := service.PrepareTask(ctx, root, TaskInput{Title: "Dup dep", AcceptanceCriteria: []string{"x"}, DependsOn: []string{prepareExistingTaskID, prepareExistingTaskID}}); err == nil {
		t.Fatal("prepare with duplicate dependency succeeded")
	}
	if _, err := service.PrepareTask(ctx, root, TaskInput{Title: "Unsafe scope", AcceptanceCriteria: []string{"x"}, PathScopes: []string{"../outside"}}); err == nil {
		t.Fatal("prepare with unsafe path scope succeeded")
	}

	result, err := service.PrepareTask(ctx, root, TaskInput{
		Title:              "Ship the preview",
		Body:               "## Objective\n\nShip it.\n",
		AcceptanceCriteria: []string{"Preview ships.", "Docs updated."},
		ParentID:           prepareExistingTaskID,
		DependsOn:          []string{prepareExistingTaskID},
		PathScopes:         []string{"internal/cli/**"},
	})
	if err != nil {
		t.Fatal(err)
	}
	task := result.Task
	if task.Status != "unassigned" || task.ID == prepareExistingTaskID || !strings.HasPrefix(task.Path, ".dyad/tasks/ship-the-preview") {
		t.Fatalf("unexpected prepared task: %+v", task)
	}
	if len(task.AcceptanceCriteria) != 2 || task.AcceptanceCriteria[0].Satisfied {
		t.Fatalf("unexpected criteria: %+v", task.AcceptanceCriteria)
	}
	contents, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(task.Path)))
	if err != nil {
		t.Fatal(err)
	}
	text := string(contents)
	for _, want := range []string{"schema: dyad/task@1", "status: unassigned", "## Objective\n\nShip it.", "satisfied: false"} {
		if !strings.Contains(text, want) {
			t.Fatalf("prepared task missing %q:\n%s", want, text)
		}
	}
	if report, err := service.Validate(ctx, root); err != nil || !report.Valid {
		t.Fatalf("workspace invalid after prepare task: %+v %v", report.Diagnostics, err)
	}

	// A near-identical title is prepared but reported as similar.
	again, err := service.PrepareTask(ctx, root, TaskInput{
		Title: "Ship the preview", AcceptanceCriteria: []string{"Same title, second scope."},
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, similar := range again.Similar {
		if similar.ID == task.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("similar task not reported: %+v", again)
	}
	if again.Task.Path == task.Path {
		t.Fatal("second prepare clobbered the first task file")
	}
}

func TestPrepareDecision(t *testing.T) {
	service, root := prepareTestService(t)
	ctx := context.Background()

	if _, err := service.PrepareDecision(ctx, root, DecisionInput{}); err == nil {
		t.Fatal("prepare decision without title succeeded")
	}

	result, err := service.PrepareDecision(ctx, root, DecisionInput{
		Title:             "Use optimistic timeout handling",
		Context:           "The client can lose local state during a timeout.",
		OptionsConsidered: []string{"Roll back immediately", "Preserve optimistic state"},
		Decision:          "Preserve optimistic state until confirmation.",
		Consequences:      "UI may briefly show an unconfirmed value.",
		PathScopes:        []string{"internal/cli/**"},
	})
	if err != nil {
		t.Fatal(err)
	}
	record := result.Decision
	if record.Status != "proposed" || record.DecidedAt != "" || !strings.HasPrefix(record.Path, ".dyad/decisions/") {
		t.Fatalf("unexpected prepared decision: %+v", record)
	}
	contents, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(record.Path)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(contents), "decided_at: null") || !strings.Contains(string(contents), "schema: dyad/decision@1") {
		t.Fatalf("prepared decision frontmatter wrong:\n%s", contents)
	}

	accepted, err := service.PrepareDecision(ctx, root, DecisionInput{
		Title: "Ship without warning", Decision: "Ship it.", Accepted: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if accepted.Decision.Status != "accepted" || accepted.Decision.DecidedAt == "" {
		t.Fatalf("unexpected accepted decision: %+v", accepted.Decision)
	}
	if report, err := service.Validate(ctx, root); err != nil || !report.Valid {
		t.Fatalf("workspace invalid after prepare decision: %+v %v", report.Diagnostics, err)
	}
}
