// Package pathscope normalizes and compares project-relative path scopes.
package pathscope

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/gobwas/glob"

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

// NormalizeFile converts an agent-supplied file path into a clean,
// project-relative, forward-slash path. Absolute paths must resolve inside
// projectRoot. The comparison is lexical; it does not read the filesystem, so a
// path may be normalized before it exists.
func NormalizeFile(projectRoot, file string) (string, error) {
	root := strings.TrimSpace(projectRoot)
	value := strings.TrimSpace(file)
	if root == "" {
		return "", fmt.Errorf("%w: project root is required", core.ErrInvalidInput)
	}
	if value == "" {
		return "", fmt.Errorf("%w: file path is required", core.ErrInvalidInput)
	}

	value = strings.ReplaceAll(value, "\\", "/")
	if isWindowsAbsPath(value) {
		return "", fmt.Errorf("%w: file path must not be absolute: %q", core.ErrInvalidInput, file)
	}

	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve project root: %w", err)
	}

	var relative string
	if path.IsAbs(value) {
		relative, err = filepath.Rel(rootAbs, filepath.Clean(filepath.FromSlash(value)))
		if err != nil {
			return "", fmt.Errorf("%w: file path %q is not inside the project: %w", core.ErrInvalidInput, file, err)
		}
	} else {
		relative = path.Clean(value)
	}

	relative = strings.TrimPrefix(filepath.ToSlash(relative), "./")
	if relative == "" || relative == "." {
		return "", fmt.Errorf("%w: file path must name a file inside the project", core.ErrInvalidInput)
	}
	if relative == ".." || strings.HasPrefix(relative, "../") || path.IsAbs(relative) {
		return "", fmt.Errorf("%w: file path %q escapes the project root", core.ErrInvalidInput, file)
	}
	for _, part := range strings.Split(relative, "/") {
		if part == ".." {
			return "", fmt.Errorf("%w: file path %q escapes the project root", core.ErrInvalidInput, file)
		}
	}
	return relative, nil
}

// Match reports whether a normalized project-relative file path matches a path
// scope. Patterns use slash separators; * and ? never cross a directory, and
// ** matches any number of directories.
func Match(pattern, file string) bool {
	pattern = strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(pattern), "\\", "/"), "./")
	file = strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(file), "\\", "/"), "./")
	if pattern == "" || file == "" || path.IsAbs(pattern) || path.IsAbs(file) {
		return false
	}
	if escapesRoot(pattern) || escapesRoot(file) {
		return false
	}
	if !hasMeta(pattern) {
		return pattern == file
	}

	return globMatches(pattern, file)
}

// maxGlobVariants bounds how many globstar removal variants one match may try.
const maxGlobVariants = 64

// globMatches tries the pattern as written and with globstar segments removed.
// This gives ** zero-or-more directory semantics for patterns such as
// src/**/*.go, which also has to match src/main.go.
func globMatches(pattern, file string) bool {
	attempts := 0
	var walk func(string) bool
	walk = func(candidate string) bool {
		attempts++
		if attempts > maxGlobVariants {
			return false
		}
		if matchGlob(candidate, file) {
			return true
		}
		for index := 0; index+3 <= len(candidate); index++ {
			if candidate[index:index+3] != "**/" {
				continue
			}
			if walk(candidate[:index] + candidate[index+3:]) {
				return true
			}
		}
		return false
	}
	return walk(pattern)
}

func matchGlob(pattern, file string) bool {
	matcher, err := glob.Compile(pattern, '/')
	if err != nil {
		return false
	}
	return matcher.Match(file)
}

// MatchesAny reports whether a normalized file path matches any scope.
func MatchesAny(scopes []string, file string) bool {
	for _, scope := range scopes {
		if Match(scope, file) {
			return true
		}
	}
	return false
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
		return Match(b, a)
	case !bPattern:
		return Match(a, b)
	default:
		return prefixBoundary(literalPrefix(a), literalPrefix(b)) ||
			prefixBoundary(literalPrefix(b), literalPrefix(a))
	}
}

func hasMeta(scope string) bool {
	return strings.ContainsAny(scope, "*?[{")
}

func escapesRoot(value string) bool {
	for _, part := range strings.Split(value, "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

func literalPrefix(scope string) string {
	if index := strings.IndexAny(scope, "*?[{"); index >= 0 {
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
