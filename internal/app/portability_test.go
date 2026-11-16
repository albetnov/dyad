package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type portabilityAttachmentJSON struct {
	ID        string `json:"id"`
	ProjectID string `json:"project_id"`
	TaskID    string `json:"task_id"`
	Filename  string `json:"filename"`
	Path      string `json:"path"`
	MediaType string `json:"media_type"`
	Size      int64  `json:"size"`
	Caption   string `json:"caption"`
}

type portabilityResultJSON struct {
	ProjectID   string `json:"project_id"`
	ProjectName string `json:"project_name"`
	Strategy    string `json:"strategy"`
	Created     int    `json:"created"`
	Updated     int    `json:"updated"`
	Skipped     int    `json:"skipped"`
	Deleted     int    `json:"deleted"`
	Attachments int    `json:"attachments"`
}

func runApp(t *testing.T, application *App, out *bytes.Buffer, errOut *bytes.Buffer, args ...string) string {
	t.Helper()
	out.Reset()
	errOut.Reset()
	if err := application.Run(context.Background(), args); err != nil {
		t.Fatalf("Run(%v) error = %v, stderr = %q", args, err, errOut.String())
	}
	return out.String()
}

func readArchiveSnapshot(t *testing.T, path string) map[string]any {
	t.Helper()
	archive, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open archive %s: %v", path, err)
	}
	defer archive.Close()

	for _, file := range archive.File {
		if file.Name != "snapshot.json" {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			t.Fatalf("open snapshot.json: %v", err)
		}
		content, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil {
			t.Fatalf("read snapshot.json: %v", err)
		}
		var snapshot map[string]any
		if err := json.Unmarshal(content, &snapshot); err != nil {
			t.Fatalf("decode snapshot.json: %v", err)
		}
		return snapshot
	}
	t.Fatalf("archive %s has no snapshot.json", path)
	return nil
}

