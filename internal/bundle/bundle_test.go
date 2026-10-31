package bundle_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/bundle"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/task"
)

type fakeTaskBundler struct {
	bundle task.ExecutionBundle
	err    error
	gotID  core.TaskID
}

func (f *fakeTaskBundler) Bundle(_ context.Context, id core.TaskID) (task.ExecutionBundle, error) {
	f.gotID = id
	return f.bundle, f.err
}

type fakeDecisionMatcher struct {
	decisions []decision.Decision
	err       error
	projectID core.ProjectID
	scopes    []string
}

func (f *fakeDecisionMatcher) Matching(_ context.Context, projectID core.ProjectID, taskPathScopes []string) ([]decision.Decision, error) {
	f.projectID = projectID
	f.scopes = taskPathScopes
	return f.decisions, f.err
}

type fakeQuestionMatcher struct {
	questions []question.Question
	err       error
	projectID core.ProjectID
	taskID    core.TaskID
	scopes    []string
}

func (f *fakeQuestionMatcher) Matching(_ context.Context, projectID core.ProjectID, taskID core.TaskID, taskPathScopes []string) ([]question.Question, error) {
	f.projectID = projectID
	f.taskID = taskID
	f.scopes = taskPathScopes
	return f.questions, f.err
}

func baseTask() task.ExecutionBundle {
	return task.ExecutionBundle{
		Task: task.Task{
			ID:         core.TaskID(7),
			ProjectID:  core.ProjectID(1),
			Title:      "Task",
			Status:     task.StatusInProgress,
			PathScopes: []string{"src/**"},
		},
	}
}

func TestBuildEnrichesAndSorts(t *testing.T) {
	tasks := &fakeTaskBundler{bundle: baseTask()}
	decisions := &fakeDecisionMatcher{decisions: []decision.Decision{
		{ID: core.DecisionID(2), Title: "Use tables", Decision: "Render tables."},
		{
			ID:           core.DecisionID(1),
			Title:        "Use WAL mode",
			PathScopes:   []string{"internal/store/sqlite/**"},
			Decision:     "Enable WAL through the DSN.",
			Consequences: "Readers do not block writers.",
		},
	}}
	questions := &fakeQuestionMatcher{questions: []question.Question{
		{ID: core.QuestionID(2), Question: "Project-wide?", Priority: question.PriorityMedium},
		{
			ID:       core.QuestionID(1),
			TaskID:   new(core.TaskID(7)),
			Question: "Should claims expire?",
			Context:  "Audit metadata ages.",
			Priority: question.PriorityHigh,
		},
	}}

	got, err := bundle.Build(context.Background(), core.TaskID(7), tasks, decisions, questions)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	if tasks.gotID != 7 {
		t.Fatalf("task bundler ID = %v, want 7", tasks.gotID)
	}
	if decisions.projectID != 1 || len(decisions.scopes) != 1 || decisions.scopes[0] != "src/**" {
		t.Fatalf("decision matcher args = (%v, %v)", decisions.projectID, decisions.scopes)
	}
	if questions.projectID != 1 || questions.taskID != 7 || len(questions.scopes) != 1 || questions.scopes[0] != "src/**" {
		t.Fatalf("question matcher args = (%v, %v, %v)", questions.projectID, questions.taskID, questions.scopes)
	}

	if got.Task.ID != 7 || got.Parent != nil || len(got.Children) != 0 {
		t.Fatalf("task portion = %+v", got)
	}

	gotDecisionIDs := make([]core.DecisionID, 0, len(got.Decisions))
	for _, d := range got.Decisions {
		gotDecisionIDs = append(gotDecisionIDs, d.ID)
	}
	if len(gotDecisionIDs) != 2 || gotDecisionIDs[0] != 1 || gotDecisionIDs[1] != 2 {
		t.Fatalf("decision IDs = %v, want [1 2]", gotDecisionIDs)
	}

	gotQuestionIDs := make([]core.QuestionID, 0, len(got.Questions))
	for _, q := range got.Questions {
		gotQuestionIDs = append(gotQuestionIDs, q.ID)
	}
	if len(gotQuestionIDs) != 2 || gotQuestionIDs[0] != 1 || gotQuestionIDs[1] != 2 {
		t.Fatalf("question IDs = %v, want [1 2]", gotQuestionIDs)
	}

	want := `# TSK-7 — Task

- Status: in_progress
- Project: PROJ-1

## Description

_None._

## Path scopes

- src/**

## Acceptance criteria

_None._

## Child tasks

_None._

## Linked decisions

### DEC-1 — Use WAL mode

- Path scopes: internal/store/sqlite/**
- Decision: Enable WAL through the DSN.
- Consequences: Readers do not block writers.

### DEC-2 — Use tables

- Decision: Render tables.

## Open questions

### Q-1 — Should claims expire? (high)

- Task: TSK-7
- Context: Audit metadata ages.

### Q-2 — Project-wide? (medium)`

	if markdown := got.Markdown(); markdown != want {
		t.Fatalf("Markdown() mismatch\n--- got ---\n%s\n--- want ---\n%s", markdown, want)
	}
}

func TestBuildEmptySections(t *testing.T) {
	got, err := bundle.Build(context.Background(), core.TaskID(7),
		&fakeTaskBundler{bundle: baseTask()},
		&fakeDecisionMatcher{},
		&fakeQuestionMatcher{},
	)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}

	if len(got.Decisions) != 0 || len(got.Questions) != 0 {
		t.Fatalf("decisions = %v, questions = %v", got.Decisions, got.Questions)
	}

	markdown := got.Markdown()
	for _, want := range []string{"## Linked decisions\n\n_None._", "## Open questions\n\n_None._"} {
		if !strings.Contains(markdown, want) {
			t.Fatalf("Markdown() = %q, missing %q", markdown, want)
		}
	}
}

func TestBuildErrors(t *testing.T) {
	tests := []struct {
		name      string
		tasks     *fakeTaskBundler
		decisions *fakeDecisionMatcher
		questions *fakeQuestionMatcher
		wantErr   error
		wantText  string
	}{
		{
			name:      "task error",
			tasks:     &fakeTaskBundler{err: core.ErrNotFound},
			decisions: &fakeDecisionMatcher{},
			questions: &fakeQuestionMatcher{},
			wantErr:   core.ErrNotFound,
		},
		{
			name:      "decision error",
			tasks:     &fakeTaskBundler{bundle: baseTask()},
			decisions: &fakeDecisionMatcher{err: errors.New("decision boom")},
			questions: &fakeQuestionMatcher{},
			wantText:  "match decisions: decision boom",
		},
		{
			name:      "question error",
			tasks:     &fakeTaskBundler{bundle: baseTask()},
			decisions: &fakeDecisionMatcher{},
			questions: &fakeQuestionMatcher{err: errors.New("question boom")},
			wantText:  "match questions: question boom",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := bundle.Build(context.Background(), core.TaskID(7), tt.tasks, tt.decisions, tt.questions)
			if err == nil {
				t.Fatal("Build() error = nil, want error")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("Build() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantText != "" && !strings.Contains(err.Error(), tt.wantText) {
				t.Fatalf("Build() error = %q, want substring %q", err, tt.wantText)
			}
		})
	}
}
