package previewcli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/workspace"
)

func TestInitDryRunPrintsPlanWithoutWriting(t *testing.T) {
	root := initGitRepo(t)
	var out, errOut bytes.Buffer
	code := Execute(t.Context(), []string{"init", root, "--dry-run"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("exit=%d stderr=%q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "Would initialize") || !strings.Contains(out.String(), ".dyad/manifest.yaml") {
		t.Fatalf("output did not show the plan: %q", out.String())
	}
	if _, err := os.Lstat(filepath.Join(root, ".dyad")); !os.IsNotExist(err) {
		t.Fatalf("dry-run wrote workspace: %v", err)
	}
}

func TestCleanCloneValidatesWithoutOriginalLocalState(t *testing.T) {
	root := initGitRepo(t)
	var out, errOut bytes.Buffer
	code := Execute(t.Context(), []string{"init", root}, &out, &errOut)
	if code != 0 {
		t.Fatalf("init exit=%d stderr=%q", code, errOut.String())
	}
	if err := git(root, "add", ".dyad"); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "commit", "-m", "initialize Dyad workspace"); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(t.TempDir(), "clean-clone")
	if err := exec.Command("git", "clone", "--quiet", root, clone).Run(); err != nil {
		t.Fatal(err)
	}
	var reportOut, reportErr bytes.Buffer
	code = Execute(t.Context(), []string{"validate", clone, "--json"}, &reportOut, &reportErr)
	if code != 0 {
		t.Fatalf("clone validation exit=%d stderr=%q stdout=%q", code, reportErr.String(), reportOut.String())
	}
	var report workspace.Report
	if err := json.Unmarshal(reportOut.Bytes(), &report); err != nil {
		t.Fatalf("invalid JSON report: %v: %s", err, reportOut.String())
	}
	if !report.Valid || report.Documents != 2 || report.WorkspaceID == "" {
		t.Fatalf("clone did not recover durable workspace: %#v", report)
	}
}

func TestInitConflictPreservesExistingFiles(t *testing.T) {
	root := initGitRepo(t)
	dir := filepath.Join(root, ".dyad")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "private.txt")
	const content = "keep this data\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"init", root}, &out, &errOut); code != 2 {
		t.Fatalf("exit = %d, stderr=%q", code, errOut.String())
	}
	actual, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(actual) != content {
		t.Fatalf("existing content changed to %q", actual)
	}
}

func TestInitConflictHasMachineReadableDiagnostic(t *testing.T) {
	root := initGitRepo(t)
	if err := os.Mkdir(filepath.Join(root, ".dyad"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".dyad", "notes.txt"), []byte("preserve"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	code := Execute(t.Context(), []string{"init", root, "--json"}, &out, &errOut)
	if code != 2 || errOut.Len() != 0 {
		t.Fatalf("exit=%d stderr=%q", code, errOut.String())
	}
	var failure struct {
		Valid       bool `json:"valid"`
		Diagnostics []struct {
			Code string `json:"code"`
		} `json:"diagnostics"`
	}
	if err := json.Unmarshal(out.Bytes(), &failure); err != nil {
		t.Fatalf("invalid JSON error report: %v: %s", err, out.String())
	}
	if failure.Valid || len(failure.Diagnostics) != 1 || failure.Diagnostics[0].Code != "init_conflict" {
		t.Fatalf("unexpected init conflict report: %#v", failure)
	}
}

func initGitRepo(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("git", "-C", root, "init", "--quiet", "-b", "main").Run(); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "config", "user.name", "Dyad Preview Test"); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "config", "user.email", "dyad-preview@example.invalid"); err != nil {
		t.Fatal(err)
	}
	return root
}

func git(root string, args ...string) error {
	commandArgs := append([]string{"-C", root}, args...)
	command := exec.Command("git", commandArgs...)
	if output, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("git %v: %s: %w", args, strings.TrimSpace(string(output)), err)
	}
	return nil
}
