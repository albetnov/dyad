package question

import (
	"fmt"
	"strings"

	"github.com/albetnov/dyad/internal/core"
)

// Status is a question's lifecycle state.
type Status string

const (
	StatusOpen     Status = "open"
	StatusResolved Status = "resolved"
)

// String returns the persisted status value.
func (s Status) String() string {
	return string(s)
}

// Valid reports whether s is a known question status.
func (s Status) Valid() bool {
	return s == StatusOpen || s == StatusResolved
}

// ParseStatus parses a case-insensitive status value.
func ParseStatus(value string) (Status, error) {
	status := Status(strings.ToLower(strings.TrimSpace(value)))
	if !status.Valid() {
		return "", fmt.Errorf("%w: invalid question status %q", core.ErrInvalidInput, value)
	}
	return status, nil
}

// Priority is a question's urgency.
type Priority string

const (
	PriorityLow      Priority = "low"
	PriorityMedium   Priority = "medium"
	PriorityHigh     Priority = "high"
	PriorityCritical Priority = "critical"
)

// String returns the persisted priority value.
func (p Priority) String() string {
	return string(p)
}

// Valid reports whether p is a known priority.
func (p Priority) Valid() bool {
	switch p {
	case PriorityLow, PriorityMedium, PriorityHigh, PriorityCritical:
		return true
	default:
		return false
	}
}

// ParsePriority parses a case-insensitive priority value.
func ParsePriority(value string) (Priority, error) {
	priority := Priority(strings.ToLower(strings.TrimSpace(value)))
	if !priority.Valid() {
		return "", fmt.Errorf("%w: invalid question priority %q", core.ErrInvalidInput, value)
	}
	return priority, nil
}
