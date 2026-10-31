package task

import (
	"fmt"
	"strings"

	"github.com/albetnov/dyad/internal/core"
)

// Status is a task's lifecycle state.
type Status string

const (
	StatusUnassigned     Status = "unassigned"
	StatusInProgress     Status = "in_progress"
	StatusAwaitingReview Status = "awaiting_review"
	StatusBlocked        Status = "blocked"
	StatusDone           Status = "done"
	StatusCancelled      Status = "cancelled"
)

// String returns the persisted status value.
func (s Status) String() string {
	return string(s)
}

// Valid reports whether s is a known task status.
func (s Status) Valid() bool {
	switch s {
	case StatusUnassigned, StatusInProgress, StatusAwaitingReview, StatusBlocked, StatusDone, StatusCancelled:
		return true
	default:
		return false
	}
}

// ParseStatus parses a case-insensitive status value.
func ParseStatus(value string) (Status, error) {
	status := Status(strings.ToLower(strings.TrimSpace(value)))
	if !status.Valid() {
		return "", fmt.Errorf("%w: invalid status %q", core.ErrInvalidInput, value)
	}
	return status, nil
}

// IsTerminal reports whether s ends a task's lifecycle.
func IsTerminal(s Status) bool {
	return s == StatusDone || s == StatusCancelled
}

// CanTransition reports whether a status change is allowed by the domain.
// Claiming an unassigned task is handled by Service.Claim, not by a direct
// unassigned -> in_progress transition.
func CanTransition(from, to Status) bool {
	switch from {
	case StatusUnassigned:
		return to == StatusCancelled
	case StatusInProgress:
		switch to {
		case StatusAwaitingReview, StatusBlocked, StatusDone, StatusCancelled:
			return true
		}
	case StatusAwaitingReview:
		switch to {
		case StatusInProgress, StatusBlocked, StatusDone, StatusCancelled:
			return true
		}
	case StatusBlocked:
		switch to {
		case StatusInProgress, StatusCancelled:
			return true
		}
	case StatusDone, StatusCancelled:
		return false
	}
	return false
}