func TestRunPortabilityRoundTrip(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)

	firstRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(firstRoot, ".git"), 0o755); err != nil {
		t.Fatalf("create .git directory: %v", err)
	}

	var out, errOut bytes.Buffer
	first, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	t.Chdir(firstRoot)
	runApp(t, first, &out, &errOut, "register")
	runApp(t, first, &out, &errOut, "release", "declare", "--name", "Beta", "--version", "v1.0.0-beta",
		"--git-commit", "abc123", "--git-tag", "v1.0.0-beta", "--git-remote", "git@example.com:dyad.git")
	runApp(t, first, &out, &errOut, "decision", "add", "--title", "Use cookies", "--context", "Auth",
		"--option", "cookies", "--option", "headers", "--decision", "cookies", "--consequences", "state",
		"--path-scope", "internal/auth/**")
	runApp(t, first, &out, &errOut, "decision", "accept", "DEC-1")
	runApp(t, first, &out, &errOut, "task", "add", "Parent task", "--description", "Top level",
		"--path-scope", "internal/**", "--acceptance", "Tests pass", "--release", "REL-1")
	runApp(t, first, &out, &errOut, "task", "add", "Child task", "--parent", "TSK-1")
	runApp(t, first, &out, &errOut, "task", "edit", "TSK-1", "--decision", "DEC-1")
	runApp(t, first, &out, &errOut, "task", "claim", "TSK-1", "--agent", "agent-a", "--harness", "h",
		"--model", "m", "--session", "s")
	runApp(t, first, &out, &errOut, "task", "update", "TSK-1", "--status", "awaiting_review",
		"--summary", "Integration tests remain", "--completion-ratio", "0.6")
	runApp(t, first, &out, &errOut, "question", "add", "--question", "Which cookie?", "--task", "TSK-1",
		"--priority", "high", "--context", "Browser session")
	runApp(t, first, &out, &errOut, "question", "resolve", "Q-1", "--decision", "Use HttpOnly cookies",
		"--consequences", "No script access")

	spec := filepath.Join(t.TempDir(), "spec.md")
	if err := os.WriteFile(spec, []byte("# OAuth discovery\nRefresh tokens rotate."), 0o600); err != nil {
		t.Fatalf("write attachment: %v", err)
	}
	runApp(t, first, &out, &errOut, "attachment", "add", "TSK-1", spec, "--caption", "Auth specification")

	cover := filepath.Join(t.TempDir(), "cover.md")
	if err := os.WriteFile(cover, []byte("## Cover\n\nLocal-first ledger shared by humans and agents."), 0o600); err != nil {
		t.Fatalf("write cover: %v", err)
	}
	runApp(t, first, &out, &errOut, "project", "describe", "--file", cover)
	runApp(t, first, &out, &errOut, "project", "attach", cover, "--caption", "Project cover")

	archivePath := filepath.Join(t.TempDir(), "first.dyadpack")
	exportOut := runApp(t, first, &out, &errOut, "export", "-o", archivePath)
	if !strings.Contains(exportOut, "Exported PROJ-1") || !strings.Contains(exportOut, "2 attachment(s)") {
		t.Fatalf("export output = %q", exportOut)
	}

	firstSnapshot := readArchiveSnapshot(t, archivePath)
	delete(firstSnapshot, "exported_at")

	secondConfig := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", secondConfig)
	secondRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(secondRoot, ".git"), 0o755); err != nil {
		t.Fatalf("create second .git directory: %v", err)
	}
	t.Chdir(secondRoot)

	var secondOut, secondErr bytes.Buffer
	second, err := New(&secondOut, &secondErr)
	if err != nil {
		t.Fatalf("New() second error = %v", err)
	}
	importOut := runApp(t, second, &secondOut, &secondErr, "import", archivePath, "--strategy", "upsert", "--json")
	var result portabilityResultJSON
	if err := json.Unmarshal([]byte(importOut), &result); err != nil {
		t.Fatalf("decode import JSON %q: %v", importOut, err)
	}
	if result.ProjectID != "PROJ-1" || result.Created != 8 || result.Attachments != 2 || result.Skipped != 0 {
		t.Fatalf("import result = %+v", result)
	}

	type portabilityProjectJSON struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		RootPath    string `json:"root_path"`
	}

	var profile portabilityProjectJSON
	if err := json.Unmarshal([]byte(runApp(t, second, &secondOut, &secondErr, "project", "show", "--json")), &profile); err != nil {
		t.Fatalf("decode project JSON: %v", err)
	}
	if profile.Description != "## Cover\n\nLocal-first ledger shared by humans and agents." {
		t.Fatalf("imported description = %q", profile.Description)
	}

	var attachments []portabilityAttachmentJSON
	if err := json.Unmarshal([]byte(runApp(t, second, &secondOut, &secondErr, "attachment", "list", "--json")), &attachments); err != nil {
		t.Fatalf("decode attachment list: %v", err)
	}
	if len(attachments) != 2 {
		t.Fatalf("attachments = %+v", attachments)
	}
	projectOwned := 0
	for _, item := range attachments {
		if !strings.Contains(item.Path, filepath.Join(secondConfig, "dyad", "attachments")) {
			t.Fatalf("attachment path was not re-anchored: %q", item.Path)
		}
		if item.TaskID == "" {
			projectOwned++
		}
	}
	if projectOwned != 1 {
		t.Fatalf("project-owned attachments = %d, want 1; %+v", projectOwned, attachments)
	}
	content, err := os.ReadFile(attachments[0].Path)
	if err != nil {
		t.Fatalf("read imported attachment: %v", err)
	}
	if string(content) != "# OAuth discovery\nRefresh tokens rotate." {
		t.Fatalf("imported attachment content = %q", content)
	}

	var found []searchResultJSON
	if err := json.Unmarshal([]byte(runApp(t, second, &secondOut, &secondErr, "search", "discovery", "--json")), &found); err != nil {
		t.Fatalf("decode search JSON: %v", err)
	}
	if len(found) != 1 || found[0].Kind != "attachment" || found[0].ID != "ATT-1" {
		t.Fatalf("search after import = %+v", found)
	}

	secondArchive := filepath.Join(t.TempDir(), "second.dyadpack")
	runApp(t, second, &secondOut, &secondErr, "export", "-o", secondArchive)
	secondSnapshot := readArchiveSnapshot(t, secondArchive)
	delete(secondSnapshot, "exported_at")

	if !reflect.DeepEqual(firstSnapshot, secondSnapshot) {
		t.Fatalf("round-trip snapshot differs\nfirst: %#v\nsecond: %#v", firstSnapshot, secondSnapshot)
	}
}

