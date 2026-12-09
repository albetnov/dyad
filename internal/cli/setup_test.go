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
	t.Setenv("XDG_STATE_HOME", t.TempDir())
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
	if code := Execute(t.Context(), []string{"setup", root, "--agent", "cursor", "--yes", "--confirm-no-prior-workers"}, &out, &errOut); code != 0 {
		t.Fatalf("setup exit=%d stderr=%s", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"validate", root}, &out, &errOut); code != 0 {
		t.Fatalf("validation exit=%d stderr=%s stdout=%s", code, errOut.String(), out.String())
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"setup", "update", root, "--agent", "cursor"}, &out, &errOut); code != 0 {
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

func TestSetupMCPFocusedCLIIsWriteFreeOnDryRunAndRepeatable(t *testing.T) {
	root := initGitRepo(t)
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"setup", "mcp", root, "--agent", "cursor", "--dry-run", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("preview exit=%d stderr=%s", code, errOut.String())
	}
	var preview struct {
		DryRun  bool `json:"dry_run"`
		Actions []struct {
			Client string `json:"client"`
			Action string `json:"action"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(out.Bytes(), &preview); err != nil || !preview.DryRun || len(preview.Actions) != 1 || preview.Actions[0].Client != "cursor" || preview.Actions[0].Action != "create" {
		t.Fatalf("preview=%s error=%v", out.String(), err)
	}
	config := filepath.Join(root, ".cursor", "mcp.json")
	if _, err := os.Stat(config); !os.IsNotExist(err) {
		t.Fatalf("dry run wrote MCP config: %v", err)
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"setup", "mcp", root, "--agent", "cursor", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("apply exit=%d stderr=%s", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"setup", "mcp", root, "--agent", "cursor", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("repeat exit=%d stderr=%s", code, errOut.String())
	}
	var repeat struct {
		Actions []struct {
			Action string `json:"action"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(out.Bytes(), &repeat); err != nil || repeat.Actions[0].Action != "unchanged" {
		t.Fatalf("repeat=%s error=%v", out.String(), err)
	}
}

func TestSetupMCPNativeCLIPreviewDoesNotWrite(t *testing.T) {
	root := initGitRepo(t)
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"setup", "mcp", root, "--agent", "opencode", "--dry-run", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("preview exit=%d stderr=%s", code, errOut.String())
	}
	config := filepath.Join(root, "opencode.json")
	if _, err := os.Stat(config); !os.IsNotExist(err) {
		t.Fatalf("native CLI preview wrote config: %v", err)
	}
	var preview struct {
		Actions []struct {
			Action string `json:"action"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(out.Bytes(), &preview); err != nil || len(preview.Actions) != 1 || (preview.Actions[0].Action != "unavailable" && preview.Actions[0].Action != "verify_on_apply") {
		t.Fatalf("native CLI preview did not disclose verification status: %s err=%v", out.String(), err)
	}
}

func TestSetupUpdateCreatesMCPEntryForSelectedClient(t *testing.T) {
	root := initGitRepo(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"setup", root, "--yes", "--agent", "cursor", "--confirm-no-prior-workers"}, &out, &errOut); code != 0 {
		t.Fatalf("initial setup exit=%d stderr=%s", code, errOut.String())
	}
	config := filepath.Join(root, ".cursor", "mcp.json")
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"setup", "update", root, "--agent", "cursor"}, &out, &errOut); code != 0 {
		t.Fatalf("update exit=%d stderr=%s", code, errOut.String())
	}
	data, err := os.ReadFile(config)
	if err != nil || !strings.Contains(string(data), `"dyad_workspace"`) {
		t.Fatalf("setup update did not configure MCP: %s err=%v", data, err)
	}
}
