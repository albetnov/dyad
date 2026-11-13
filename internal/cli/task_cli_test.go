package cli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/task"
)

var cliTestNow = time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)

func sampleTask() task.Task {
	claimedBy := "agent-a"
	harness := "Claude Code"
	model := "claude-3-7-sonnet"
	session := "sess-1"
	claimedAt := cliTestNow
	return task.Task{
		ID:               core.TaskID(1),
		ProjectID:        core.ProjectID(1),
		Number:           core.TaskNumber(1),
		Title:            "Implement ledger",
		Description:      "Details",
		Status:           task.StatusInProgress,
		ClaimedBy:        &claimedBy,
		ClaimedByHarness: &harness,
		ClaimedByModel:   &model,
		ClaimedBySession: &session,
		ClaimedAt:        &claimedAt,
		LastSummary:      "ready",
		CreatedAt:        cliTestNow,
		UpdatedAt:        cliTestNow,
	}
}

func TestTaskStartCommandUsesRetrySafeWorkflow(t *testing.T) {
	var gotID core.TaskID
	var gotRequest string
	var gotAgent task.AgentInfo
	deps := Deps{
		Resolve: ResolveDeps{Task: func(_ context.Context, n core.TaskNumber) (core.TaskID, error) { return core.TaskID(n), nil }},
		Tasks: TaskDeps{Start: func(_ context.Context, id core.TaskID, requestID string, agent task.AgentInfo) (bundle.Bundle, error) {
			gotID, gotRequest, gotAgent = id, requestID, agent
			return bundle.Bundle{Task: sampleTask()}, nil
		}},
	}
	out, _, err := execute(t, deps, "task", "start", "TSK-1", "--request-id", "start-1", "--agent", "agent-x", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if gotID != 1 || gotRequest != "start-1" || gotAgent.Label != "agent-x" {
		t.Fatalf("start call = %d %q %+v", gotID, gotRequest, gotAgent)
	}
	if !json.Valid([]byte(out)) {
		t.Fatalf("start output is not JSON: %q", out)
	}
}

func TestTaskCompleteCommandRequiresReplayKey(t *testing.T) {
	var gotID core.TaskID
	var gotRequest, gotSummary string
	deps := Deps{
		Resolve: ResolveDeps{Task: func(_ context.Context, n core.TaskNumber) (core.TaskID, error) { return core.TaskID(n), nil }},
		Tasks: TaskDeps{Complete: func(_ context.Context, id core.TaskID, requestID, summary string) (task.Task, error) {
			gotID, gotRequest, gotSummary = id, requestID, summary
			return sampleTask(), nil
		}},
	}
	_, _, err := execute(t, deps, "task", "complete", "TSK-1", "--summary", "complete")
	if err == nil {
		t.Fatal("completion accepted without request_id")
	}
	_, _, err = execute(t, deps, "task", "complete", "TSK-1", "--summary", "complete", "--request-id", "complete-1")
	if err != nil {
		t.Fatal(err)
	}
	if gotID != 1 || gotRequest != "complete-1" || gotSummary != "complete" {
		t.Fatalf("completion call = %d %q %q", gotID, gotRequest, gotSummary)
	}
}

func TestTaskAddCommand(t *testing.T) {
	var got task.AddInput
	deps := Deps{
		Tasks: TaskDeps{
			Add: func(_ context.Context, input task.AddInput) (task.Task, error) {
				got = input
				return sampleTask(), nil
			},
		},
	}

	out, errOut, err := execute(t, deps, "task", "add", "Implement ledger", "--description", "Details", "--parent", "TSK-2", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if errOut != "" {
		t.Fatalf("stderr = %q, want empty", errOut)
	}
	if got.Title != "Implement ledger" || got.Description != "Details" {
		t.Fatalf("AddInput = %+v", got)
	}
	if got.ParentID == nil || *got.ParentID != core.TaskID(2) {
		t.Fatalf("ParentID = %v, want TSK-2", got.ParentID)
	}

	var output taskOutput
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if output.ID != "TSK-1" || output.Status != "in_progress" || output.ClaimedBy != "agent-a" {
		t.Fatalf("output = %+v", output)
	}
	if output.ClaimedByHarness != "Claude Code" || output.ClaimedByModel != "claude-3-7-sonnet" || output.ClaimedBySession != "sess-1" {
		t.Fatalf("claim metadata output = %+v", output)
	}
}

func TestTaskAddStructuredContext(t *testing.T) {
	var got task.AddInput
	deps := Deps{
		Tasks: TaskDeps{
			Add: func(_ context.Context, input task.AddInput) (task.Task, error) {
				got = input
				created := sampleTask()
				created.PathScopes = []string{"src/**", "tests/*.go"}
				created.AcceptanceCriteria = []task.AcceptanceCriterion{
					{Text: "Tests pass"},
					{Text: "Docs updated", Satisfied: true},
				}
				return created, nil
			},
		},
	}

	out, _, err := execute(t, deps, "task", "add", "Context", "--path-scope", "src/**",
		"--path-scope", "tests/*.go", "--acceptance", "Tests pass", "--acceptance", "Docs updated", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if len(got.PathScopes) != 2 || got.PathScopes[0] != "src/**" || got.PathScopes[1] != "tests/*.go" {
		t.Fatalf("PathScopes = %v", got.PathScopes)
	}
	if len(got.AcceptanceCriteria) != 2 || got.AcceptanceCriteria[0].Text != "Tests pass" {
		t.Fatalf("AcceptanceCriteria = %+v", got.AcceptanceCriteria)
	}

	var output taskOutput
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if len(output.PathScopes) != 2 || output.PathScopes[1] != "tests/*.go" {
		t.Fatalf("output PathScopes = %v", output.PathScopes)
	}
	if len(output.AcceptanceCriteria) != 2 ||
		output.AcceptanceCriteria[0].Text != "Tests pass" ||
		!output.AcceptanceCriteria[1].Satisfied {
		t.Fatalf("output AcceptanceCriteria = %+v", output.AcceptanceCriteria)
	}
}

func TestTaskListCommand(t *testing.T) {
	var got task.ListInput
	deps := Deps{
		Tasks: TaskDeps{
			List: func(_ context.Context, input task.ListInput) ([]task.Task, error) {
				got = input
				return []task.Task{sampleTask()}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "task", "list", "--status", "in_progress", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.Status == nil || *got.Status != task.StatusInProgress {
		t.Fatalf("Status filter = %v, want in_progress", got.Status)
	}

	var outputs []taskOutput
	if err := json.Unmarshal([]byte(out), &outputs); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if len(outputs) != 1 || outputs[0].ID != "TSK-1" {
		t.Fatalf("outputs = %+v", outputs)
	}
}

func TestTaskListEmptyJSON(t *testing.T) {
	deps := Deps{
		Tasks: TaskDeps{
			List: func(_ context.Context, _ task.ListInput) ([]task.Task, error) {
				return nil, nil
			},
		},
	}

	out, _, err := execute(t, deps, "task", "list", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if strings.TrimSpace(out) != "[]" {
		t.Fatalf("output = %q, want []", out)
	}
}

func TestTaskListHumanOutput(t *testing.T) {
	deps := Deps{
		Tasks: TaskDeps{
			List: func(_ context.Context, _ task.ListInput) ([]task.Task, error) {
				return []task.Task{sampleTask()}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "task", "list")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	for _, want := range []string{"ID", "STATUS", "CLAIMED BY", "TITLE", "TSK-1", "in_progress", "agent-a", "Implement ledger"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output %q missing %q", out, want)
		}
	}
}

func TestTaskClaimCommand(t *testing.T) {
	var got task.ClaimInput
	deps := Deps{
		Tasks: TaskDeps{
			Claim: func(_ context.Context, input task.ClaimInput) (task.Task, error) {
				got = input
				return sampleTask(), nil
			},
		},
	}

	_, _, err := execute(t, deps, "task", "claim", "TSK-3", "--agent", "agent-a", "--harness", "Claude Code", "--model", "claude-3-7-sonnet", "--session", "sess-1")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.TaskID != 3 || got.Agent.Label != "agent-a" || got.Agent.Harness != "Claude Code" || got.Agent.Model != "claude-3-7-sonnet" || got.Agent.SessionID != "sess-1" {
		t.Fatalf("ClaimInput = %+v", got)
	}
}

func TestTaskClaimErrorPropagates(t *testing.T) {
	deps := Deps{
		Tasks: TaskDeps{
			Claim: func(_ context.Context, _ task.ClaimInput) (task.Task, error) {
				return task.Task{}, core.ErrConflict
			},
		},
	}

	_, _, err := execute(t, deps, "task", "claim", "TSK-1", "--agent", "agent-a")
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("Execute() error = %v, want ErrConflict", err)
	}
}

func TestTaskUpdateCommand(t *testing.T) {
	var got task.UpdateStatusInput
	deps := Deps{
		Tasks: TaskDeps{
			UpdateStatus: func(_ context.Context, input task.UpdateStatusInput) (task.Task, error) {
				got = input
				return sampleTask(), nil
			},
		},
	}

	_, _, err := execute(t, deps, "task", "update", "TSK-4", "--status", "awaiting_review", "--summary", "ready")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.TaskID != 4 || got.Status != task.StatusAwaitingReview || got.Summary != "ready" {
		t.Fatalf("UpdateStatusInput = %+v", got)
	}
}

func TestTaskUpdatePartialFlags(t *testing.T) {
	var got task.UpdateStatusInput
	deps := Deps{
		Tasks: TaskDeps{
			UpdateStatus: func(_ context.Context, input task.UpdateStatusInput) (task.Task, error) {
				got = input
				return sampleTask(), nil
			},
		},
	}

	_, _, err := execute(t, deps, "task", "update", "TSK-4", "--status", "awaiting_review",
		"--completion-ratio", "0.6", "--partial-reason", "DEC-2")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.CompletionRatio == nil || *got.CompletionRatio != 0.6 {
		t.Fatalf("CompletionRatio = %v, want 0.6", got.CompletionRatio)
	}
	if got.PartialReasonDecisionID == nil || *got.PartialReasonDecisionID != 2 {
		t.Fatalf("PartialReasonDecisionID = %v, want DEC-2", got.PartialReasonDecisionID)
	}

	got = task.UpdateStatusInput{}
	if _, _, err := execute(t, deps, "task", "update", "TSK-4", "--status", "done"); err != nil {
		t.Fatalf("Execute(plain) error = %v", err)
	}
	if got.CompletionRatio != nil || got.PartialReasonDecisionID != nil {
		t.Fatalf("plain update input = %+v, want nil partial fields", got)
	}

	if _, _, err := execute(t, deps, "task", "update", "TSK-4", "--status", "blocked", "--partial-reason", "nope"); err == nil {
		t.Fatal("Execute(invalid reason) error = nil, want error")
	}
}

func TestTaskCreateAlias(t *testing.T) {
	var got task.AddInput
	deps := Deps{
		Tasks: TaskDeps{
			Add: func(_ context.Context, input task.AddInput) (task.Task, error) {
				got = input
				return sampleTask(), nil
			},
		},
	}

	_, _, err := execute(t, deps, "task", "create", "Alias task", "--description", "Details")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.Title != "Alias task" || got.Description != "Details" {
		t.Fatalf("AddInput = %+v", got)
	}
}

func TestTaskEditCommand(t *testing.T) {
	var got task.UpdateInfoInput
	deps := Deps{
		Tasks: TaskDeps{
			UpdateInfo: func(_ context.Context, input task.UpdateInfoInput) (task.Task, error) {
				got = input
				return sampleTask(), nil
			},
		},
	}

	out, _, err := execute(t, deps, "task", "edit", "TSK-4", "--title", "Renamed", "--description", "New details",
		"--parent", "TSK-2", "--path-scope", "src/**", "--path-scope", "tests/*.go", "--acceptance", "Tests pass", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.TaskID != 4 {
		t.Fatalf("TaskID = %v, want 4", got.TaskID)
	}
	if got.Title == nil || *got.Title != "Renamed" {
		t.Fatalf("Title = %v, want Renamed", got.Title)
	}
	if got.Description == nil || *got.Description != "New details" {
		t.Fatalf("Description = %v, want New details", got.Description)
	}
	if got.PathScopes == nil || len(*got.PathScopes) != 2 || (*got.PathScopes)[0] != "src/**" {
		t.Fatalf("PathScopes = %v", got.PathScopes)
	}
	if got.AcceptanceCriteria == nil || len(*got.AcceptanceCriteria) != 1 || (*got.AcceptanceCriteria)[0].Text != "Tests pass" {
		t.Fatalf("AcceptanceCriteria = %v", got.AcceptanceCriteria)
	}
	if got.ParentID == nil || *got.ParentID != core.TaskID(2) {
		t.Fatalf("ParentID = %v, want TSK-2", got.ParentID)
	}
	if got.ClearParent {
		t.Fatal("ClearParent = true, want false")
	}

	var output taskOutput
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if output.ID != "TSK-1" {
		t.Fatalf("output = %+v", output)
	}
}

func TestTaskEditClearParent(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "clear flag", args: []string{"task", "edit", "TSK-4", "--clear-parent"}},
		{name: "empty parent", args: []string{"task", "edit", "TSK-4", "--parent", ""}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got task.UpdateInfoInput
			deps := Deps{
				Tasks: TaskDeps{
					UpdateInfo: func(_ context.Context, input task.UpdateInfoInput) (task.Task, error) {
						got = input
						return sampleTask(), nil
					},
				},
			}

			_, _, err := execute(t, deps, tt.args...)
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if !got.ClearParent {
				t.Fatal("ClearParent = false, want true")
			}
			if got.ParentID != nil {
				t.Fatalf("ParentID = %v, want nil", got.ParentID)
			}
		})
	}
}

func TestTaskEditClearStructuredContext(t *testing.T) {
	var got task.UpdateInfoInput
	deps := Deps{
		Tasks: TaskDeps{
			UpdateInfo: func(_ context.Context, input task.UpdateInfoInput) (task.Task, error) {
				got = input
				return sampleTask(), nil
			},
		},
	}

	_, _, err := execute(t, deps, "task", "edit", "TSK-1", "--clear-path-scopes", "--clear-acceptance")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.PathScopes == nil || len(*got.PathScopes) != 0 {
		t.Fatalf("PathScopes = %v, want non-nil empty", got.PathScopes)
	}
	if got.AcceptanceCriteria == nil || len(*got.AcceptanceCriteria) != 0 {
		t.Fatalf("AcceptanceCriteria = %v, want non-nil empty", got.AcceptanceCriteria)
	}
}

func TestTaskBundleCommand(t *testing.T) {
	parent := sampleTask()
	parent.ID = core.TaskID(2)
	parent.Number = core.TaskNumber(2)
	parent.Title = "Parent task"
	child := sampleTask()
	child.ID = core.TaskID(3)
	child.Number = core.TaskNumber(3)
	child.Title = "Child task"

	var gotID core.TaskID
	deps := Deps{
		Tasks: TaskDeps{
			Bundle: func(_ context.Context, id core.TaskID) (bundle.Bundle, error) {
				gotID = id
				return bundle.Bundle{
					Task:     sampleTask(),
					Parent:   &parent,
					Children: []task.Task{child},
					Questions: []question.Question{{
						ID:         core.QuestionID(1),
						ProjectID:  core.ProjectID(1),
						Number:     core.QuestionNumber(1),
						TaskID:     new(core.TaskID(1)),
						TaskNumber: new(core.TaskNumber(1)),
						Question:   "Should claims expire?",
						Priority:   question.PriorityHigh,
						Status:     question.StatusOpen,
					}},
				}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "task", "bundle", "TSK-1")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if gotID != 1 {
		t.Fatalf("Bundle ID = %v, want 1", gotID)
	}
	for _, want := range []string{
		"# TSK-1 — Implement ledger", "Parent task", "Child task", "Path scopes", "Acceptance criteria",
		"## Open questions", "Should claims expire?",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output %q missing %q", out, want)
		}
	}

	out, _, err = execute(t, deps, "task", "bundle", "TSK-1", "--json")
	if err != nil {
		t.Fatalf("Execute(json) error = %v", err)
	}
	var output executionBundleOutput
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if output.Task.ID != "TSK-1" || output.Parent == nil || output.Parent.ID != "TSK-2" {
		t.Fatalf("bundle output = %+v", output)
	}
	if len(output.Children) != 1 || output.Children[0].ID != "TSK-3" {
		t.Fatalf("bundle children = %+v", output.Children)
	}
	if len(output.Decisions) != 0 {
		t.Fatalf("bundle decisions = %+v, want no project decisions", output.Decisions)
	}
	if len(output.Questions) != 1 || output.Questions[0].ID != "Q-1" {
		t.Fatalf("bundle questions = %+v", output.Questions)
	}
	if !strings.Contains(output.Markdown, "# TSK-1") {
		t.Fatalf("bundle markdown = %q", output.Markdown)
	}
}

func TestTaskBundleErrorPropagates(t *testing.T) {
	deps := Deps{
		Tasks: TaskDeps{
			Bundle: func(_ context.Context, _ core.TaskID) (bundle.Bundle, error) {
				return bundle.Bundle{}, core.ErrNotFound
			},
		},
	}

	_, _, err := execute(t, deps, "task", "bundle", "TSK-1")
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Execute() error = %v, want ErrNotFound", err)
	}
}

func TestTaskDeleteCommand(t *testing.T) {
	var got core.TaskID
	deps := Deps{
		Tasks: TaskDeps{
			Delete: func(_ context.Context, id core.TaskID) error {
				got = id
				return nil
			},
		},
	}

	out, _, err := execute(t, deps, "task", "delete", "TSK-5", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got != 5 {
		t.Fatalf("Delete ID = %v, want 5", got)
	}

	var output deleteTaskOutput
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if output.ID != "TSK-5" || !output.Deleted {
		t.Fatalf("output = %+v", output)
	}
}

func TestTaskDeleteHumanOutput(t *testing.T) {
	deps := Deps{
		Tasks: TaskDeps{
			Delete: func(_ context.Context, _ core.TaskID) error { return nil },
		},
	}

	out, _, err := execute(t, deps, "task", "delete", "TSK-5")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if strings.TrimSpace(out) != "Deleted TSK-5." {
		t.Fatalf("output = %q", out)
	}
}

func TestTaskAddBulk(t *testing.T) {
	var inputs []task.AddInput
	deps := Deps{
		Tasks: TaskDeps{
			Add: func(_ context.Context, input task.AddInput) (task.Task, error) {
				inputs = append(inputs, input)
				created := sampleTask()
				created.ID = core.TaskID(len(inputs))
				created.Title = input.Title
				return created, nil
			},
		},
	}

	out, _, err := execute(t, deps, "task", "add", "First", "Second", "--description", "Shared",
		"--path-scope", "src/**", "--acceptance", "Tests pass", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if len(inputs) != 2 || inputs[0].Title != "First" || inputs[1].Title != "Second" {
		t.Fatalf("AddInputs = %+v", inputs)
	}
	for _, input := range inputs {
		if input.Description != "Shared" {
			t.Fatalf("Description = %q, want Shared", input.Description)
		}
		if len(input.PathScopes) != 1 || input.PathScopes[0] != "src/**" {
			t.Fatalf("PathScopes = %v", input.PathScopes)
		}
		if len(input.AcceptanceCriteria) != 1 || input.AcceptanceCriteria[0].Text != "Tests pass" {
			t.Fatalf("AcceptanceCriteria = %+v", input.AcceptanceCriteria)
		}
	}

	var outputs []bulkTaskOutput
	if err := json.Unmarshal([]byte(out), &outputs); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if len(outputs) != 2 || outputs[0].Task == nil || outputs[1].Task == nil {
		t.Fatalf("outputs = %+v", outputs)
	}
	if outputs[0].Task.Title != "First" || outputs[1].Task.Title != "Second" {
		t.Fatalf("output titles = %+v", outputs)
	}
}

func TestTaskEditBulk(t *testing.T) {
	var taskIDs []core.TaskID
	deps := Deps{
		Tasks: TaskDeps{
			UpdateInfo: func(_ context.Context, input task.UpdateInfoInput) (task.Task, error) {
				taskIDs = append(taskIDs, input.TaskID)
				return sampleTask(), nil
			},
		},
	}

	out, _, err := execute(t, deps, "task", "edit", "TSK-1", "TSK-2", "--title", "Renamed", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if len(taskIDs) != 2 || taskIDs[0] != 1 || taskIDs[1] != 2 {
		t.Fatalf("TaskIDs = %v, want [1 2]", taskIDs)
	}

	var outputs []bulkTaskOutput
	if err := json.Unmarshal([]byte(out), &outputs); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if len(outputs) != 2 || outputs[0].Task == nil || outputs[1].Task == nil {
		t.Fatalf("outputs = %+v", outputs)
	}
}

func TestTaskDeleteBulkPartialFailure(t *testing.T) {
	deps := Deps{
		Tasks: TaskDeps{
			Delete: func(_ context.Context, id core.TaskID) error {
				if id == 2 {
					return core.ErrConflict
				}
				return nil
			},
		},
	}

	out, _, err := execute(t, deps, "task", "delete", "TSK-1", "TSK-2", "--json")
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("Execute() error = %v, want ErrConflict", err)
	}

	var outputs []bulkTaskOutput
	if err := json.Unmarshal([]byte(out), &outputs); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if len(outputs) != 2 {
		t.Fatalf("outputs = %+v", outputs)
	}
	if outputs[0].ID != "TSK-1" || !outputs[0].Deleted || outputs[0].Error != "" {
		t.Fatalf("first result = %+v", outputs[0])
	}
	if outputs[1].ID != "TSK-2" || outputs[1].Deleted || !strings.Contains(outputs[1].Error, "conflict") {
		t.Fatalf("second result = %+v", outputs[1])
	}
}

func TestTaskCommandsValidateFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "update missing status", args: []string{"task", "update", "TSK-1"}},
		{name: "invalid task id", args: []string{"task", "claim", "not-a-task"}},
		{name: "invalid status", args: []string{"task", "list", "--status", "finished"}},
		{name: "edit no fields", args: []string{"task", "edit", "TSK-1"}},
		{name: "edit conflicting parent flags", args: []string{"task", "edit", "TSK-1", "--parent", "TSK-2", "--clear-parent"}},
		{name: "edit conflicting path scope flags", args: []string{"task", "edit", "TSK-1", "--path-scope", "src/**", "--clear-path-scopes"}},
		{name: "edit conflicting acceptance flags", args: []string{"task", "edit", "TSK-1", "--acceptance", "Tests pass", "--clear-acceptance"}},
		{name: "delete invalid task id", args: []string{"task", "delete", "not-a-task"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := execute(t, Deps{}, tt.args...)
			if err == nil {
				t.Fatal("Execute() error = nil, want error")
			}
			if !errors.Is(err, core.ErrInvalidInput) {
				t.Fatalf("Execute() error = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestAcceptanceCriteriaFromText(t *testing.T) {
	got := acceptanceCriteriaFromText([]string{"plain", "[x] checked", "[ ] unchecked", "  [X] upper  "})
	want := []task.AcceptanceCriterion{
		{Text: "plain"},
		{Text: "checked", Satisfied: true},
		{Text: "unchecked"},
		{Text: "upper", Satisfied: true},
	}
	if len(got) != len(want) {
		t.Fatalf("criteria = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("criterion %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
