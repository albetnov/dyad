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

func (s *Service) validateDocumentTracking(ctx context.Context, root string, docs []document.Document, extraPaths ...[]string) []document.Diagnostic {
	paths := make([]string, 0, len(docs)+1)
	paths = append(paths, ".dyad/.gitignore")
	for _, doc := range docs {
		paths = append(paths, doc.Path)
	}
	for _, group := range extraPaths {
		paths = append(paths, group...)
	}
	var diagnostics []document.Diagnostic
	for _, path := range paths {
		ignored, err := s.git.IsIgnored(ctx, root, path)
		if err != nil {
			diagnostics = append(diagnostics, diag("filesystem_unavailable", path, "error", "could not determine Git tracking policy: "+err.Error(), "Restore Git access and retry validation."))
		} else if ignored {
			diagnostics = append(diagnostics, diag("workspace_ignored", path, "error", "durable workspace document is ignored by Git", "Review repository and global ignore rules so durable knowledge can travel with a clone."))
		}
	}
	return diagnostics
}
