package task

import (
	"fmt"
	"path"
	"strings"

	"github.com/albetnov/dyad/internal/core"
)

func normalizePathScopes(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}

	normalized := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		scope := strings.TrimSpace(value)
		if scope == "" {
			return nil, fmt.Errorf("%w: path scope is required", core.ErrInvalidInput)
		}

		scope = strings.ReplaceAll(scope, "\\", "/")
		for strings.HasPrefix(scope, "./") {
			scope = scope[2:]
		}
		if path.IsAbs(scope) || strings.HasPrefix(scope, "~") || isWindowsAbsPath(scope) {
			return nil, fmt.Errorf("%w: path scope must be relative: %q", core.ErrInvalidInput, value)
		}
		for _, part := range strings.Split(scope, "/") {
			if part == ".." {
				return nil, fmt.Errorf("%w: path scope must not escape the project: %q", core.ErrInvalidInput, value)
			}
		}

		scope = path.Clean(scope)
		if seen[scope] {
			continue
		}
		seen[scope] = true
		normalized = append(normalized, scope)
	}
	return normalized, nil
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

func isWindowsAbsPath(value string) bool {
	return len(value) >= 2 && value[1] == ':'
}
