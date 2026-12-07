package previewcli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

type gitCLI struct{}

func (gitCLI) TopLevel(ctx context.Context, path string) (string, error) {
	output, err := exec.CommandContext(ctx, "git", "-C", path, "rev-parse", "--show-toplevel").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git rev-parse failed: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}

func (gitCLI) GitDir(ctx context.Context, path string) (string, error) {
	return gitPath(ctx, path, "--absolute-git-dir")
}

func (gitCLI) GitCommonDir(ctx context.Context, path string) (string, error) {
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

func (gitCLI) IsIgnored(ctx context.Context, root, path string) (bool, error) {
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
