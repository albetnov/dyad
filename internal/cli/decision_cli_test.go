package cli

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/workflow"
)

var decisionTestNow = time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)

func sampleDecision() decision.Decision {
	supersededBy := core.DecisionID(2)
	supersededByNumber := core.DecisionNumber(2)
	return decision.Decision{
		ID:                 core.DecisionID(1),
		ProjectID:          core.ProjectID(1),
		Number:             core.DecisionNumber(1),
		Title:              "Use SQLite",
		Context:            "Local-first",
		OptionsConsidered:  []string{"Postgres", "DuckDB"},
		Decision:           "Use embedded SQLite",
		Consequences:       "No server",
		PathScopes:         []string{"internal/store/**"},
		Status:             decision.StatusSuperseded,
		SupersededByID:     &supersededBy,
		SupersededByNumber: &supersededByNumber,
		DecidedAt:          &decisionTestNow,
		CreatedAt:          decisionTestNow,
		UpdatedAt:          decisionTestNow,
	}
}

func TestDecisionAddCommand(t *testing.T) {
	var got decision.CreateInput
	deps := Deps{
		Decisions: DecisionDeps{
			Create: func(_ context.Context, input decision.CreateInput) (decision.Decision, error) {
				got = input
				return sampleDecision(), nil
			},
		},
	}

	out, _, err := execute(t, deps, "decision", "add", "--title", "Use SQLite", "--context", "Local-first",
		"--option", "Postgres", "--option", "DuckDB", "--decision", "Use embedded SQLite",
		"--consequences", "No server", "--path-scope", "internal/store/**", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.Title != "Use SQLite" || got.Decision != "Use embedded SQLite" {
		t.Fatalf("CreateInput = %+v", got)
	}
	if len(got.OptionsConsidered) != 2 || len(got.PathScopes) != 1 {
		t.Fatalf("CreateInput context = %+v", got)
	}

	var output decisionOutput
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if output.ID != "DEC-1" || output.Status != "superseded" || output.SupersededByID != "DEC-2" {
		t.Fatalf("output = %+v", output)
	}
	if len(output.OptionsConsidered) != 2 || len(output.PathScopes) != 1 {
		t.Fatalf("output context = %+v", output)
	}
}

func TestDecisionAddAcceptedAndSupersedingUsesWorkflow(t *testing.T) {
	var got workflow.RecordDecisionInput
	deps := Deps{
		Decisions: DecisionDeps{Record: func(_ context.Context, input workflow.RecordDecisionInput) (decision.Decision, error) {
			got = input
			return sampleDecision(), nil
		}},
		Resolve: ResolveDeps{Decision: func(_ context.Context, n core.DecisionNumber) (core.DecisionID, error) {
			return core.DecisionID(n), nil
		}},
	}
	_, _, err := execute(t, deps, "decision", "add", "--title", "Replacement", "--decision", "Use v2", "--status", "accepted", "--supersedes", "DEC-7", "--request-id", "decision-7")
	if err != nil {
		t.Fatal(err)
	}
	if got.RequestID != "decision-7" || got.Status != decision.StatusAccepted || got.SupersedesID == nil || *got.SupersedesID != 7 || got.Create.Title != "Replacement" {
		t.Fatalf("record decision input = %+v", got)
	}
}

func TestDecisionListCommand(t *testing.T) {
	var got decision.ListInput
	deps := Deps{
		Decisions: DecisionDeps{
			List: func(_ context.Context, input decision.ListInput) ([]decision.Decision, error) {
				got = input
				return []decision.Decision{sampleDecision()}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "decision", "list", "--status", "superseded", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if got.Status == nil || *got.Status != decision.StatusSuperseded {
		t.Fatalf("status = %v", got.Status)
	}

	var outputs []decisionOutput
	if err := json.Unmarshal([]byte(out), &outputs); err != nil {
		t.Fatalf("decode JSON %q: %v", out, err)
	}
	if len(outputs) != 1 || outputs[0].ID != "DEC-1" {
		t.Fatalf("outputs = %+v", outputs)
	}
}

func TestDecisionListHumanOutput(t *testing.T) {
	deps := Deps{
		Decisions: DecisionDeps{
			List: func(_ context.Context, _ decision.ListInput) ([]decision.Decision, error) {
				return []decision.Decision{sampleDecision()}, nil
			},
		},
	}

	out, _, err := execute(t, deps, "decision", "list")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	for _, want := range []string{"ID", "STATUS", "PATH SCOPES", "TITLE", "DEC-1", "superseded", "Use SQLite"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output %q missing %q", out, want)
		}
	}
}

func TestDecisionShowCommand(t *testing.T) {
	var gotID core.DecisionID
	deps := Deps{
		Decisions: DecisionDeps{
			Get: func(_ context.Context, id core.DecisionID) (decision.Decision, error) {
				gotID = id
				return sampleDecision(), nil
			},
		},
	}

	out, _, err := execute(t, deps, "decision", "show", "DEC-1")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if gotID != 1 {
		t.Fatalf("Get ID = %v, want 1", gotID)
	}
	for _, want := range []string{"DEC-1", "Use SQLite", "Context: Local-first", "Options considered:", "Decision: Use embedded SQLite", "Superseded by: DEC-2"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output %q missing %q", out, want)
		}
	}
}

func TestDecisionLifecycleCommands(t *testing.T) {
	var (
		acceptedID  core.DecisionID
		rejectedID  core.DecisionID
		superseded  core.DecisionID
		replacement core.DecisionID
	)
	deps := Deps{
		Decisions: DecisionDeps{
			Accept: func(_ context.Context, id core.DecisionID) (decision.Decision, error) {
				acceptedID = id
				return sampleDecision(), nil
			},
			Reject: func(_ context.Context, id core.DecisionID) (decision.Decision, error) {
				rejectedID = id
				return sampleDecision(), nil
			},
			Supersede: func(_ context.Context, id, by core.DecisionID) (decision.Decision, error) {
				superseded = id
				replacement = by
				return sampleDecision(), nil
			},
		},
	}

	if _, _, err := execute(t, deps, "decision", "accept", "DEC-1"); err != nil {
		t.Fatalf("accept error = %v", err)
	}
	if _, _, err := execute(t, deps, "decision", "reject", "DEC-2"); err != nil {
		t.Fatalf("reject error = %v", err)
	}
	if _, _, err := execute(t, deps, "decision", "supersede", "DEC-3", "--by", "DEC-4"); err != nil {
		t.Fatalf("supersede error = %v", err)
	}
	if acceptedID != 1 || rejectedID != 2 || superseded != 3 || replacement != 4 {
		t.Fatalf("IDs = accept %v reject %v supersede %v by %v", acceptedID, rejectedID, superseded, replacement)
	}
}

func TestDecisionValidation(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "show invalid id", args: []string{"decision", "show", "TSK-1"}},
		{name: "supersede missing by", args: []string{"decision", "supersede", "DEC-1"}},
		{name: "list invalid status", args: []string{"decision", "list", "--status", "unknown"}},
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

func TestDecisionErrorPropagates(t *testing.T) {
	deps := Deps{
		Decisions: DecisionDeps{
			Get: func(_ context.Context, _ core.DecisionID) (decision.Decision, error) {
				return decision.Decision{}, core.ErrNotFound
			},
		},
	}

	_, _, err := execute(t, deps, "decision", "show", "DEC-1")
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Execute() error = %v, want ErrNotFound", err)
	}
}