func TestRunImportConflictStrategies(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)

	repoRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(repoRoot, ".git"), 0o755); err != nil {
		t.Fatalf("create .git directory: %v", err)
	}
	t.Chdir(repoRoot)

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	runApp(t, application, &out, &errOut, "register")
	runApp(t, application, &out, &errOut, "task", "add", "Snapshot title")

	archivePath := filepath.Join(t.TempDir(), "snapshot.dyadpack")
	runApp(t, application, &out, &errOut, "export", "-o", archivePath)

	runApp(t, application, &out, &errOut, "task", "edit", "TSK-1", "--title", "Local title")
	runApp(t, application, &out, &errOut, "task", "add", "Local only")

	listTasks := func() []taskJSON {
		t.Helper()
		var listed []taskJSON
		if err := json.Unmarshal([]byte(runApp(t, application, &out, &errOut, "task", "list", "--json")), &listed); err != nil {
			t.Fatalf("decode task list: %v", err)
		}
		return listed
	}

	skipOut := runApp(t, application, &out, &errOut, "import", archivePath, "--strategy", "skip", "--json")
	var skipResult portabilityResultJSON
	if err := json.Unmarshal([]byte(skipOut), &skipResult); err != nil {
		t.Fatalf("decode skip result: %v", err)
	}
	if skipResult.Skipped != 1 || skipResult.Updated != 0 {
		t.Fatalf("skip result = %+v", skipResult)
	}
	skipped := listTasks()
	if len(skipped) != 2 || skipped[0].Title != "Local title" || skipped[1].Title != "Local only" {
		t.Fatalf("tasks after skip = %+v", skipped)
	}

	upsertOut := runApp(t, application, &out, &errOut, "import", archivePath, "--strategy", "upsert", "--json")
	var upsertResult portabilityResultJSON
	if err := json.Unmarshal([]byte(upsertOut), &upsertResult); err != nil {
		t.Fatalf("decode upsert result: %v", err)
	}
	if upsertResult.Updated != 1 || upsertResult.Deleted != 0 {
		t.Fatalf("upsert result = %+v", upsertResult)
	}
	upserted := listTasks()
	if len(upserted) != 2 || upserted[0].Title != "Snapshot title" || upserted[1].Title != "Local only" {
		t.Fatalf("tasks after upsert = %+v", upserted)
	}

	overwriteOut := runApp(t, application, &out, &errOut, "import", archivePath, "--strategy", "overwrite", "--json")
	var overwriteResult portabilityResultJSON
	if err := json.Unmarshal([]byte(overwriteOut), &overwriteResult); err != nil {
		t.Fatalf("decode overwrite result: %v", err)
	}
	if overwriteResult.Deleted != 2 || overwriteResult.Created != 1 {
		t.Fatalf("overwrite result = %+v", overwriteResult)
	}
	overwritten := listTasks()
	if len(overwritten) != 1 || overwritten[0].ID != "TSK-1" || overwritten[0].Title != "Snapshot title" {
		t.Fatalf("tasks after overwrite = %+v", overwritten)
	}
}

func TestRunImportPreservesProjectNumbers(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)

	firstRoot := t.TempDir()
	secondRoot := t.TempDir()
	for _, root := range []string{firstRoot, secondRoot} {
		if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
			t.Fatalf("create .git directory: %v", err)
		}
	}

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	t.Chdir(firstRoot)
	runApp(t, application, &out, &errOut, "register")
	runApp(t, application, &out, &errOut, "task", "add", "Parent")
	runApp(t, application, &out, &errOut, "task", "add", "Child", "--parent", "TSK-1")
	archivePath := filepath.Join(t.TempDir(), "first.dyadpack")
	runApp(t, application, &out, &errOut, "export", "-o", archivePath)

	t.Chdir(secondRoot)
	runApp(t, application, &out, &errOut, "register")
	runApp(t, application, &out, &errOut, "import", archivePath, "--strategy", "upsert")

	var tasks []taskJSON
	if err := json.Unmarshal([]byte(runApp(t, application, &out, &errOut, "task", "list", "--json")), &tasks); err != nil {
		t.Fatalf("decode second project tasks: %v", err)
	}
	if len(tasks) != 2 || tasks[0].ID != "TSK-1" || tasks[1].ID != "TSK-2" || tasks[1].ParentID != "TSK-1" {
		t.Fatalf("imported tasks = %+v", tasks)
	}
	if tasks[0].ProjectID != "PROJ-2" {
		t.Fatalf("task project = %s", tasks[0].ProjectID)
	}

	t.Chdir(firstRoot)
	var original []taskJSON
	if err := json.Unmarshal([]byte(runApp(t, application, &out, &errOut, "task", "list", "--json")), &original); err != nil {
		t.Fatalf("decode first project tasks: %v", err)
	}
	if len(original) != 2 || original[0].ID != "TSK-1" || original[1].ParentID != "TSK-1" {
		t.Fatalf("original tasks changed = %+v", original)
	}
}

func TestRunJSONImportRejectsAttachments(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)

	repoRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(repoRoot, ".git"), 0o755); err != nil {
		t.Fatalf("create .git directory: %v", err)
	}
	t.Chdir(repoRoot)

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	runApp(t, application, &out, &errOut, "register")
	runApp(t, application, &out, &errOut, "task", "add", "Task")
	spec := filepath.Join(t.TempDir(), "spec.md")
	if err := os.WriteFile(spec, []byte("spec"), 0o600); err != nil {
		t.Fatalf("write attachment: %v", err)
	}
	runApp(t, application, &out, &errOut, "attachment", "add", "TSK-1", spec)

	jsonPath := filepath.Join(t.TempDir(), "graph.json")
	runApp(t, application, &out, &errOut, "export", "--json", "-o", jsonPath)

	out.Reset()
	errOut.Reset()
	err = application.Run(context.Background(), []string{"import", jsonPath, "--strategy", "upsert"})
	if err == nil || !strings.Contains(err.Error(), "cannot restore attachments") {
		t.Fatalf("import error = %v", err)
	}
}
