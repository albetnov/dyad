package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// GitCLI is the production Git adapter: it shells out to the git binary for
// repository discovery and ignore checks.
type GitCLI struct{}

// TopLevel returns the top level of the repository containing path.
func (GitCLI) TopLevel(ctx context.Context, path string) (string, error) {
	output, err := exec.CommandContext(ctx, "git", "-C", path, "rev-parse", "--show-toplevel").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git rev-parse failed: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}

// GitDir returns the absolute git dir for the repository containing path.
func (GitCLI) GitDir(ctx context.Context, path string) (string, error) {
	return gitPath(ctx, path, "--absolute-git-dir")
}

// GitCommonDir returns the absolute common git dir for the repository
// containing path.
func (GitCLI) GitCommonDir(ctx context.Context, path string) (string, error) {
	output, err := exec.CommandContext(ctx, "git", "-C", path, "rev-parse", "--path-format=absolute", "--git-common-dir").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git rev-parse --git-common-dir failed: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}

func gitPath(ctx context.Context, path, argument string) (string, error) {
	output, err := exec.CommandContext(ctx, "git", "-C", path, "rev-parse", argument).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git rev-parse %s failed: %w: %s", argument, err, strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}

// DyadChangedPaths returns repository-relative slash paths under .dyad/
// whose working-tree state differs from HEAD (including untracked files),
// as reported by git status. It is used by agent hooks to notice
// shell-mediated edits that file-edit tools never reported.
func (GitCLI) DyadChangedPaths(ctx context.Context, root string) ([]string, error) {
	output, err := exec.CommandContext(ctx, "git", "-C", root, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--", ".dyad").Output()
	if err != nil {
		return nil, fmt.Errorf("git status failed: %w", err)
	}
	return ParseStatusPorcelainZ(output), nil
}

// ParseStatusPorcelainZ parses NUL-terminated `git status --porcelain=v1 -z`
// output into the affected paths. Rename/copy records carry a second
// NUL-terminated field (the source path); both paths are returned.
func ParseStatusPorcelainZ(output []byte) []string {
	var paths []string
	fields := strings.Split(string(output), "\x00")
	for i := 0; i < len(fields); i++ {
		record := fields[i]
		if len(record) < 4 {
			continue
		}
		status := record[:2]
		paths = append(paths, filepathToSlash(record[3:]))
		if strings.ContainsAny(status, "RC") && i+1 < len(fields) {
			i++
			paths = append(paths, filepathToSlash(fields[i]))
		}
	}
	return paths
}

func filepathToSlash(path string) string {
	return strings.ReplaceAll(path, "\\", "/")
}

// Ignored reports which of paths are ignored in the repository rooted at
// root, using a single git check-ignore invocation for the whole batch.
// Paths are returned as the exact strings passed in. This matters at
// workspace scale: one subprocess per document dominates validate time.
func (GitCLI) Ignored(ctx context.Context, root string, paths []string) (map[string]bool, error) {
	ignored := make(map[string]bool)
	if len(paths) == 0 {
		return ignored, nil
	}
	args := []string{"-C", root, "check-ignore", "--no-index", "-z", "--stdin"}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Stdin = strings.NewReader(strings.Join(paths, "\x00") + "\x00")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return ignored, nil // No paths ignored.
		}
		return nil, fmt.Errorf("git check-ignore failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	for _, path := range strings.Split(stdout.String(), "\x00") {
		if path != "" {
			ignored[path] = true
		}
	}
	return ignored, nil
}

// IsIgnored reports whether path is ignored in the repository rooted at root.
func (GitCLI) IsIgnored(ctx context.Context, root, path string) (bool, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", root, "check-ignore", "--no-index", "-q", "--", path)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("git check-ignore failed: %w: %s", err, strings.TrimSpace(stderr.String()))
}
