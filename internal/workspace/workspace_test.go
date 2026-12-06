package workspace

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/document"
)

type fakeGit struct {
	root    string
	ignored map[string]bool
}

func (g fakeGit) TopLevel(context.Context, string) (string, error) { return g.root, nil }
func (g fakeGit) IsIgnored(_ context.Context, _, path string) (bool, error) {
	return g.ignored[path], nil
}

func testService(root string) *Service {
	service := NewService(fakeGit{root: root, ignored: map[string]bool{}})
	ids := []string{
		"0190a219-7c00-7000-8000-000000000001",
		"0190a219-7c00-7000-8000-000000000002",
		"0190a219-7c00-7000-8000-000000000003",
		"0190a219-7c00-7000-8000-000000000004",
	}
	service.newID = func() (string, error) {
		id := ids[0]
		ids = ids[1:]
		return id, nil
	}
	service.now = func() time.Time { return time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC) }
	return service
}

func newTestRepo(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestInitAndValidateWorkspace(t *testing.T) {
	root := newTestRepo(t)
	service := testService(root)
	result, err := service.Init(context.Background(), root, false)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Created || result.Noop || len(result.Files) != 4 {
		t.Fatalf("unexpected init result: %#v", result)
	}
	report, err := service.Validate(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Valid || report.WorkspaceID != result.Workspace || report.Documents != 2 {
		t.Fatalf("unexpected validation report: %#v", report)
	}

	second, err := service.Init(context.Background(), root, false)
	if err != nil {
		t.Fatal(err)
	}
	if !second.Noop || second.Created || second.Workspace != result.Workspace {
		t.Fatalf("repeat init was not an idempotent no-op: %#v", second)
	}
}

func TestInitPreservesRepositoryIgnoreRulesAndAgentInstructions(t *testing.T) {
	root := newTestRepo(t)
	files := map[string]string{
		".gitignore": "# existing rules\nprivate-output/\n",
		"AGENTS.md":  "Project-specific agent instructions.\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := testService(root).Init(context.Background(), root, false); err != nil {
		t.Fatal(err)
	}
	for name, want := range files {
		actual, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(actual) != want {
			t.Errorf("%s changed: got %q, want %q", name, actual, want)
		}
	}
}

func TestInitDryRunDoesNotWrite(t *testing.T) {
	root := newTestRepo(t)
	result, err := testService(root).Init(context.Background(), root, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Files) != 4 || result.Created {
		t.Fatalf("unexpected dry-run result: %#v", result)
	}
	if _, err := os.Lstat(filepath.Join(root, ".dyad")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("dry-run created .dyad: %v", err)
	}
}

func TestInitAtomicallyReplacesAnExistingEmptyDyadDirectory(t *testing.T) {
	root := newTestRepo(t)
	if err := os.Mkdir(filepath.Join(root, ".dyad"), 0o755); err != nil {
		t.Fatal(err)
	}
	result, err := testService(root).Init(context.Background(), root, false)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Created {
		t.Fatalf("initialization did not create the workspace: %#v", result)
	}
	report, err := testService(root).Validate(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Valid {
		t.Fatalf("initialized workspace is invalid: %#v", report.Diagnostics)
	}
}

func TestInitRefusesNonemptyWorkspaceWithoutChangingIt(t *testing.T) {
	root := newTestRepo(t)
	dir := filepath.Join(root, ".dyad")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	userFile := filepath.Join(dir, "notes.txt")
	const content = "user-owned bytes\n"
	if err := os.WriteFile(userFile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := testService(root).Init(context.Background(), root, false)
	if !errors.Is(err, ErrInitConflict) {
		t.Fatalf("init error = %v, want conflict", err)
	}
	actual, err := os.ReadFile(userFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(actual) != content {
		t.Fatalf("existing file changed to %q", actual)
	}
}

func TestValidateFindsTaskDependencyCycle(t *testing.T) {
	root := newTestRepo(t)
	service := testService(root)
	if _, err := service.Init(context.Background(), root, false); err != nil {
		t.Fatal(err)
	}
	taskDir := filepath.Join(root, ".dyad", "tasks")
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	first := "0190a219-7c00-7000-8000-000000000010"
	second := "0190a219-7c00-7000-8000-000000000011"
	writeTask(t, taskDir, "first.md", first, second)
	writeTask(t, taskDir, "second.md", second, first)

	report, err := service.Validate(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if report.Valid || !hasCode(report.Diagnostics, "dependency_cycle") {
		t.Fatalf("cycle not rejected: %#v", report.Diagnostics)
	}
}

func TestValidateRejectsDuplicateIDsAndWrongReferenceKinds(t *testing.T) {
	root := newTestRepo(t)
	service := testService(root)
	if _, err := service.Init(context.Background(), root, false); err != nil {
		t.Fatal(err)
	}
	taskDir := filepath.Join(root, ".dyad", "tasks")
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	id := "0190a219-7c00-7000-8000-000000000014"
	writeTask(t, taskDir, "first.md", id, "0190a219-7c00-7000-8000-000000000002")
	writeTask(t, taskDir, "second.md", id, "")

	report, err := service.Validate(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if report.Valid || !hasCode(report.Diagnostics, "id_duplicate") || !hasCode(report.Diagnostics, "reference_type") {
		t.Fatalf("identity collision or type error missing: %#v", report.Diagnostics)
	}
}

func TestReadDiscoversExternallyAuthoredDocument(t *testing.T) {
	root := newTestRepo(t)
	service := testService(root)
	if _, err := service.Init(context.Background(), root, false); err != nil {
		t.Fatal(err)
	}
	taskDir := filepath.Join(root, ".dyad", "tasks")
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTask(t, taskDir, "external.md", "0190a219-7c00-7000-8000-000000000012", "")

	snapshot, err := service.Read(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.Report.Valid || snapshot.Report.Documents != 3 || len(snapshot.Documents) != 3 {
		t.Fatalf("external file not discovered: %#v", snapshot)
	}
	found := false
	for _, doc := range snapshot.Documents {
		if doc.ID == "0190a219-7c00-7000-8000-000000000012" && doc.Kind == document.KindTask {
			found = true
		}
	}
	if !found {
		t.Fatal("new task identity not present in workspace snapshot")
	}
}

func TestDocumentIdentitySurvivesRename(t *testing.T) {
	root := newTestRepo(t)
	service := testService(root)
	if _, err := service.Init(context.Background(), root, false); err != nil {
		t.Fatal(err)
	}
	taskDir := filepath.Join(root, ".dyad", "tasks")
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTask(t, taskDir, "before.md", "0190a219-7c00-7000-8000-000000000013", "")
	before, err := service.Read(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(taskDir, "before.md"), filepath.Join(taskDir, "after.md")); err != nil {
		t.Fatal(err)
	}
	after, err := service.Read(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if !after.Report.Valid {
		t.Fatalf("renamed document is invalid: %#v", after.Report.Diagnostics)
	}
	if before.Documents[2].ID != after.Documents[2].ID {
		t.Fatalf("identity changed across rename: %s -> %s", before.Documents[2].ID, after.Documents[2].ID)
	}
}

func TestValidateChecksIgnorePolicyAndArtifactVisibility(t *testing.T) {
	root := newTestRepo(t)
	service := testService(root)
	ignoredPaths := map[string]bool{}
	service.git = fakeGit{root: root, ignored: ignoredPaths}
	if _, err := service.Init(context.Background(), root, false); err != nil {
		t.Fatal(err)
	}

	ignorePath := filepath.Join(root, ".dyad", ".gitignore")
	ignoreData, err := os.ReadFile(ignorePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ignorePath, []byte(strings.Replace(string(ignoreData), "/local/\n", "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	missingRuleReport, err := service.Validate(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if missingRuleReport.Valid || !hasCode(missingRuleReport.Diagnostics, "ignore_policy_invalid") {
		t.Fatalf("missing local-state ignore rule was not detected: %#v", missingRuleReport.Diagnostics)
	}
	if err := os.WriteFile(ignorePath, ignoreData, 0o644); err != nil {
		t.Fatal(err)
	}

	artifact := []byte("durable artifact bytes")
	digest := fmt.Sprintf("%x", sha256.Sum256(artifact))
	artifactPath := filepath.Join(root, ".dyad", "artifacts", "preview.bin")
	if err := os.MkdirAll(filepath.Dir(artifactPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(artifactPath, artifact, 0o644); err != nil {
		t.Fatal(err)
	}
	projectPath := filepath.Join(root, ".dyad", "PROJECT.md")
	projectData, err := os.ReadFile(projectPath)
	if err != nil {
		t.Fatal(err)
	}
	projectWithArtifact := strings.Replace(string(projectData), "title:", "artifact_refs:\n  - path: .dyad/artifacts/preview.bin\n    visibility: durable\n    sha256: "+digest+"\ntitle:", 1)
	if err := os.WriteFile(projectPath, []byte(projectWithArtifact), 0o644); err != nil {
		t.Fatal(err)
	}
	validArtifactReport, err := service.Validate(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if !validArtifactReport.Valid {
		t.Fatalf("valid artifact reference rejected: %#v", validArtifactReport.Diagnostics)
	}
	if err := os.WriteFile(artifactPath, []byte("changed artifact bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	hashReport, err := service.Validate(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if hashReport.Valid || !hasCode(hashReport.Diagnostics, "artifact_hash_mismatch") {
		t.Fatalf("changed artifact hash not detected: %#v", hashReport.Diagnostics)
	}
	if err := os.WriteFile(artifactPath, artifact, 0o644); err != nil {
		t.Fatal(err)
	}
	ignoredPaths[".dyad/artifacts/preview.bin"] = true
	ignoredArtifactReport, err := service.Validate(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if ignoredArtifactReport.Valid || !hasCode(ignoredArtifactReport.Diagnostics, "artifact_ignored") {
		t.Fatalf("ignored durable artifact not detected: %#v", ignoredArtifactReport.Diagnostics)
	}
	localPath := filepath.Join(root, ".dyad", "local", "private.bin")
	if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localPath, artifact, 0o644); err != nil {
		t.Fatal(err)
	}
	localRef := strings.ReplaceAll(projectWithArtifact, ".dyad/artifacts/preview.bin", ".dyad/local/private.bin")
	localRef = strings.ReplaceAll(localRef, "visibility: durable", "visibility: local")
	if err := os.WriteFile(projectPath, []byte(localRef), 0o644); err != nil {
		t.Fatal(err)
	}
	delete(ignoredPaths, ".dyad/local/private.bin")
	visibleLocalReport, err := service.Validate(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if visibleLocalReport.Valid || !hasCode(visibleLocalReport.Diagnostics, "artifact_private_not_ignored") {
		t.Fatalf("visible local artifact not detected: %#v", visibleLocalReport.Diagnostics)
	}
	ignoredPaths[".dyad/local/private.bin"] = true
	privateLocalReport, err := service.Validate(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if !privateLocalReport.Valid {
		t.Fatalf("ignored local artifact rejected: %#v", privateLocalReport.Diagnostics)
	}
}

func TestValidateReadsCurrentFilesystemAndDoesNotRewriteInvalidDocument(t *testing.T) {
	root := newTestRepo(t)
	service := testService(root)
	if _, err := service.Init(context.Background(), root, false); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".dyad", "PROJECT.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	modified := strings.Replace(string(raw), "title: ", "title: [broken\ntitle: ", 1)
	if err := os.WriteFile(path, []byte(modified), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := service.Validate(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if report.Valid || !hasCode(report.Diagnostics, "yaml_syntax") {
		t.Fatalf("external invalid edit was not reported: %#v", report.Diagnostics)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != modified {
		t.Fatal("validation rewrote an externally edited document")
	}
}

func TestReadWithCacheReusesOnlyExactDocumentDigests(t *testing.T) {
	root := newTestRepo(t)
	service := testService(root)
	if _, err := service.Init(context.Background(), root, false); err != nil {
		t.Fatal(err)
	}
	taskDir := filepath.Join(root, ".dyad", "tasks")
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTask(t, taskDir, "cached.md", "0190a219-7c00-7000-8000-000000000014", "")
	initial, err := service.Read(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	source := findSource(t, initial.Files, ".dyad/tasks/cached.md")
	if source.Digest == "" {
		t.Fatal("initial scan did not record a task digest")
	}
	cached := source.Document
	cached.Body = []byte("cached parser output\n")
	cache := &fixedParseCache{path: source.Path, digest: source.Digest, doc: cached}
	fromCache, err := service.ReadWithCache(context.Background(), root, cache)
	if err != nil {
		t.Fatal(err)
	}
	if cache.hits != 1 {
		t.Fatalf("cache hits = %d, want one", cache.hits)
	}
	if got := string(findSource(t, fromCache.Files, source.Path).Document.Body); got != "cached parser output\n" {
		t.Fatalf("cached body = %q", got)
	}

	path := filepath.Join(root, filepath.FromSlash(source.Path))
	current, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	modified := strings.Replace(string(current), "---\n", "---\n", 1) + "current source bytes\n"
	if err := os.WriteFile(path, []byte(modified), 0o644); err != nil {
		t.Fatal(err)
	}
	fromSource, err := service.ReadWithCache(context.Background(), root, cache)
	if err != nil {
		t.Fatal(err)
	}
	if cache.hits != 1 {
		t.Fatalf("stale cache was used after a digest change: hits=%d", cache.hits)
	}
	if got := string(findSource(t, fromSource.Files, source.Path).Document.Body); got != "current source bytes\n" {
		t.Fatalf("source body = %q, want current source bytes", got)
	}
}

type fixedParseCache struct {
	path   string
	digest string
	doc    document.Document
	hits   int
}

func (c *fixedParseCache) LoadParsed(_ context.Context, path, digest string) (document.Document, []document.Diagnostic, bool, error) {
	if path != c.path || digest != c.digest {
		return document.Document{}, nil, false, nil
	}
	c.hits++
	return c.doc, nil, true, nil
}

func findSource(t *testing.T, files []SourceFile, path string) SourceFile {
	t.Helper()
	for _, file := range files {
		if file.Path == path {
			return file
		}
	}
	t.Fatalf("source %s not found", path)
	return SourceFile{}
}

func writeTask(t *testing.T, dir, name, id, dependency string) {
	t.Helper()
	dependencies := "depends_on: []\n"
	if dependency != "" {
		dependencies = "depends_on:\n  - " + dependency + "\n"
	}
	content := "---\nschema: dyad/task@1\nid: " + id + "\ntitle: " + name + "\nstatus: unassigned\n" + dependencies + "path_scopes: []\nacceptance_criteria:\n  - text: Complete the task.\n    satisfied: false\ncreated_at: \"2026-12-06T00:00:00Z\"\nupdated_at: \"2026-12-06T00:00:00Z\"\n---\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func hasCode(diagnostics []document.Diagnostic, code string) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == code {
			return true
		}
	}
	return false
}
