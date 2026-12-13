package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/albetnov/dyad/internal/document"
)

var requiredIgnorePatterns = []string{
	"/local/", "/cache/", "/index/", "/tmp/",
	"*.db", "*.sqlite", "*.sqlite-*", "*.log", "*.tmp",
}

func validateIgnorePolicy(root string) []document.Diagnostic {
	const name = ".dyad/.gitignore"
	raw, err := readRegular(filepath.Join(root, ".dyad", ".gitignore"))
	if errors.Is(err, os.ErrNotExist) {
		return []document.Diagnostic{diag("workspace_missing", name, "error", "workspace ignore policy is missing", "Restore .dyad/.gitignore with the v1 local-state patterns.")}
	}
	if err != nil {
		return []document.Diagnostic{diagForRead(name, err)}
	}
	if !utf8.Valid(raw) {
		return []document.Diagnostic{diag("invalid_utf8", name, "error", "workspace ignore policy is not valid UTF-8", "Save .dyad/.gitignore as UTF-8.")}
	}
	lines := make(map[string]bool)
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			lines[line] = true
		}
	}
	var diagnostics []document.Diagnostic
	for _, pattern := range requiredIgnorePatterns {
		if !lines[pattern] {
			diagnostics = append(diagnostics, diag("ignore_policy_invalid", name, "error", "workspace ignore policy is missing required local-state pattern "+pattern, "Restore the default v1 ignore patterns without ignoring durable workspace documents."))
		}
	}
	return diagnostics
}

// ignoreChecker memoizes Git ignore verdicts for one workspace read,
// optionally prefetched in a single batched check-ignore call. Without
// batching, validation spawned one git subprocess per document and per
// artifact reference, which dominated wall time at a few hundred
// documents (387ms -> 71ms on a 414-document workspace).
type ignoreChecker struct {
	git   Git
	root  string
	cache map[string]bool
}

func newIgnoreChecker(git Git, root string) *ignoreChecker {
	return &ignoreChecker{git: git, root: root, cache: map[string]bool{}}
}

type batchIgnorer interface {
	Ignored(context.Context, string, []string) (map[string]bool, error)
}

// Prefetch resolves every not-yet-cached path with one batch call when the
// Git adapter supports it, falling back to per-path calls otherwise.
func (c *ignoreChecker) Prefetch(ctx context.Context, paths []string) {
	seen := map[string]bool{}
	var missing []string
	for _, path := range paths {
		if _, cached := c.cache[path]; cached || seen[path] {
			continue
		}
		seen[path] = true
		missing = append(missing, path)
	}
	if len(missing) == 0 {
		return
	}
	if batch, ok := c.git.(batchIgnorer); ok {
		if ignoredPaths, err := batch.Ignored(ctx, c.root, missing); err == nil {
			for _, path := range missing {
				c.cache[path] = ignoredPaths[path]
			}
			return
		}
	}
	for _, path := range missing {
		if ignored, err := c.git.IsIgnored(ctx, c.root, path); err == nil {
			c.cache[path] = ignored
		}
	}
}

// IsIgnored returns the cached verdict for path, resolving it on demand.
func (c *ignoreChecker) IsIgnored(ctx context.Context, path string) (bool, error) {
	if c == nil {
		return false, nil
	}
	if ignored, cached := c.cache[path]; cached {
		return ignored, nil
	}
	ignored, err := c.git.IsIgnored(ctx, c.root, path)
	if err == nil {
		c.cache[path] = ignored
	}
	return ignored, err
}

func (s *Service) validateDocumentTracking(ctx context.Context, root string, docs []document.Document, checker *ignoreChecker, extraPaths ...[]string) []document.Diagnostic {
	paths := make([]string, 0, len(docs)+1)
	paths = append(paths, ".dyad/.gitignore")
	for _, doc := range docs {
		paths = append(paths, doc.Path)
	}
	for _, group := range extraPaths {
		paths = append(paths, group...)
	}
	checker.Prefetch(ctx, paths)
	var diagnostics []document.Diagnostic
	for _, path := range paths {
		ignored, err := checker.IsIgnored(ctx, path)
		if err != nil {
			diagnostics = append(diagnostics, diag("filesystem_unavailable", path, "error", "could not determine Git tracking policy: "+err.Error(), "Restore Git access and retry validation."))
		} else if ignored {
			diagnostics = append(diagnostics, diag("workspace_ignored", path, "error", "durable workspace document is ignored by Git", "Review repository and global ignore rules so durable knowledge can travel with a clone."))
		}
	}
	return diagnostics
}
