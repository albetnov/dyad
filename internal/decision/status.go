package decision

import (
	"fmt"
	"strings"

	"github.com/albetnov/dyad/internal/core"
)

// Status is a decision's lifecycle state.
type Status string

const (
	StatusProposed   Status = "proposed"
	StatusAccepted   Status = "accepted"
	StatusRejected   Status = "rejected"
	StatusSuperseded Status = "superseded"
)

// String returns the persisted status value.
func (s Status) String() string {
	return string(s)
}

// Valid reports whether s is a known decision status.
func (s Status) Valid() bool {
	switch s {
	case StatusProposed, StatusAccepted, StatusRejected, StatusSuperseded:
		return true
	default:
		return false
	}
}

// ParseStatus parses a case-insensitive status value.
func ParseStatus(value string) (Status, error) {
	status := Status(strings.ToLower(strings.TrimSpace(value)))
	if !status.Valid() {
		return "", fmt.Errorf("%w: invalid decision status %q", core.ErrInvalidInput, value)
	}
	return status, nil
}

// CanTransition reports whether a lifecycle transition is allowed.
func CanTransition(from, to Status) bool {
	switch from {
	case StatusProposed:
		return to == StatusAccepted || to == StatusRejected
	case StatusAccepted:
		return to == StatusSuperseded
	default:
		return false
	}
}
