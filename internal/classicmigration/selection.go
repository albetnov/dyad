package classicmigration

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// selectProjectByPath resolves symlinks before comparing path components. A
// nested registration is ambiguous rather than silently choosing an owner.
func selectProjectByPath(projects []Project, current string) ([]Project, error) {
	current, err := canonicalSelectionPath(current)
	if err != nil {
		return nil, fmt.Errorf("resolve current directory for Classic project selection: %w", err)
	}
	var matches []Project
	for _, project := range projects {
		if project.RootPath == "" {
			continue
		}
		root, err := canonicalSelectionPath(project.RootPath)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("resolve registered root for %s: %w", projectAlias(project.ID), err)
		}
		rel, err := filepath.Rel(root, current)
		if err != nil {
			continue
		}
		if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)) {
			matches = append(matches, project)
		}
	}
	if len(matches) == 0 {
		return nil, fmt.Errorf("no Classic project is registered for the current directory; use --project ID or --all")
	}
	if len(matches) > 1 {
		ids := make([]string, 0, len(matches))
		for _, project := range matches {
			ids = append(ids, projectAlias(project.ID))
		}
		return nil, fmt.Errorf("current directory matches multiple Classic projects (%s); use --project ID", strings.Join(ids, ", "))
	}
	return matches, nil
}

func canonicalSelectionPath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(absolute)
}
