package task

import (
	"fmt"
	"strings"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/pathscope"
)

func normalizePathScopes(values []string) ([]string, error) {
	return pathscope.Normalize(values)
}

func normalizeAcceptanceCriteria(values []AcceptanceCriterion) ([]AcceptanceCriterion, error) {
	if len(values) == 0 {
		return nil, nil
	}

	normalized := make([]AcceptanceCriterion, 0, len(values))
	for _, value := range values {
		text := strings.TrimSpace(value.Text)
		if text == "" {
			return nil, fmt.Errorf("%w: acceptance criterion text is required", core.ErrInvalidInput)
		}
		normalized = append(normalized, AcceptanceCriterion{
			Text:      text,
			Satisfied: value.Satisfied,
		})
	}
	return normalized, nil
}
