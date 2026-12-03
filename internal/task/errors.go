package task

import (
	"fmt"

	"github.com/albetnov/dyad/internal/core"
)

// TransitionError reports a forbidden task status transition.
type TransitionError struct {
	Current Status
	Target  Status
}

func (e *TransitionError) Error() string {
	if e.Current == StatusDone && !IsTerminal(e.Target) {
		return fmt.Sprintf("%s: task is done; use reopen_task with a reason to resume it", core.ErrInvalidTransition)
	}
	return fmt.Sprintf("%s: %s -> %s", core.ErrInvalidTransition, e.Current, e.Target)
}

func (e *TransitionError) Unwrap() error { return core.ErrInvalidTransition }

// UnmetCriterionError identifies an acceptance criterion blocking completion.
type UnmetCriterionError struct{ Criterion string }

func (e *UnmetCriterionError) Error() string {
	return fmt.Sprintf("%s: %s", core.ErrUnmetCriteria, e.Criterion)
}

func (e *UnmetCriterionError) Unwrap() error { return core.ErrUnmetCriteria }
