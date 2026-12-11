package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/index"
	indexsqlite "github.com/albetnov/dyad/internal/index/sqlite"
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

func TestVersionCommandIdentifiesPreviewBinary(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"version"}, &out, &errOut); code != 0 {
		t.Fatalf("version exit=%d stderr=%q", code, errOut.String())
	}
	if !strings.HasPrefix(out.String(), "dyad ") {
		t.Fatalf("version output = %q", out.String())
	}
}

func TestContextResolveCommandReturnsAProgressiveReadingPlan(t *testing.T) {
	root := initGitRepo(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"init", root}, &out, &errOut); code != 0 {
		t.Fatalf("init exit=%d stderr=%q", code, errOut.String())
	}
	const taskID = "0190a219-7c00-7000-8000-000000000081"
	writeCLITask(t, root, "assignment.md", taskID, "Fresh agent assignment", "Task body stays in its file.")
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{
		"context", "resolve", taskID, "--path", root, "--for-path", "internal/cli/context.go", "--json",
	}, &out, &errOut); code != 0 {
		t.Fatalf("context resolve exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
	var plan struct {
		TaskID string `json:"task_id"`
		Items  []struct {
			Kind string `json:"kind"`
			Path string `json:"path"`
		} `json:"items"`
	}
	if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
		t.Fatalf("invalid context plan JSON: %v: %s", err, out.String())
	}
	if plan.TaskID != taskID {
		t.Fatalf("resolved task = %q, want %q", plan.TaskID, taskID)
	}
	paths := make(map[string]bool, len(plan.Items))
	for _, item := range plan.Items {
		paths[item.Path] = true
	}
	if !paths[".dyad/CONTEXT.md"] || !paths[".dyad/tasks/assignment.md"] {
		t.Fatalf("reading plan omitted root context or assignment: %#v", plan.Items)
	}
	if strings.Contains(out.String(), "Task body stays in its file.") {
		t.Fatal("context resolver injected document body instead of returning references")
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

func TestPullRequestCandidateMergeValidatesCombinedWorkspace(t *testing.T) {
	root := initGitRepo(t)
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"init", root}, &out, &errOut); code != 0 {
		t.Fatalf("init exit=%d stderr=%q", code, errOut.String())
	}
	writeCLITask(t, root, "base.md", "0190a219-7c00-7000-8000-000000000071", "Base task", "Base content.")
	if err := git(root, "add", ".dyad"); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "commit", "-m", "base workspace"); err != nil {
		t.Fatal(err)
	}
	base, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	baseCommit := strings.TrimSpace(string(base))

	if err := git(root, "checkout", "-b", "pr-one"); err != nil {
		t.Fatal(err)
	}
	writeCLITask(t, root, "pr-one.md", "0190a219-7c00-7000-8000-000000000072", "First PR", "First independent task.")
	if err := git(root, "add", ".dyad/tasks/pr-one.md"); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "commit", "-m", "add first task"); err != nil {
		t.Fatal(err)
	}

	if err := git(root, "checkout", "main"); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "checkout", "-b", "pr-two"); err != nil {
		t.Fatal(err)
	}
	writeCLITask(t, root, "pr-two.md", "0190a219-7c00-7000-8000-000000000073", "Second PR", "Second independent task.")
	if err := git(root, "add", ".dyad/tasks/pr-two.md"); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "commit", "-m", "add second task"); err != nil {
		t.Fatal(err)
	}
	if code := Execute(t.Context(), []string{"validate", root}, &out, &errOut); code != 0 {
		t.Fatalf("second PR candidate exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
	if err := git(root, "merge", "--no-edit", "--no-ff", "pr-one"); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"validate", root}, &out, &errOut); code != 0 {
		t.Fatalf("merged independent PRs exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}

	if err := git(root, "checkout", "-b", "pr-duplicate", baseCommit); err != nil {
		t.Fatal(err)
	}
	writeCLITask(t, root, "duplicate.md", "0190a219-7c00-7000-8000-000000000072", "Duplicate ID", "Different file, duplicate canonical identity.")
	if err := git(root, "add", ".dyad/tasks/duplicate.md"); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "commit", "-m", "add duplicate identity"); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "checkout", "pr-two"); err != nil {
		t.Fatal(err)
	}
	if err := git(root, "merge", "--no-edit", "--no-ff", "pr-duplicate"); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"validate", root}, &out, &errOut); code != 1 {
		t.Fatalf("duplicate merged candidate exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
	if !strings.Contains(out.String(), "id_duplicate") {
		t.Fatalf("duplicate merged candidate lacks actionable identity diagnostic: %q", out.String())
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

func TestSearchAndIndexCommandsUseXDGCacheAndReturnJSON(t *testing.T) {
	root := initGitRepo(t)
	cache := filepath.Join(t.TempDir(), "xdg-cache")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CACHE_HOME", cache)
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"init", root}, &out, &errOut); code != 0 {
		t.Fatalf("init exit=%d stderr=%q", code, errOut.String())
	}
	writeCLITask(t, root, "searchable.md", "0190a219-7c00-7000-8000-000000000051", "Searchable Task", "quartz-nebula-token")

	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"search", "quartz-nebula-token", "--path", root, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("search exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
	var result index.SearchResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("invalid search JSON: %v: %s", err, out.String())
	}
	if !result.State.Valid || len(result.Results) != 1 || result.Results[0].Title != "Searchable Task" {
		t.Fatalf("unexpected search result: %#v", result)
	}
	indexPath, err := indexsqlite.PathForWorktree(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(indexPath); err != nil {
		t.Fatalf("XDG index was not created: %v", err)
	}
	if rel, err := filepath.Rel(root, indexPath); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		t.Fatalf("index was created inside the repository: %s", indexPath)
	}
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && (strings.HasSuffix(path, ".sqlite") || strings.HasSuffix(path, ".sqlite-wal") || strings.HasSuffix(path, ".sqlite-shm")) {
			t.Errorf("repository contains an index database: %s", path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"index", "status", root, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("index status exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
	var state index.State
	if err := json.Unmarshal(out.Bytes(), &state); err != nil {
		t.Fatalf("invalid index status JSON: %v: %s", err, out.String())
	}
	if state.Documents != 3 || !state.Valid {
		t.Fatalf("unexpected index status: %#v", state)
	}

	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"index", "rebuild", root, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("index rebuild exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
	if err := json.Unmarshal(out.Bytes(), &state); err != nil {
		t.Fatalf("invalid index rebuild JSON: %v: %s", err, out.String())
	}
	if !state.Rebuilt || state.Documents != 3 {
		t.Fatalf("explicit rebuild was not reported: %#v", state)
	}
}

func TestSearchDropsStaleHitsForInvalidExternalEdits(t *testing.T) {
	root := initGitRepo(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"init", root}, &out, &errOut); code != 0 {
		t.Fatalf("init exit=%d stderr=%q", code, errOut.String())
	}
	path := writeCLITask(t, root, "editable.md", "0190a219-7c00-7000-8000-000000000052", "Editable Task", "staleindexterm is present")
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"search", "staleindexterm", "--path", root, "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("initial search exit=%d stderr=%q", code, errOut.String())
	}
	if err := os.WriteFile(path, []byte("---\nschema: dyad/task@1\nid: 0190a219-7c00-7000-8000-000000000052\ntitle: broken\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"search", "staleindexterm", "--path", root, "--json"}, &out, &errOut); code != 1 {
		t.Fatalf("invalid source search exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
	}
	var result index.SearchResult
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("invalid stale-source JSON: %v: %s", err, out.String())
	}
	if len(result.Results) != 0 || result.State.Valid || len(result.State.Diagnostics) == 0 {
		t.Fatalf("search returned stale indexed content or hid invalid source: %#v", result)
	}
}

func TestSearchRebuildsMissingAndCorruptIndex(t *testing.T) {
	root := initGitRepo(t)
	cache := filepath.Join(t.TempDir(), "cache")
	t.Setenv("XDG_CACHE_HOME", cache)
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"init", root}, &out, &errOut); code != 0 {
		t.Fatalf("init exit=%d stderr=%q", code, errOut.String())
	}
	writeCLITask(t, root, "recover.md", "0190a219-7c00-7000-8000-000000000053", "Recovery Task", "recoveryuniquephrase")
	search := func() index.SearchResult {
		t.Helper()
		out.Reset()
		errOut.Reset()
		if code := Execute(t.Context(), []string{"search", "recoveryuniquephrase", "--path", root, "--json"}, &out, &errOut); code != 0 {
			t.Fatalf("search exit=%d stderr=%q stdout=%q", code, errOut.String(), out.String())
		}
		var result index.SearchResult
		if err := json.Unmarshal(out.Bytes(), &result); err != nil {
			t.Fatalf("invalid recovery JSON: %v: %s", err, out.String())
		}
		return result
	}
	if first := search(); len(first.Results) != 1 {
		t.Fatalf("initial search = %#v", first.Results)
	}
	path, err := indexsqlite.PathForWorktree(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+"-wal", []byte("orphaned wal"), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := search()
	if len(missing.Results) != 1 || missing.State.Documents != 3 || !missing.State.Rebuilt {
		t.Fatalf("missing index was not rebuilt from files: %#v", missing)
	}
	if _, err := os.Lstat(path + "-wal"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("orphaned index sidecar was retained: %v", err)
	}
	if err := os.WriteFile(path, []byte("corrupt index bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	corrupt := search()
	if len(corrupt.Results) != 1 || !corrupt.State.Rebuilt {
		t.Fatalf("corrupt index was not recovered: %#v", corrupt)
	}
}

func writeCLITask(t *testing.T, root, name, id, title, body string) string {
	t.Helper()
	path := filepath.Join(root, ".dyad", "tasks", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf("---\nschema: dyad/task@1\nid: %s\ntitle: %s\nstatus: unassigned\nparent_id: null\ndepends_on: []\ndecision_refs: []\nrelease_id: null\npath_scopes: []\nacceptance_criteria:\n  - text: Complete the task.\n    satisfied: false\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n%s\n", id, title, body)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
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
	if err := git(root, "config", "user.email", "dyad@example.invalid"); err != nil {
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

func TestQuestionCommandsEndToEnd(t *testing.T) {
	root := initGitRepo(t)
	var out, errOut bytes.Buffer
	run := func(args ...string) int {
		out.Reset()
		errOut.Reset()
		return Execute(t.Context(), args, &out, &errOut)
	}
	if code := run("init", root); code != 0 {
		t.Fatalf("init exit=%d stderr=%q", code, errOut.String())
	}
	if code := run("question", "raise", "--path", root, "--question=Which storage engine should the cache use?", "--context=Blocks index implementation.", "--priority=high"); code != 0 {
		t.Fatalf("raise exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	raised := out.String()
	if !strings.Contains(raised, "Which storage engine should the cache use?") || !strings.Contains(raised, "Blocks index implementation.") {
		t.Fatalf("raise output must describe the question in full: %q", raised)
	}
	var raisedRecord struct {
		ID string `json:"id"`
	}
	// Re-raise is a duplicate: exit 1 and the message repeats the full existing question.
	if code := run("question", "raise", "--path", root, "--question=Which storage engine should the cache use?", "--context=Duplicate."); code != 1 || !strings.Contains(out.String(), "Which storage engine should the cache use?") {
		t.Fatalf("duplicate exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if code := run("question", "list", "--path", root, "--json"); code != 0 {
		t.Fatalf("list exit=%d stderr=%q", code, errOut.String())
	}
	var records []struct {
		ID       string `json:"id"`
		Question string `json:"question"`
		Status   string `json:"status"`
	}
	if err := json.Unmarshal(out.Bytes(), &records); err != nil || len(records) != 1 {
		t.Fatalf("list json: %v %q", err, out.String())
	}
	raisedRecord.ID = records[0].ID
	if code := run("question", "show", "--path", root, records[0].ID); code != 0 || !strings.Contains(out.String(), "Blocks index implementation.") {
		t.Fatalf("show exit=%d stdout=%q", code, out.String())
	}
	if code := run("question", "resolve", "--path", root, "--decision=Use SQLite for the cache index.", records[0].ID); code != 0 {
		t.Fatalf("resolve exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "Use SQLite for the cache index.") || !strings.Contains(out.String(), "proposed") {
		t.Fatalf("resolve output must describe the decision: %q", out.String())
	}
	if code := run("question", "resolve", "--path", root, "--decision=Again.", records[0].ID); code != 1 {
		t.Fatalf("second resolve exit=%d stdout=%q", code, out.String())
	}
	if code := run("validate", root); code != 0 {
		t.Fatalf("validate exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	_ = raisedRecord
}

func TestQuestionCheckReleaseGate(t *testing.T) {
	root := initGitRepo(t)
	var out, errOut bytes.Buffer
	run := func(args ...string) int {
		out.Reset()
		errOut.Reset()
		return Execute(t.Context(), args, &out, &errOut)
	}
	if code := run("init", root); code != 0 {
		t.Fatalf("init exit=%d stderr=%q", code, errOut.String())
	}
	const releaseID = "0190a219-7c00-7000-8000-0000000000aa"
	releaseDir := filepath.Join(root, ".dyad", "releases")
	if err := os.MkdirAll(releaseDir, 0o755); err != nil {
		t.Fatal(err)
	}
	releasePath := filepath.Join(releaseDir, "preview.md")
	release := "---\nschema: dyad/release@1\nid: " + releaseID + "\nname: Preview\nversion_tag: v1.0.0-preview.1\nstatus: planned\ntask_ids: []\nquestion_ids: []\nforced: false\ncut_at: null\ngit_commit: \"\"\ngit_tag: \"\"\ngit_remote_url: \"\"\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n"
	if err := os.WriteFile(releasePath, []byte(release), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := run("question", "raise", "--path", root, "--question=Ship preview without migration warning?", "--context=Release gate decision.", "--priority=critical", "--release="+releaseID); code != 0 {
		t.Fatalf("raise exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if code := run("question", "check-release", "--path", root, releaseID); code != 1 || !strings.Contains(out.String(), "Ship preview without migration warning?") {
		t.Fatalf("blocked check exit=%d stdout=%q", code, out.String())
	}
	if code := run("question", "check-release", "--path", root, "--force", releaseID); code != 0 {
		t.Fatalf("forced check exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	contents, err := os.ReadFile(releasePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(contents), "forced: true") {
		t.Fatalf("override not recorded: %s", contents)
	}
	if code := run("validate", root); code != 0 {
		t.Fatalf("validate exit=%d stdout=%q", code, out.String())
	}
}

func TestPrepareCommandsEndToEnd(t *testing.T) {
	root := initGitRepo(t)
	var out, errOut bytes.Buffer
	run := func(args ...string) int {
		out.Reset()
		errOut.Reset()
		return Execute(t.Context(), args, &out, &errOut)
	}
	if code := run("init", root); code != 0 {
		t.Fatalf("init exit=%d stderr=%q", code, errOut.String())
	}
	if code := run("prepare", "task", "--path", root, "--title=Ship the preview", "--criteria=Preview ships.", "--criteria=Docs updated.", "--scope=internal/cli/**", "--body=## Objective\n\nShip it."); code != 0 {
		t.Fatalf("prepare task exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "Ship the preview") || !strings.Contains(out.String(), ".dyad/tasks/ship-the-preview.md") {
		t.Fatalf("prepare task output must name the task and path: %q", out.String())
	}

	// JSON shape and similar-title reporting on a second prepare.
	if code := run("prepare", "task", "--path", root, "--json", "--title=Ship the preview", "--criteria=Second scope."); code != 0 {
		t.Fatalf("second prepare task exit=%d stderr=%q", code, errOut.String())
	}
	var prepared struct {
		Task struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Path   string `json:"path"`
		} `json:"task"`
		Similar []struct {
			ID string `json:"id"`
		} `json:"similar"`
	}
	if err := json.Unmarshal(out.Bytes(), &prepared); err != nil {
		t.Fatalf("prepare task json: %v %q", err, out.String())
	}
	if prepared.Task.Status != "unassigned" || prepared.Task.Path == "" || len(prepared.Similar) != 1 {
		t.Fatalf("unexpected prepared json: %+v", prepared)
	}

	// Criteria are required; the error must be reported, not a silent stub.
	if code := run("prepare", "task", "--path", root, "--title=No criteria"); code == 0 {
		t.Fatalf("prepare task without criteria succeeded: %q", out.String())
	}

	if code := run("prepare", "decision", "--path", root, "--title=Use SQLite", "--context=Cache index.", "--option=SQLite", "--option=JSON files", "--decision=Use SQLite.", "--consequences=Single file."); code != 0 {
		t.Fatalf("prepare decision exit=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "proposed") || !strings.Contains(out.String(), "Use SQLite") {
		t.Fatalf("prepare decision output must describe the proposed decision: %q", out.String())
	}
	if code := run("prepare", "decision", "--path", root, "--json", "--title=Accepted choice", "--decision=Ship it.", "--accepted"); code != 0 {
		t.Fatalf("prepare accepted decision exit=%d stderr=%q", code, errOut.String())
	}
	var accepted struct {
		Decision struct {
			Status    string `json:"status"`
			DecidedAt string `json:"decided_at"`
		} `json:"decision"`
	}
	if err := json.Unmarshal(out.Bytes(), &accepted); err != nil || accepted.Decision.Status != "accepted" || accepted.Decision.DecidedAt == "" {
		t.Fatalf("accepted decision json: %v %+v %q", err, accepted, out.String())
	}
	if code := run("validate", root); code != 0 {
		t.Fatalf("validate exit=%d stdout=%q", code, out.String())
	}
}
