// Package pathscope normalizes and compares project-relative path scopes.
package pathscope

import (
	"fmt"
	"path"
	"strings"

	"github.com/albetnov/dyad/internal/core"
)

// Normalize trims, normalizes, deduplicates, and validates path scopes.
func Normalize(values []string) ([]string, error) {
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

// Overlaps reports whether two sets of path scopes could refer to the same
// project path. The comparison is deliberately conservative: it favors false
// positives over missing relevant context.
func Overlaps(left, right []string) bool {
	if len(left) == 0 || len(right) == 0 {
		return false
	}
	for _, a := range left {
		for _, b := range right {
			if overlaps(a, b) {
				return true
			}
		}
	}
	return false
}

func overlaps(a, b string) bool {
	if a == b {
		return true
	}

	aPattern := hasMeta(a)
	bPattern := hasMeta(b)
	switch {
	case !aPattern && !bPattern:
		return prefixBoundary(a, b) || prefixBoundary(b, a)
	case !aPattern:
		matched, err := path.Match(b, a)
		return err == nil && matched
	case !bPattern:
		matched, err := path.Match(a, b)
		return err == nil && matched
	default:
		return prefixBoundary(literalPrefix(a), literalPrefix(b)) ||
			prefixBoundary(literalPrefix(b), literalPrefix(a))
	}
}

func hasMeta(scope string) bool {
	return strings.ContainsAny(scope, "*?[")
}

func literalPrefix(scope string) string {
	if index := strings.IndexAny(scope, "*?["); index >= 0 {
		return scope[:index]
	}
	return scope
}

func prefixBoundary(long, short string) bool {
	if short == "" {
		return true
	}
	if !strings.HasPrefix(long, short) {
		return false
	}
	if len(long) == len(short) || strings.HasSuffix(short, "/") {
		return true
	}
	return long[len(short)] == '/'
}

func isWindowsAbsPath(value string) bool {
	return len(value) >= 2 && value[1] == ':'
}
