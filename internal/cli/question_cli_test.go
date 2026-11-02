package cli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/question"
)

var questionTestNow = time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)

func sampleQuestion() question.Question {
	taskID := core.TaskID(1)
	taskNumber := core.TaskNumber(1)
	decisionID := core.DecisionID(2)
	decisionNumber := core.DecisionNumber(2)
	resolvedAt := questionTestNow
	return question.Question{
		ID:                       core.QuestionID(1),
		ProjectID:                core.ProjectID(1),
		Number:                   core.QuestionNumber(1),
		TaskID:                   &taskID,
		TaskNumber:               &taskNumber,
		PathScopes:               []string{"src/auth/**"},
		Question:                 "Should tokens rotate?",
		Context:                  "Security review",
		Priority:                 question.PriorityHigh,
		Status:                   question.StatusResolved,
		ResolutionDecisionID:     &decisionID,
		ResolutionDecisionNumber: &decisionNumber,
		ResolvedAt:               &resolvedAt,
		CreatedAt:                questionTestNow,
		UpdatedAt:                questionTestNow,
	}
}

func TestQuestionAddCommand(t *testing.T) {
	var got question.CreateInput
	deps := Deps{
		Questions: QuestionDeps{
			Create: func(_ context.Context, input question.CreateInput) (question.Question, error) {
				got = input
				return sampleQuestion(), nil
			},
		},
	}

	out, _, err := execute(t, deps, "question", "add", "--question", "Should tokens rotate?",
		"--context", "Security review", "--task", "TSK-1", "--path-scope", "src/auth/**",
		"--priority", "high", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.Question != "Should tokens rotate?" || got.Priority != question.PriorityHigh {
		t.Fatalf("CreateInput = %+v", got)
	}
	if got.TaskID == nil || *got.TaskID != 1 || len(got.PathScopes) != 1 {
		t.Fatalf("CreateInput anchors = %+v", got)
	}

	var output questionOutput
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if output.ID != "Q-1" || output.Status != "resolved" || output.ResolutionDecisionID != "DEC-2" {
		t.Fatalf("output = %+v", output)
	}
}

func TestQuestionListCommand(t *testing.T) {
	var got question.ListInput
	deps := Deps{
		Questions: QuestionDeps{
			List: func(_ context.Context, input question.ListInput) ([]question.Question, error) {
				got = input
				return []question.Question{sampleQuestion()}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "question", "list", "--status", "resolved", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.Status == nil || *got.Status != question.StatusResolved {
		t.Fatalf("status = %v", got.Status)
	}

	var outputs []questionOutput
	if err := json.Unmarshal([]byte(out), &outputs); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if len(outputs) != 1 || outputs[0].ID != "Q-1" {
		t.Fatalf("outputs = %+v", outputs)
	}
}

func TestQuestionListHumanOutput(t *testing.T) {
	deps := Deps{
		Questions: QuestionDeps{
			List: func(_ context.Context, _ question.ListInput) ([]question.Question, error) {
				return []question.Question{sampleQuestion()}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "question", "list")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	for _, want := range []string{"ID", "STATUS", "PRIORITY", "TASK", "QUESTION", "Q-1", "resolved", "high", "TSK-1"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output %q missing %q", out, want)
		}
	}
}

func TestQuestionShowCommand(t *testing.T) {
	var gotID core.QuestionID
	deps := Deps{
		Questions: QuestionDeps{
			Get: func(_ context.Context, id core.QuestionID) (question.Question, error) {
				gotID = id
				return sampleQuestion(), nil
			},
		},
	}

	out, _, err := execute(t, deps, "question", "show", "Q-1")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if gotID != 1 {
		t.Fatalf("Get ID = %v, want 1", gotID)
	}
	for _, want := range []string{"Q-1", "Should tokens rotate?", "Task: TSK-1", "Resolved by: DEC-2"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output %q missing %q", out, want)
		}
	}
}

func TestQuestionResolveCommand(t *testing.T) {
	var got question.ResolveInput
	promoted := sampleDecision()
	deps := Deps{
		Questions: QuestionDeps{
			Resolve: func(_ context.Context, input question.ResolveInput) (question.Resolution, error) {
				got = input
				return question.Resolution{Question: sampleQuestion(), Decision: promoted}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "question", "resolve", "Q-1", "--decision", "Rotate refresh tokens",
		"--consequences", "Requires token storage", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.QuestionID != 1 || got.Decision != "Rotate refresh tokens" || got.Consequences != "Requires token storage" {
		t.Fatalf("ResolveInput = %+v", got)
	}

	var output questionResolutionOutput
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if output.Question.ID != "Q-1" || output.Decision.ID != "DEC-1" {
		t.Fatalf("output = %+v", output)
	}
}

func TestQuestionValidation(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "show invalid id", args: []string{"question", "show", "TSK-1"}},
		{name: "list invalid status", args: []string{"question", "list", "--status", "unknown"}},
		{name: "add invalid priority", args: []string{"question", "add", "--question", "Question", "--priority", "urgent"}},
		{name: "add invalid task", args: []string{"question", "add", "--question", "Question", "--task", "not-a-task"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := execute(t, Deps{}, tt.args...)
			if !errors.Is(err, core.ErrInvalidInput) {
				t.Fatalf("Execute() error = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestQuestionErrorPropagates(t *testing.T) {
	deps := Deps{
		Questions: QuestionDeps{
			Resolve: func(_ context.Context, _ question.ResolveInput) (question.Resolution, error) {
				return question.Resolution{}, core.ErrNotFound
			},
		},
	}

	_, _, err := execute(t, deps, "question", "resolve", "Q-1", "--decision", "Decision")
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Execute() error = %v, want ErrNotFound", err)
	}
}
