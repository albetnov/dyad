package core

import (
	"errors"
	"testing"
)

func TestTaskIDString(t *testing.T) {
	t.Parallel()

	if got := TaskID(7).String(); got != "TSK-7" {
		t.Fatalf("TaskID(7).String() = %q, want %q", got, "TSK-7")
	}
}

func TestParseTaskID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    TaskID
		wantErr bool
	}{
		{name: "prefixed", input: "TSK-12", want: 12},
		{name: "lowercase prefix", input: "tsk-12", want: 12},
		{name: "raw number", input: "12", want: 12},
		{name: "whitespace", input: "  TSK-12  ", want: 12},
		{name: "zero", input: "TSK-0", wantErr: true},
		{name: "negative", input: "TSK--1", wantErr: true},
		{name: "missing number", input: "TSK-", wantErr: true},
		{name: "not a number", input: "TSK-abc", wantErr: true},
		{name: "wrong prefix", input: "PROJ-1", wantErr: true},
		{name: "empty", input: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseTaskID(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseTaskID(%q) error = nil, want error", tt.input)
				}
				if !errors.Is(err, ErrInvalidInput) {
					t.Fatalf("ParseTaskID(%q) error = %v, want ErrInvalidInput", tt.input, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseTaskID(%q) error = %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("ParseTaskID(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestDecisionID(t *testing.T) {
	t.Parallel()

	if got := DecisionID(7).String(); got != "DEC-7" {
		t.Fatalf("DecisionID(7).String() = %q, want %q", got, "DEC-7")
	}
	got, err := ParseDecisionID("dec-12")
	if err != nil {
		t.Fatalf("ParseDecisionID() error = %v", err)
	}
	if got != 12 {
		t.Fatalf("ParseDecisionID() = %v, want 12", got)
	}
	if _, err := ParseDecisionID("TSK-1"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("ParseDecisionID(TSK-1) error = %v, want ErrInvalidInput", err)
	}
}

func TestQuestionID(t *testing.T) {
	t.Parallel()

	if got := QuestionID(4).String(); got != "Q-4" {
		t.Fatalf("QuestionID(4).String() = %q, want %q", got, "Q-4")
	}
	got, err := ParseQuestionID("q-12")
	if err != nil {
		t.Fatalf("ParseQuestionID() error = %v", err)
	}
	if got != 12 {
		t.Fatalf("ParseQuestionID() = %v, want 12", got)
	}
	if _, err := ParseQuestionID("DEC-1"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("ParseQuestionID(DEC-1) error = %v, want ErrInvalidInput", err)
	}
}

func TestParseProjectID(t *testing.T) {
	t.Parallel()

	got, err := ParseProjectID("PROJ-3")
	if err != nil {
		t.Fatalf("ParseProjectID() error = %v", err)
	}
	if got != 3 {
		t.Fatalf("ParseProjectID() = %v, want 3", got)
	}
	if got.String() != "PROJ-3" {
		t.Fatalf("ProjectID(3).String() = %q, want %q", got.String(), "PROJ-3")
	}
}
