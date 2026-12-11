package sqlite

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/index"
	"github.com/albetnov/dyad/internal/workspace"
)

type testGit struct{ root string }

func (g testGit) TopLevel(context.Context, string) (string, error) { return g.root, nil }
func (g testGit) IsIgnored(_ context.Context, _, path string) (bool, error) {
	return strings.HasPrefix(path, ".dyad/local/"), nil
}

func TestSearchSynchronizesExternalEditsRenamesAndDeletes(t *testing.T) {
	root, scanner := newWorkspace(t)
	store, err := Open(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service := index.NewService(scanner, store)
	path := writeTestTask(t, root, "comet.md", "0190a219-7c00-7000-8000-000000000021", "Comet Event", "The comet is visible tonight.")

	first, err := service.Search(context.Background(), root, "tonight", 20)
	if err != nil {
		t.Fatal(err)
	}
	if !first.State.Valid || first.State.Documents != 3 || len(first.Results) != 1 {
		t.Fatalf("first search state/results = %#v / %#v", first.State, first.Results)
	}
	if first.Results[0].Path != ".dyad/tasks/comet.md" || first.Results[0].Kind != "task" {
		t.Fatalf("first hit = %#v", first.Results[0])
	}
	if first.State.Generation == 0 {
		t.Fatal("first sync did not create an index generation")
	}

	second, err := service.Search(context.Background(), root, "tonight", 20)
	if err != nil {
		t.Fatal(err)
	}
	if second.State.Generation != first.State.Generation {
		t.Fatalf("unchanged workspace advanced generation: %d -> %d", first.State.Generation, second.State.Generation)
	}

	current, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(current), "The comet is visible tonight.", "Aurora lights fill the sky.", 1)
	if changed == string(current) {
		t.Fatal("test task body was not replaced")
	}
	if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	removed, err := service.Search(context.Background(), root, "tonight", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed.Results) != 0 || removed.State.Generation <= second.State.Generation {
		t.Fatalf("external edit was not reconciled: %#v", removed)
	}
	updated, err := service.Search(context.Background(), root, "aurora", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Results) != 1 {
		t.Fatalf("edited text search results = %#v", updated.Results)
	}

	renamed := filepath.Join(filepath.Dir(path), "renamed.md")
	if err := os.Rename(path, renamed); err != nil {
		t.Fatal(err)
	}
	afterRename, err := service.Search(context.Background(), root, "aurora", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterRename.Results) != 1 || afterRename.Results[0].Path != ".dyad/tasks/renamed.md" {
		t.Fatalf("rename was not reconciled: %#v", afterRename.Results)
	}

	if err := os.Remove(renamed); err != nil {
		t.Fatal(err)
	}
	afterDelete, err := service.Search(context.Background(), root, "aurora", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(afterDelete.Results) != 0 || afterDelete.State.Documents != 2 {
		t.Fatalf("deletion was not reconciled: %#v", afterDelete)
	}
}

func TestSearchIndexesRelationshipsAndPromotedTextOnly(t *testing.T) {
	root, scanner := newWorkspace(t)
	firstID := "0190a219-7c00-7000-8000-000000000031"
	secondID := "0190a219-7c00-7000-8000-000000000032"
	writeTestTask(t, root, "first.md", firstID, "First task", "alpha body")
	secondPath := writeTestTask(t, root, "second.md", secondID, "Second task", "beta body")
	content, err := os.ReadFile(secondPath)
	if err != nil {
		t.Fatal(err)
	}
	textArtifact := filepath.Join(root, ".dyad", "artifacts", "brief.txt")
	if err := os.MkdirAll(filepath.Dir(textArtifact), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(textArtifact, []byte("Supernova field note from the promoted artifact."), 0o644); err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(content), "depends_on: []", "depends_on:\n  - "+firstID, 1)
	updated = strings.Replace(updated, "path_scopes: []", "path_scopes: []\nartifact_refs:\n  - path: .dyad/artifacts/brief.txt\n    visibility: durable", 1)
	if err := os.WriteFile(secondPath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
	localArtifact := filepath.Join(root, ".dyad", "local", "private.txt")
	if err := os.MkdirAll(filepath.Dir(localArtifact), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localArtifact, []byte("secret quasar phrase"), 0o600); err != nil {
		t.Fatal(err)
	}
	updated = strings.Replace(updated, "visibility: durable", "visibility: durable\n  - path: .dyad/local/private.txt\n    visibility: local", 1)
	if err := os.WriteFile(secondPath, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := Open(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service := index.NewService(scanner, store)
	result, err := service.Search(context.Background(), root, "supernova", 20)
	if err != nil {
		t.Fatal(err)
	}
	if !result.State.Valid || len(result.Results) != 1 || result.Results[0].Kind != "artifact" {
		t.Fatalf("promoted text artifact search = %#v", result)
	}
	private, err := service.Search(context.Background(), root, "quasar", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(private.Results) != 0 {
		t.Fatalf("local artifact appeared in shared search: %#v", private.Results)
	}
	var edges int64
	if err := store.gorm.Model(&edgeRow{}).Count(&edges).Error; err != nil {
		t.Fatal(err)
	}
	if edges != 2 {
		t.Fatalf("relationship index contains %d edges, want dependency and artifact reference", edges)
	}
}

func TestIndexCachePathIsPerWorktreeAndOutsideRepository(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	first := t.TempDir()
	second := t.TempDir()
	firstPath, err := PathForWorktree(first)
	if err != nil {
		t.Fatal(err)
	}
	secondPath, err := PathForWorktree(second)
	if err != nil {
		t.Fatal(err)
	}
	if firstPath == secondPath {
		t.Fatal("separate worktrees share an index path")
	}
	if rel, err := filepath.Rel(first, firstPath); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		t.Fatalf("index path is inside repository: %s", firstPath)
	}

	inside := filepath.Join(first, ".cache")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CACHE_HOME", inside)
	if _, err := PathForWorktree(first); err == nil {
		t.Fatal("accepted an index path inside the repository")
	}

	t.Setenv("XDG_CACHE_HOME", cache)
	if err := os.Symlink(first, filepath.Join(cache, "dyad")); err != nil {
		t.Fatal(err)
	}
	if _, err := PathForWorktree(first); err == nil {
		t.Fatal("accepted an index path redirected into the repository")
	}
}

func TestOpenRecreatesCorruptDerivedIndex(t *testing.T) {
	root, scanner := newWorkspace(t)
	path, err := PathForWorktree(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not a sqlite database"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if !store.rebuilt {
		t.Fatal("corrupt index was not marked as rebuilt")
	}
	writeTestTask(t, root, "recovered.md", "0190a219-7c00-7000-0000-000000000041", "Recovered Record", "rebuildtoken")
	result, err := index.NewService(scanner, store).Search(context.Background(), root, "rebuildtoken", 20)
	if err != nil {
		t.Fatal(err)
	}
	if !result.State.Rebuilt || len(result.Results) != 1 || result.Results[0].Title != "Recovered Record" {
		t.Fatalf("recovered search = %#v", result)
	}
}

func newWorkspace(t *testing.T) (string, *workspace.Service) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(t.TempDir(), "cache")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CACHE_HOME", cache)
	git := testGit{root: root}
	scanner := workspace.NewService(git)
	if _, err := scanner.Init(context.Background(), root, false); err != nil {
		t.Fatal(err)
	}
	return root, scanner
}

func writeTestTask(t *testing.T, root, name, id, title, body string) string {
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

func TestLegacyNullSealedRowsRemainSearchable(t *testing.T) {
	root, scanner := newWorkspace(t)
	writeTestTask(t, root, "legacy.md", "0190a219-7c00-7000-8000-000000000051", "Legacy sealed skills", "legacysealedtoken body")
	store, err := Open(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	service := index.NewService(scanner, store)
	result, err := service.Search(context.Background(), root, "legacysealedtoken", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Results) != 1 {
		t.Fatalf("setup search results = %#v, want the legacy task", result.Results)
	}

	// Simulate a database created before the sealed column existed:
	// AutoMigrate added the column afterwards, leaving NULL behind.
	for _, table := range []string{"index_files", "index_search_docs"} {
		if err := store.gorm.Exec("UPDATE " + table + " SET sealed = NULL").Error; err != nil {
			t.Fatal(err)
		}
	}
	// Even before any repair, NULL must read as unsealed in both the
	// search filter and the status counts.
	hits, err := store.Search(context.Background(), "legacysealedtoken", 20, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 {
		t.Fatalf("search with NULL sealed hits = %#v, want the legacy task", hits)
	}
	state, err := store.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state.Documents != 3 {
		t.Fatalf("status documents = %d, want 3 (project, context, task)", state.Documents)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	// Reopening runs the migration backfill, leaving no NULL flags.
	store, err = Open(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, model := range []any{&fileRow{}, &searchRow{}} {
		var nulls int64
		if err := store.gorm.Model(model).Where("sealed IS NULL").Count(&nulls).Error; err != nil {
			t.Fatal(err)
		}
		if nulls != 0 {
			t.Fatalf("legacy NULL sealed rows in %T = %d after reopen, want backfilled", model, nulls)
		}
	}
	result, err = index.NewService(scanner, store).Search(context.Background(), root, "legacysealedtoken", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Results) != 1 || result.State.Documents != 3 {
		t.Fatalf("search after reopen = %#v / state %#v", result.Results, result.State)
	}
}

func TestSearchRejectsBlankQuery(t *testing.T) {
	root, scanner := newWorkspace(t)
	store, err := Open(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	_, err = index.NewService(scanner, store).Search(context.Background(), root, " \t ", 20)
	if !errors.Is(err, index.ErrInvalidQuery) {
		t.Fatalf("blank query error = %v", err)
	}
}
