package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// NormalizePath resolves path to an absolute, clean path. If path points to a
// file, its directory is used. Existing symlinks are resolved.
func NormalizePath(path string) (string, error) {
	if path == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", fmt.Errorf("get working directory: %w", err)
		}
		path = cwd
	}

	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve absolute path: %w", err)
	}
	abs = filepath.Clean(abs)

	if info, err := os.Stat(abs); err == nil && !info.IsDir() {
		abs = filepath.Dir(abs)
	}

	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = filepath.Clean(resolved)
	}

	return abs, nil
}

// FindRoot returns the Git repository root containing path, or the normalized
// path itself when no Git root exists.
func FindRoot(path string) (string, error) {
	abs, err := NormalizePath(path)
	if err != nil {
		return "", err
	}

	current := abs
	for {
		_, err := os.Stat(filepath.Join(current, ".git"))
		switch {
		case err == nil:
			return current, nil
		case !errors.Is(err, os.ErrNotExist):
			return "", fmt.Errorf("inspect %s: %w", current, err)
		}

		parent := filepath.Dir(current)
		if parent == current {
			return abs, nil
		}
		current = parent
	}
}

// DefaultName derives a human-readable project name from its root path.
func DefaultName(rootPath string) string {
	name := filepath.Base(rootPath)
	switch name {
	case "", ".", string(filepath.Separator):
		return "project"
	default:
		return name
	}
}
