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
