package task

import (
	"errors"
	"testing"

	"github.com/albetnov/dyad/internal/core"
)

func TestParseStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    Status
		wantErr bool
	}{
		{name: "unassigned", input: "unassigned", want: StatusUnassigned},
		{name: "in progress", input: "in_progress", want: StatusInProgress},
		{name: "mixed case", input: " In_Progress ", want: StatusInProgress},
		{name: "awaiting review", input: "awaiting_review", want: StatusAwaitingReview},
		{name: "blocked", input: "blocked", want: StatusBlocked},
		{name: "done", input: "done", want: StatusDone},
		{name: "cancelled", input: "cancelled", want: StatusCancelled},
		{name: "invalid", input: "finished", wantErr: true},
		{name: "empty", input: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseStatus(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseStatus(%q) error = nil, want error", tt.input)
				}
				if !errors.Is(err, core.ErrInvalidInput) {
					t.Fatalf("ParseStatus(%q) error = %v, want ErrInvalidInput", tt.input, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseStatus(%q) error = %v", tt.input, err)
			}
			if got != tt.want {
				t.Fatalf("ParseStatus(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestCanTransition(t *testing.T) {
	t.Parallel()

	tests := []struct {
		from Status
		to   Status
		want bool
	}{
		{StatusUnassigned, StatusInProgress, false},
		{StatusUnassigned, StatusCancelled, true},
		{StatusUnassigned, StatusDone, false},
		{StatusInProgress, StatusAwaitingReview, true},
		{StatusInProgress, StatusBlocked, true},
		{StatusInProgress, StatusDone, true},
		{StatusInProgress, StatusCancelled, true},
		{StatusInProgress, StatusInProgress, false},
		{StatusAwaitingReview, StatusInProgress, true},
		{StatusAwaitingReview, StatusBlocked, true},
		{StatusAwaitingReview, StatusDone, true},
		{StatusAwaitingReview, StatusCancelled, true},
		{StatusBlocked, StatusInProgress, true},
		{StatusBlocked, StatusCancelled, true},
		{StatusBlocked, StatusAwaitingReview, false},
		{StatusDone, StatusInProgress, false},
		{StatusCancelled, StatusInProgress, false},
	}

	for _, tt := range tests {
		if got := CanTransition(tt.from, tt.to); got != tt.want {
			t.Errorf("CanTransition(%q, %q) = %v, want %v", tt.from, tt.to, got, tt.want)
		}
	}
}
