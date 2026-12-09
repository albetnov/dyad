package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/huh/v2"
	coordsqlite "github.com/albetnov/dyad/internal/coordination/sqlite"
	indexsqlite "github.com/albetnov/dyad/internal/index/sqlite"
)

func TestTeardownPromptCancellationIsNotAnError(t *testing.T) {
	if err := handleTeardownPromptError(huh.ErrUserAborted); err != nil {
		t.Fatalf("cancel returned an error: %v", err)
	}
	other := errors.New("terminal failure")
	if err := handleTeardownPromptError(other); !errors.Is(err, other) {
		t.Fatalf("non-cancellation error changed: %v", err)
	}
}

func TestTeardownCLIRequiresAuthorizationAndPreviewsWithoutWrites(t *testing.T) {
	root := initGitRepo(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	if err := os.MkdirAll(filepath.Join(root, ".dyad", "tasks"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeCLIWorkspaceManifest(t, root)
	if err := os.WriteFile(filepath.Join(root, ".dyad", "tasks", "task.md"), []byte("task"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"teardown", root}, &out, &errOut); code == 0 || !strings.Contains(errOut.String(), "--yes") {
		t.Fatalf("unauthorized teardown exit=%d stderr=%q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	if code := Execute(t.Context(), []string{"teardown", root, "--dry-run", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("preview exit=%d stderr=%q", code, errOut.String())
	}
	var preview struct {
		DryRun  bool `json:"dry_run"`
		Actions []struct {
			Path string `json:"path"`
		} `json:"actions"`
	}
	if err := json.Unmarshal(out.Bytes(), &preview); err != nil || !preview.DryRun || len(preview.Actions) != 1 {
		t.Fatalf("preview=%s error=%v", out.String(), err)
	}
	if !strings.Contains(out.String(), "destroys") {
		t.Fatalf("destructive impact missing: %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad", "tasks", "task.md")); err != nil {
		t.Fatalf("preview removed documents: %v", err)
	}
	indexPath, err := indexsqlite.PathForWorktree(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(indexPath)); !os.IsNotExist(err) {
		t.Fatalf("preview created cache: %v", err)
	}
}

func TestTeardownCLIAppliesWithYesAndReportsOptionalScope(t *testing.T) {
	root := initGitRepo(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	state := filepath.Join(t.TempDir(), "state")
	t.Setenv("XDG_STATE_HOME", state)
	sharedRegistry := filepath.Join(state, "dyad", "new", "registry.sqlite")
	if err := os.MkdirAll(filepath.Dir(sharedRegistry), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sharedRegistry, []byte("shared coordinator registry fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".dyad"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeCLIWorkspaceManifest(t, root)
	if err := os.WriteFile(filepath.Join(root, ".dyad", "important.md"), []byte("task"), 0o600); err != nil {
		t.Fatal(err)
	}
	agents := filepath.Join(root, "AGENTS.md")
	if err := os.WriteFile(agents, []byte("user edited instructions\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mcpConfig := filepath.Join(root, ".cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(mcpConfig), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mcpConfig, []byte(`{"mcpServers":{"dyad_workspace":{"command":"dyad","args":["mcp"]},"other":{"command":"keep"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"teardown", root, "--yes", "--remove-all", "--scope", "user", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("teardown exit=%d stderr=%q", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".dyad")); !os.IsNotExist(err) {
		t.Fatalf("workspace remains: %v", err)
	}
	if !strings.Contains(out.String(), "no user setup ownership manifest") || !strings.Contains(out.String(), "shared across projects") {
		t.Fatalf("optional scope disclosure missing: %s", out.String())
	}
	if data, err := os.ReadFile(sharedRegistry); err != nil || string(data) != "shared coordinator registry fixture" {
		t.Fatalf("shared state was changed: %q err=%v", data, err)
	}
	if data, err := os.ReadFile(agents); err != nil || string(data) != "user edited instructions\n" {
		t.Fatalf("edited instructions were changed: %q err=%v", data, err)
	}
	if data, err := os.ReadFile(mcpConfig); err != nil || !strings.Contains(string(data), `"other"`) {
		t.Fatalf("MCP configuration was changed: %q err=%v", data, err)
	}
}

func writeCLIWorkspaceManifest(t *testing.T, root string) {
	t.Helper()
	manifest := "schema: dyad/workspace@1\nid: 0190a219-7c00-7000-8000-000000000041\ncreated_at: \"2026-12-09T00:00:00Z\"\n"
	if err := os.WriteFile(filepath.Join(root, ".dyad", "manifest.yaml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTeardownLinkedWorktreeKeepsSharedCoordinatorAndOtherIndex(t *testing.T) {
	source := initGitRepo(t)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(t.TempDir(), "cache"))
	state := filepath.Join(t.TempDir(), "state")
	t.Setenv("XDG_STATE_HOME", state)
	var initOut, initErr bytes.Buffer
	if code := Execute(t.Context(), []string{"init", source}, &initOut, &initErr); code != 0 {
		t.Fatalf("workspace init exit=%d stderr=%s", code, initErr.String())
	}
	taskID := "0190a219-7c00-7000-8000-000000000221"
	writeCLITask(t, source, "teardown.md", taskID, "Teardown coordinator retention", "Keep the shared claim fixture.")
	if err := git(source, "add", ".dyad"); err != nil {
		t.Fatal(err)
	}
	if err := git(source, "commit", "-m", "seed teardown workspace"); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(t.TempDir(), "linked")
	if err := exec.Command("git", "-C", source, "worktree", "add", "--detach", linked, "HEAD").Run(); err != nil {
		t.Fatal(err)
	}
	coordinator, sourceIdentity, err := coordsqlite.BootstrapLocal(t.Context(), gitCLI{}, source, state, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if err := coordinator.Close(); err != nil {
		t.Fatal(err)
	}
	linkedCoordinator, linkedIdentity, err := coordsqlite.BootstrapLocal(t.Context(), gitCLI{}, linked, state, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if err := linkedCoordinator.Close(); err != nil {
		t.Fatal(err)
	}
	if sourceIdentity.CoordinatorID != linkedIdentity.CoordinatorID || sourceIdentity.WorktreeID == linkedIdentity.WorktreeID {
		t.Fatalf("linked coordinator identities do not share one domain: source=%+v linked=%+v", sourceIdentity, linkedIdentity)
	}
	var claimOut, claimErr bytes.Buffer
	if code := Execute(t.Context(), []string{"task", "claim", taskID, "--path", source, "--json"}, &claimOut, &claimErr); code != 0 {
		t.Fatalf("claim exit=%d stderr=%q stdout=%q", code, claimErr.String(), claimOut.String())
	}
	var claim struct {
		TaskID  string `json:"task_id"`
		LeaseID string `json:"lease_id"`
	}
	if err := json.Unmarshal(claimOut.Bytes(), &claim); err != nil || claim.TaskID != taskID || claim.LeaseID == "" {
		t.Fatalf("invalid active claim: %+v err=%v", claim, err)
	}
	cachePath := func(root string) string {
		path, err := indexsqlite.PathForWorktree(root)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("derived index"), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	sourceIndex, linkedIndex := cachePath(source), cachePath(linked)
	if filepath.Dir(sourceIndex) == filepath.Dir(linkedIndex) {
		t.Fatal("linked worktree indexes unexpectedly share a path")
	}
	sharedMarker := filepath.Join(state, "dyad", "new", "shared-coordinator.fixture")
	if err := os.MkdirAll(filepath.Dir(sharedMarker), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sharedMarker, []byte("live shared claim fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	commonGit := filepath.Join(source, ".git", "dyad")
	identity := filepath.Join(commonGit, "coordinator-id")
	var out, errOut bytes.Buffer
	if code := Execute(t.Context(), []string{"teardown", source, "--yes"}, &out, &errOut); code != 0 {
		t.Fatalf("teardown exit=%d stderr=%q", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(source, ".dyad")); !os.IsNotExist(err) {
		t.Fatalf("selected workspace remains: %v", err)
	}
	if _, err := os.Stat(filepath.Join(linked, ".dyad", "tasks", "teardown.md")); err != nil {
		t.Fatalf("linked workspace changed: %v", err)
	}
	if _, err := os.Stat(sourceIndex); !os.IsNotExist(err) {
		t.Fatalf("selected index remains: %v", err)
	}
	if _, err := os.Stat(linkedIndex); err != nil {
		t.Fatalf("linked index removed: %v", err)
	}
	if data, err := os.ReadFile(sharedMarker); err != nil || string(data) != "live shared claim fixture" {
		t.Fatalf("shared coordinator changed: %q err=%v", data, err)
	}
	if data, err := os.ReadFile(identity); err != nil || strings.TrimSpace(string(data)) != sourceIdentity.CoordinatorID {
		t.Fatalf("Git identity marker changed: %q err=%v", data, err)
	}
	for _, root := range []string{source, linked} {
		store, identity, err := coordsqlite.OpenLocal(context.Background(), gitCLI{}, root, state)
		if err != nil {
			t.Fatalf("coordinator did not remain available for %s: %v", root, err)
		}
		if identity.CoordinatorID != sourceIdentity.CoordinatorID {
			t.Fatalf("coordinator identity changed for %s: %+v", root, identity)
		}
		leases, err := store.Leases(context.Background())
		if err != nil {
			t.Fatalf("read retained claims for %s: %v", root, err)
		}
		if leases[taskID].LeaseID != claim.LeaseID {
			t.Fatalf("active claim changed for %s: %+v", root, leases)
		}
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
