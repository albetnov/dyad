package core

import "errors"

var (
	// ErrNotFound reports that a requested record does not exist.
	ErrNotFound = errors.New("not found")

	// ErrConflict reports that a state change conflicts with the current state.
	ErrConflict = errors.New("conflict")

	// ErrInvalidInput reports malformed or missing user input.
	ErrInvalidInput = errors.New("invalid input")

	// ErrInvalidTransition reports a status change that the domain forbids.
	ErrInvalidTransition = errors.New("invalid status transition")

	// ErrUnmetCriteria reports completion attempted before all acceptance criteria are satisfied.
	ErrUnmetCriteria = errors.New("unmet acceptance criteria")
)
