// Command releasecheck verifies a committed Dyad release plan before tagging.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/workspace"
)

type git struct{}

func (git) TopLevel(ctx context.Context, path string) (string, error) {
	output, err := exec.CommandContext(ctx, "git", "-C", path, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("discover Git repository: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}
func (git) IsIgnored(ctx context.Context, root, path string) (bool, error) {
	err := exec.CommandContext(ctx, "git", "-C", root, "check-ignore", "--no-index", "-q", "--", path).Run()
	if err == nil {
		return true, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil
	}
	return false, err
}

func findRelease(snapshot workspace.Snapshot, tag string) (string, error) {
	if !snapshot.Report.Valid {
		var details []string
		for _, d := range snapshot.Report.Diagnostics {
			if d.Severity == document.SeverityError {
				details = append(details, fmt.Sprintf("%s: %s", d.Path, d.Message))
			}
		}
		return "", fmt.Errorf("Dyad workspace is invalid: %s", strings.Join(details, "; "))
	}
	var matches []document.Document
	for _, doc := range snapshot.Documents {
		if doc.Kind == document.KindRelease && doc.Fields["version_tag"] == tag {
			matches = append(matches, doc)
		}
	}
	if len(matches) != 1 {
		return "", fmt.Errorf("expected exactly one Dyad release document for %s; found %d", tag, len(matches))
	}
	doc := matches[0]
	if doc.Fields["status"] != "planned" {
		return "", fmt.Errorf("release %s must have planned status", doc.Path)
	}
	if gitTag, _ := doc.Fields["git_tag"].(string); gitTag != "" && gitTag != tag {
		return "", fmt.Errorf("release %s has a different git_tag", doc.Path)
	}
	if commit, _ := doc.Fields["git_commit"].(string); commit != "" {
		return "", fmt.Errorf("release %s must leave git_commit empty until after tagging", doc.Path)
	}
	return doc.Path, nil
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: releasecheck VERSION_TAG")
		os.Exit(2)
	}
	snapshot, err := workspace.NewService(git{}).Read(context.Background(), ".")
	if err == nil {
		var path string
		path, err = findRelease(snapshot, os.Args[1])
		if err == nil {
			fmt.Println(path)
			return
		}
	}
	fmt.Fprintln(os.Stderr, "release check:", err)
	os.Exit(1)
}
