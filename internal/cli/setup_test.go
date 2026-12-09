package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupCommandPreviewAndApply(t *testing.T) {
	root := initGitRepo(t)
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"setup", root, "--dry-run", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("preview exit=%d stderr=%s", code, errOut.String())
	}
	var preview struct {
		DryRun  bool `json:"dry_run"`
		Actions []struct {
			Path string `json:"path"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(out.Bytes(), &preview); err != nil || !preview.DryRun || len(preview.Actions) == 0 {
		t.Fatalf("preview=%s error=%v", out.String(), err)
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad")); !os.IsNotExist(err) {
		t.Fatalf("preview wrote workspace: %v", err)
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"setup", root}, &out, &errOut); code == 0 || !strings.Contains(errOut.String(), "--yes") {
		t.Fatalf("non-interactive setup exit=%d stderr=%s", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"setup", root, "--yes"}, &out, &errOut); code != 0 {
		t.Fatalf("setup exit=%d stderr=%s", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"validate", root}, &out, &errOut); code != 0 {
		t.Fatalf("validation exit=%d stderr=%s stdout=%s", code, errOut.String(), out.String())
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"setup", "update", root}, &out, &errOut); code != 0 {
		t.Fatalf("update exit=%d stderr=%s", code, errOut.String())
	}
}

func TestSetupFocusedCommands(t *testing.T) {
	root := initGitRepo(t)
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"setup", "skills", root}, &out, &errOut); code != 0 {
		t.Fatalf("skills exit=%d stderr=%s", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(root, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatalf("skills created instructions: %v", err)
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"setup", "instructions", root}, &out, &errOut); code != 0 {
		t.Fatalf("instructions exit=%d stderr=%s", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(root, "AGENTS.md")); err != nil {
		t.Fatalf("instructions missing: %v", err)
	}
}
