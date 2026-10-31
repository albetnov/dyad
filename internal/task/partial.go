package task

import (
	"fmt"
	"math"

	"github.com/albetnov/dyad/internal/core"
)

const (
	// MinPartialCompletionRatio is the lowest tracked partial completion ratio.
	MinPartialCompletionRatio = 0.1
	// MaxPartialCompletionRatio is the highest tracked partial completion ratio.
	MaxPartialCompletionRatio = 0.9
)

// ValidateCompletionRatio checks that ratio falls inside the partial delivery
// range. A ratio outside the range means the task is not partially delivered.
func ValidateCompletionRatio(ratio float64) error {
	if math.IsNaN(ratio) || ratio < MinPartialCompletionRatio || ratio > MaxPartialCompletionRatio {
		return fmt.Errorf(
			"%w: completion ratio %g must be between %g and %g",
			core.ErrInvalidInput,
			ratio,
			MinPartialCompletionRatio,
			MaxPartialCompletionRatio,
		)
	}
	return nil
}

func cloneRatio(value *float64) *float64 {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneDecisionID(value *core.DecisionID) *core.DecisionID {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}
