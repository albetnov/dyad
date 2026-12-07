package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/albetnov/dyad/internal/coordination"
)

type testGitDirectories struct {
	gitDir    string
	commonDir string
}

func (g testGitDirectories) GitDir(context.Context, string) (string, error) { return g.gitDir, nil }
func (g testGitDirectories) GitCommonDir(context.Context, string) (string, error) {
	return g.commonDir, nil
}

func TestBootstrapOpenAndLinkedWorktreeIdentity(t *testing.T) {
	root := t.TempDir()
	common := filepath.Join(root, ".git")
	if err := os.Mkdir(common, 0o755); err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	git := testGitDirectories{gitDir: common, commonDir: common}
	confirmCalls := 0
	store, first, err := BootstrapLocal(context.Background(), git, root, state, func() bool {
		confirmCalls++
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if confirmCalls != 1 || first.CoordinatorID == "" || first.WorktreeID == "" {
		t.Fatalf("bootstrap identity=%+v confirm_calls=%d", first, confirmCalls)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	opened, current, err := OpenLocal(context.Background(), git, root, state)
	if err != nil {
		t.Fatal(err)
	}
	if current != first {
		t.Fatalf("opened identity=%+v, want %+v", current, first)
	}
	_ = opened.Close()

	linkedGitDir := filepath.Join(common, "worktrees", "linked")
	if err := os.MkdirAll(linkedGitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linked := testGitDirectories{gitDir: linkedGitDir, commonDir: common}
	linkedStore, second, err := BootstrapLocal(context.Background(), linked, root, state, func() bool {
		t.Fatalf("joining an existing local coordinator must not request a no-worker acknowledgement")
		return false
	})
	if err != nil {
		t.Fatal(err)
	}
	defer linkedStore.Close()
	if second.CoordinatorID != first.CoordinatorID || second.WorktreeID == first.WorktreeID {
		t.Fatalf("linked worktree identity=%+v, first=%+v", second, first)
	}
}

func TestCopiedGitIdentityGetsIndependentCoordinator(t *testing.T) {
	state := t.TempDir()
	firstRoot := t.TempDir()
	firstCommon := filepath.Join(firstRoot, ".git")
	if err := os.Mkdir(firstCommon, 0o755); err != nil {
		t.Fatal(err)
	}
	firstGit := testGitDirectories{gitDir: firstCommon, commonDir: firstCommon}
	firstStore, first, err := BootstrapLocal(context.Background(), firstGit, firstRoot, state, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	_ = firstStore.Close()

	cloneRoot := t.TempDir()
	cloneCommon := filepath.Join(cloneRoot, ".git")
	if err := os.Mkdir(cloneCommon, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"coordinator-id", "worktree-id"} {
		source := coordinatorIdentityPath(firstCommon)
		if name == "worktree-id" {
			source = worktreeIdentityPath(firstCommon)
		}
		raw, err := os.ReadFile(source)
		if err != nil {
			t.Fatal(err)
		}
		target := coordinatorIdentityPath(cloneCommon)
		if name == "worktree-id" {
			target = worktreeIdentityPath(cloneCommon)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cloneGit := testGitDirectories{gitDir: cloneCommon, commonDir: cloneCommon}
	if _, _, err := OpenLocal(context.Background(), cloneGit, cloneRoot, state); !errors.Is(err, coordination.ErrIdentityConflict) {
		t.Fatalf("copied Git metadata error = %v, want identity conflict", err)
	}
	cloneStore, clone, err := RecoverLocal(context.Background(), cloneGit, cloneRoot, state, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	defer cloneStore.Close()
	if clone.CoordinatorID == first.CoordinatorID {
		t.Fatalf("copied clone reused coordinator ID %s", clone.CoordinatorID)
	}
}

func TestMissingCoordinatorDatabaseRequiresAcknowledgedRecovery(t *testing.T) {
	root := t.TempDir()
	common := filepath.Join(root, ".git")
	if err := os.Mkdir(common, 0o755); err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	git := testGitDirectories{gitDir: common, commonDir: common}
	store, identity, err := BootstrapLocal(context.Background(), git, root, state, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	_ = store.Close()
	path := filepath.Join(domainDir(state, identity.CoordinatorID), "coordinator.sqlite")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := OpenLocal(context.Background(), git, root, state); !errors.Is(err, coordination.ErrUnavailable) {
		t.Fatalf("missing coordinator state error = %v, want unavailable", err)
	}
	if _, _, err := RecoverLocal(context.Background(), git, root, state, func() bool { return false }); !errors.Is(err, coordination.ErrAcknowledgementRequired) {
		t.Fatalf("unacknowledged recovery error = %v", err)
	}
	recovered, got, err := RecoverLocal(context.Background(), git, root, state, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	if got.CoordinatorID != identity.CoordinatorID || got.WorktreeID != identity.WorktreeID {
		t.Fatalf("recovered identity=%+v, want %+v", got, identity)
	}
}

func TestTotalCoordinatorStateLossRequiresAcknowledgementAndCreatesNewIdentity(t *testing.T) {
	root := t.TempDir()
	common := filepath.Join(root, ".git")
	if err := os.Mkdir(common, 0o755); err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	git := testGitDirectories{gitDir: common, commonDir: common}
	store, original, err := BootstrapLocal(context.Background(), git, root, state, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(common, "dyad")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(state, "dyad")); err != nil {
		t.Fatal(err)
	}

	if _, _, err := RecoverLocal(context.Background(), git, root, state, func() bool { return false }); !errors.Is(err, coordination.ErrAcknowledgementRequired) {
		t.Fatalf("unacknowledged total-loss recovery error = %v, want acknowledgement required", err)
	}
	if _, err := os.Stat(filepath.Join(common, "dyad")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unacknowledged recovery mutated Git identity evidence: %v", err)
	}
	if _, err := os.Stat(filepath.Join(state, "dyad")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unacknowledged recovery recreated XDG state: %v", err)
	}

	recovered, identity, err := RecoverLocal(context.Background(), git, root, state, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	if identity.CoordinatorID == original.CoordinatorID || identity.WorktreeID == original.WorktreeID {
		t.Fatalf("total-loss recovery reused old identities: got %+v, original %+v", identity, original)
	}
}

func TestCorruptCoordinatorDatabaseIsQuarantinedBeforeRecovery(t *testing.T) {
	root := t.TempDir()
	common := filepath.Join(root, ".git")
	if err := os.Mkdir(common, 0o755); err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	git := testGitDirectories{gitDir: common, commonDir: common}
	store, identity, err := BootstrapLocal(context.Background(), git, root, state, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	database := filepath.Join(domainDir(state, identity.CoordinatorID), "coordinator.sqlite")
	if err := os.WriteFile(database, []byte("not a SQLite database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := OpenLocal(context.Background(), git, root, state); !errors.Is(err, coordination.ErrUnavailable) {
		t.Fatalf("open corrupt coordinator error = %v, want unavailable", err)
	}
	recovered, _, err := RecoverLocal(context.Background(), git, root, state, func() bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	defer recovered.Close()
	backups, err := filepath.Glob(database + ".recovery-*")
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 {
		t.Fatalf("corrupt coordinator backups = %v, want one preserved file", backups)
	}
	opened, _, err := OpenLocal(context.Background(), git, root, state)
	if err != nil {
		t.Fatalf("open recovered coordinator: %v", err)
	}
	if err := opened.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestCoordinatorStateCannotBeStoredInsideRepository(t *testing.T) {
	root := t.TempDir()
	common := filepath.Join(root, ".git")
	if err := os.Mkdir(common, 0o755); err != nil {
		t.Fatal(err)
	}
	git := testGitDirectories{gitDir: common, commonDir: common}
	if _, _, err := BootstrapLocal(context.Background(), git, root, root, func() bool { return true }); err == nil {
		t.Fatal("bootstrap unexpectedly accepted repository-local coordinator state")
	}
}
