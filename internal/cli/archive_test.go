package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	archiveDoneTaskID = "0190a219-7c00-7000-8000-0000000000aa"
	archiveHotTaskID  = "0190a219-7c00-7000-8000-0000000000bb"
)

func writeDoneCLITask(t *testing.T, root, name, id, title, body string) {
	t.Helper()
	path := filepath.Join(root, ".dyad", "tasks", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf("---\nschema: dyad/task@1\nid: %s\ntitle: %s\nstatus: done\nparent_id: null\ndepends_on: []\ndecision_refs: []\nrelease_id: null\npath_scopes: []\nacceptance_criteria:\n  - text: Complete the task.\n    satisfied: true\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n%s\n", id, title, body)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func archiveTestRepo(t *testing.T) (string, func(...string) (int, string, string)) {
	t.Helper()
	root := initGitRepo(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))
	var out, errOut bytes.Buffer
	run := func(args ...string) (int, string, string) {
		out.Reset()
		errOut.Reset()
		code := Execute(t.Context(), args, &out, &errOut)
		return code, out.String(), errOut.String()
	}
	if code, stdout, stderr := run("init", root); code != 0 {
		t.Fatalf("init exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	writeDoneCLITask(t, root, "done-thing.md", archiveDoneTaskID, "Finished thing", "UniqueZebra body.")
	writeCLITask(t, root, "hot-thing.md", archiveHotTaskID, "Hot thing", "Hot body.")
	return root, run
}

func TestTaskArchivePreviewApplySearchAndUnarchive(t *testing.T) {
	root, run := archiveTestRepo(t)

	code, stdout, _ := run("task", "archive", "--release", "v1.0.0", "--path", root)
	if code != 0 || !strings.Contains(stdout, "Preview only") {
		t.Fatalf("preview exit=%d stdout=%q", code, stdout)
	}
	if _, err := os.Lstat(filepath.Join(root, ".dyad", "archive")); !os.IsNotExist(err) {
		t.Fatalf("preview wrote archive dir: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, ".dyad", "tasks", "done-thing.md")); err != nil {
		t.Fatalf("preview removed hot file: %v", err)
	}

	code, _, stderr := run("task", "archive", "--release", "v1.0.0", "--path", root, "--apply")
	if code == 0 || !strings.Contains(stderr, "--yes") {
		t.Fatalf("non-interactive apply without --yes: exit=%d stderr=%q", code, stderr)
	}

	code, stdout, stderr = run("task", "archive", "--release", "v1.0.0", "--path", root, "--apply", "--yes")
	if code != 0 || !strings.Contains(stdout, "Sealed: 1 task(s)") {
		t.Fatalf("apply exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if _, err := os.Lstat(filepath.Join(root, ".dyad", "archive", "v1.0.0.md")); err != nil {
		t.Fatalf("pack missing: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, ".dyad", "archive", "manifest.yaml")); err != nil {
		t.Fatalf("manifest missing: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, ".dyad", "tasks", "done-thing.md")); !os.IsNotExist(err) {
		t.Fatalf("hot file remains after seal: %v", err)
	}

	code, stdout, _ = run("validate", root)
	if code != 0 || !strings.Contains(stdout, "1 sealed") {
		t.Fatalf("validate after seal exit=%d stdout=%q", code, stdout)
	}

	code, stdout, _ = run("search", "UniqueZebra", "--path", root)
	if code != 0 || !strings.Contains(stdout, "0 result(s)") {
		t.Fatalf("default search must exclude sealed: exit=%d stdout=%q", code, stdout)
	}
	code, stdout, _ = run("search", "UniqueZebra", "--path", root, "--include-archived")
	if code != 0 || !strings.Contains(stdout, archiveDoneTaskID) {
		t.Fatalf("included search must find sealed: exit=%d stdout=%q", code, stdout)
	}

	code, stdout, _ = run("task", "unarchive", archiveDoneTaskID, "--path", root)
	if code != 0 || !strings.Contains(stdout, "Preview only") {
		t.Fatalf("unarchive preview exit=%d stdout=%q", code, stdout)
	}
	code, stdout, stderr = run("task", "unarchive", archiveDoneTaskID, "--path", root, "--apply", "--yes")
	if code != 0 || !strings.Contains(stdout, "Unarchived") {
		t.Fatalf("unarchive exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if _, err := os.Lstat(filepath.Join(root, ".dyad", "tasks", "done-thing.md")); err != nil {
		t.Fatalf("hot file not restored: %v", err)
	}
	code, stdout, _ = run("validate", root)
	if code != 0 || strings.Contains(stdout, "sealed") {
		t.Fatalf("validate after unarchive exit=%d stdout=%q", code, stdout)
	}
}

func TestDoctorArchiveSuggestionAndSuppression(t *testing.T) {
	root, run := archiveTestRepo(t)
	configPath := filepath.Join(root, ".dyad", "config.toml")
	writeConfig := func(content string) {
		t.Helper()
		if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Below the default threshold (500): no hint.
	code, stdout, _ := run("doctor", root)
	if code != 0 || strings.Contains(stdout, "archive_candidate") {
		t.Fatalf("doctor below threshold exit=%d stdout=%q", code, stdout)
	}

	writeConfig("schema_version = 1\n\n[archive]\nmin_candidates = 1\n")
	code, stdout, _ = run("doctor", root)
	if code != 0 || !strings.Contains(stdout, "archive_candidate") || !strings.Contains(stdout, "eligible for archive compaction") {
		t.Fatalf("doctor at threshold exit=%d stdout=%q", code, stdout)
	}

	writeConfig("schema_version = 1\n\n[archive]\nmin_candidates = 1\nsuggest = false\n")
	code, stdout, _ = run("doctor", root)
	if code != 0 || strings.Contains(stdout, "archive_candidate") {
		t.Fatalf("doctor suppressed by config exit=%d stdout=%q", code, stdout)
	}

	t.Setenv("DYAD_ARCHIVE_SUGGEST", "1")
	code, stdout, _ = run("doctor", root)
	if code != 0 || !strings.Contains(stdout, "archive_candidate") {
		t.Fatalf("doctor env override exit=%d stdout=%q", code, stdout)
	}

	t.Setenv("DYAD_ARCHIVE_SUGGEST", "0")
	writeConfig("schema_version = 1\n\n[archive]\nmin_candidates = 1\n")
	code, stdout, _ = run("doctor", root)
	if code != 0 || strings.Contains(stdout, "archive_candidate") {
		t.Fatalf("doctor env suppression exit=%d stdout=%q", code, stdout)
	}
}
