package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/coordination"
	"github.com/google/uuid"
)

type identityMarker struct {
	CoordinatorID string `json:"coordinator_id"`
	CommonDir     string `json:"common_dir"`
}

// OpenLocal resolves existing Git-local identities and operational state. It
// never initializes missing coordinator state implicitly.
func OpenLocal(ctx context.Context, git coordination.GitDirectories, root, stateRoot string) (*Store, coordination.LocalIdentity, error) {
	if err := validateStateRoot(root, stateRoot); err != nil {
		return nil, coordination.LocalIdentity{}, err
	}
	identity, err := resolveGitIdentity(ctx, git, root)
	if err != nil {
		return nil, coordination.LocalIdentity{}, err
	}
	if identity.CoordinatorID == "" || identity.WorktreeID == "" {
		return nil, coordination.LocalIdentity{}, coordination.ErrBootstrapNeeded
	}
	registry, err := OpenRegistry(ctx, RegistryPath(stateRoot), false)
	if err != nil {
		return nil, coordination.LocalIdentity{}, fmt.Errorf("%w: open local identity registry: %v", coordination.ErrUnavailable, err)
	}
	defer registry.Close()
	boundDir, found, err := registry.ByID(ctx, identity.CoordinatorID)
	if err != nil {
		return nil, coordination.LocalIdentity{}, fmt.Errorf("%w: read local identity binding: %v", coordination.ErrUnavailable, err)
	}
	if !found {
		return nil, coordination.LocalIdentity{}, coordination.ErrUnavailable
	}
	if boundDir != identity.CommonDir {
		return nil, coordination.LocalIdentity{}, coordination.ErrIdentityConflict
	}
	store, err := openDomain(ctx, identity, stateRoot)
	if err != nil {
		return nil, coordination.LocalIdentity{}, err
	}
	return store, identity, nil
}

// BootstrapLocal creates the local coordinator after confirmation that no
// prior coordinator workers need protection. If this is an already known
// domain, it only adds a missing linked-worktree identity.
func BootstrapLocal(ctx context.Context, git coordination.GitDirectories, root, stateRoot string, confirm func() bool) (*Store, coordination.LocalIdentity, error) {
	if err := validateStateRoot(root, stateRoot); err != nil {
		return nil, coordination.LocalIdentity{}, err
	}
	identity, err := resolveGitIdentity(ctx, git, root)
	if err != nil {
		return nil, coordination.LocalIdentity{}, err
	}
	if identity.CoordinatorID != "" {
		store, existing, openErr := openKnownDomain(ctx, identity, stateRoot)
		if openErr != nil {
			return nil, coordination.LocalIdentity{}, fmt.Errorf("%w: coordinator state already has identity evidence; use explicit recovery", coordination.ErrUnavailable)
		}
		if existing.WorktreeID == "" {
			worktreeID, err := newLocalID()
			if err != nil {
				_ = store.Close()
				return nil, coordination.LocalIdentity{}, err
			}
			if err := writeIdentityFile(worktreeIdentityPath(existing.GitDir), worktreeID, "", false); err != nil {
				_ = store.Close()
				return nil, coordination.LocalIdentity{}, err
			}
			existing.WorktreeID = worktreeID
		}
		return store, existing, nil
	}
	if identity.WorktreeID != "" {
		return nil, coordination.LocalIdentity{}, fmt.Errorf("%w: worktree identity exists without its coordinator; run explicit recovery", coordination.ErrUnavailable)
	}
	if confirm == nil || !confirm() {
		return nil, coordination.LocalIdentity{}, coordination.ErrAcknowledgementRequired
	}
	coordinatorID, err := newLocalID()
	if err != nil {
		return nil, coordination.LocalIdentity{}, fmt.Errorf("generate local coordinator identity: %w", err)
	}
	worktreeID, err := newLocalID()
	if err != nil {
		return nil, coordination.LocalIdentity{}, fmt.Errorf("generate local worktree identity: %w", err)
	}
	identity.CoordinatorID = coordinatorID
	identity.WorktreeID = worktreeID
	if err := writeIdentityFile(coordinatorIdentityPath(identity.CommonDir), coordinatorID, "", false); err != nil {
		return nil, coordination.LocalIdentity{}, err
	}
	if err := writeIdentityFile(worktreeIdentityPath(identity.GitDir), worktreeID, "", false); err != nil {
		return nil, coordination.LocalIdentity{}, err
	}
	registry, err := OpenRegistry(ctx, RegistryPath(stateRoot), true)
	if err != nil {
		return nil, coordination.LocalIdentity{}, fmt.Errorf("open identity registry for bootstrap: %w", err)
	}
	defer registry.Close()
	if err := registry.Bind(ctx, coordinatorID, identity.CommonDir, false); err != nil {
		return nil, coordination.LocalIdentity{}, fmt.Errorf("bind new coordinator identity: %w", err)
	}
	store, err := createDomain(ctx, identity, stateRoot)
	if err != nil {
		return nil, coordination.LocalIdentity{}, err
	}
	return store, identity, nil
}

// RecoverLocal restores a known or new local coordination domain after an
// explicit acknowledgement that no prior worker remains. Corrupt databases
// are moved aside for inspection before an empty coordinator is created.
func RecoverLocal(ctx context.Context, git coordination.GitDirectories, root, stateRoot string, confirm func() bool) (*Store, coordination.LocalIdentity, error) {
	if confirm == nil || !confirm() {
		return nil, coordination.LocalIdentity{}, coordination.ErrAcknowledgementRequired
	}
	if err := validateStateRoot(root, stateRoot); err != nil {
		return nil, coordination.LocalIdentity{}, err
	}
	identity, err := resolveGitIdentity(ctx, git, root)
	if err != nil {
		return nil, coordination.LocalIdentity{}, err
	}
	registryPath := RegistryPath(stateRoot)
	registry, err := OpenRegistry(ctx, registryPath, false)
	if err != nil {
		if !IsCorrupt(err) && !errors.Is(err, coordination.ErrUnavailable) {
			return nil, coordination.LocalIdentity{}, fmt.Errorf("open identity registry for recovery: %w", err)
		}
		if IsCorrupt(err) {
			if quarantineErr := quarantine(registryPath); quarantineErr != nil {
				return nil, coordination.LocalIdentity{}, fmt.Errorf("preserve corrupt identity registry: %w", quarantineErr)
			}
		}
		registry, err = OpenRegistry(ctx, registryPath, true)
		if err != nil {
			return nil, coordination.LocalIdentity{}, fmt.Errorf("recreate identity registry: %w", err)
		}
	}
	defer registry.Close()

	byCommon, hasCommon, err := registry.ByCommonDir(ctx, identity.CommonDir)
	if err != nil {
		return nil, coordination.LocalIdentity{}, err
	}
	idBinding, hasID, err := registry.ByID(ctx, identity.CoordinatorID)
	if err != nil {
		return nil, coordination.LocalIdentity{}, err
	}
	rotateWorktree := false
	switch {
	case hasCommon:
		if identity.CoordinatorID != byCommon {
			replace := identity.CoordinatorID != ""
			if err := writeIdentityFile(coordinatorIdentityPath(identity.CommonDir), byCommon, identity.CoordinatorID, replace); err != nil {
				return nil, coordination.LocalIdentity{}, err
			}
		}
		identity.CoordinatorID = byCommon
	case hasID && idBinding != identity.CommonDir:
		if _, statErr := os.Stat(idBinding); statErr == nil {
			// A copied Git metadata directory must not join the original clone's
			// coordination domain. Give this clone a new local identity.
			newID, err := newLocalID()
			if err != nil {
				return nil, coordination.LocalIdentity{}, err
			}
			if identity.CoordinatorID == "" {
				return nil, coordination.LocalIdentity{}, coordination.ErrIdentityConflict
			}
			if err := writeIdentityFile(coordinatorIdentityPath(identity.CommonDir), newID, identity.CoordinatorID, true); err != nil {
				return nil, coordination.LocalIdentity{}, err
			}
			identity.CoordinatorID = newID
			rotateWorktree = true
		} else if errors.Is(statErr, os.ErrNotExist) {
			// Explicit recovery permits rebinding a moved common Git directory.
		} else {
			return nil, coordination.LocalIdentity{}, fmt.Errorf("inspect previous Git common directory: %w", statErr)
		}
	case identity.CoordinatorID == "":
		newID, err := newLocalID()
		if err != nil {
			return nil, coordination.LocalIdentity{}, err
		}
		identity.CoordinatorID = newID
		if err := writeIdentityFile(coordinatorIdentityPath(identity.CommonDir), newID, "", false); err != nil {
			return nil, coordination.LocalIdentity{}, err
		}
	}
	if rotateWorktree && identity.WorktreeID != "" {
		newWorktreeID, err := newLocalID()
		if err != nil {
			return nil, coordination.LocalIdentity{}, err
		}
		if err := writeIdentityFile(worktreeIdentityPath(identity.GitDir), newWorktreeID, identity.WorktreeID, true); err != nil {
			return nil, coordination.LocalIdentity{}, err
		}
		identity.WorktreeID = newWorktreeID
	}
	if identity.WorktreeID == "" {
		worktreeID, err := newLocalID()
		if err != nil {
			return nil, coordination.LocalIdentity{}, err
		}
		identity.WorktreeID = worktreeID
		if err := writeIdentityFile(worktreeIdentityPath(identity.GitDir), worktreeID, "", false); err != nil {
			return nil, coordination.LocalIdentity{}, err
		}
	}
	allowRebind := hasID && idBinding != identity.CommonDir && !hasCommon
	if err := registry.Bind(ctx, identity.CoordinatorID, identity.CommonDir, allowRebind); err != nil {
		return nil, coordination.LocalIdentity{}, fmt.Errorf("restore coordinator identity binding: %w", err)
	}
	store, err := recoverDomain(ctx, identity, stateRoot)
	if err != nil {
		return nil, coordination.LocalIdentity{}, err
	}
	return store, identity, nil
}

func openKnownDomain(ctx context.Context, identity coordination.LocalIdentity, stateRoot string) (*Store, coordination.LocalIdentity, error) {
	if identity.CoordinatorID == "" {
		return nil, identity, coordination.ErrBootstrapNeeded
	}
	registry, err := OpenRegistry(ctx, RegistryPath(stateRoot), false)
	if err != nil {
		return nil, identity, err
	}
	defer registry.Close()
	bound, ok, err := registry.ByID(ctx, identity.CoordinatorID)
	if err != nil || !ok || bound != identity.CommonDir {
		if err != nil {
			return nil, identity, err
		}
		return nil, identity, coordination.ErrUnavailable
	}
	store, err := openDomain(ctx, identity, stateRoot)
	if err != nil {
		return nil, identity, err
	}
	return store, identity, nil
}

func openDomain(ctx context.Context, identity coordination.LocalIdentity, stateRoot string) (*Store, error) {
	dir := domainDir(stateRoot, identity.CoordinatorID)
	marker, err := readMarker(filepath.Join(dir, "identity.json"))
	if err != nil {
		return nil, fmt.Errorf("%w: coordinator identity marker is missing or invalid", coordination.ErrUnavailable)
	}
	if marker.CoordinatorID != identity.CoordinatorID || marker.CommonDir != identity.CommonDir {
		return nil, coordination.ErrIdentityConflict
	}
	store, err := Open(ctx, filepath.Join(dir, "coordinator.sqlite"))
	if err != nil {
		return nil, fmt.Errorf("%w: open coordinator database: %v", coordination.ErrUnavailable, err)
	}
	if err := store.CheckIdentity(ctx, identity); err != nil {
		_ = store.Close()
		return nil, err
	}
	return store, nil
}

func createDomain(ctx context.Context, identity coordination.LocalIdentity, stateRoot string) (*Store, error) {
	dir := domainDir(stateRoot, identity.CoordinatorID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create coordinator state directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, fmt.Errorf("protect coordinator state directory: %w", err)
	}
	store, err := Create(ctx, filepath.Join(dir, "coordinator.sqlite"))
	if err != nil {
		return nil, fmt.Errorf("create coordinator database: %w", err)
	}
	if err := store.SetIdentity(ctx, identity); err != nil {
		_ = store.Close()
		return nil, err
	}
	if err := writeMarker(filepath.Join(dir, "identity.json"), identityMarker{CoordinatorID: identity.CoordinatorID, CommonDir: identity.CommonDir}); err != nil {
		_ = store.Close()
		return nil, err
	}
	return store, nil
}

func recoverDomain(ctx context.Context, identity coordination.LocalIdentity, stateRoot string) (*Store, error) {
	dir := domainDir(stateRoot, identity.CoordinatorID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create coordinator state directory for recovery: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, fmt.Errorf("protect coordinator state directory: %w", err)
	}
	database := filepath.Join(dir, "coordinator.sqlite")
	store, err := Open(ctx, database)
	if err != nil {
		if !errors.Is(err, coordination.ErrUnavailable) && !IsCorrupt(err) {
			return nil, fmt.Errorf("coordinator database needs manual inspection: %w", err)
		}
		if IsCorrupt(err) {
			if quarantineErr := quarantine(database); quarantineErr != nil {
				return nil, fmt.Errorf("preserve corrupt coordinator database: %w", quarantineErr)
			}
		}
		store, err = Create(ctx, database)
		if err != nil {
			return nil, fmt.Errorf("create recovered coordinator database: %w", err)
		}
	}
	storedID, storedDir, err := store.Identity(ctx)
	if err != nil {
		_ = store.Close()
		return nil, err
	}
	if storedID != "" && storedID != identity.CoordinatorID {
		_ = store.Close()
		return nil, coordination.ErrIdentityConflict
	}
	if storedDir != "" && storedDir != identity.CommonDir {
		if _, statErr := os.Stat(storedDir); statErr == nil {
			_ = store.Close()
			return nil, coordination.ErrIdentityConflict
		} else if !errors.Is(statErr, os.ErrNotExist) {
			_ = store.Close()
			return nil, fmt.Errorf("inspect previous coordinator directory: %w", statErr)
		}
	}
	if err := store.SetIdentity(ctx, identity); err != nil {
		_ = store.Close()
		return nil, err
	}
	if err := writeMarker(filepath.Join(dir, "identity.json"), identityMarker{CoordinatorID: identity.CoordinatorID, CommonDir: identity.CommonDir}); err != nil {
		_ = store.Close()
		return nil, err
	}
	return store, nil
}

func resolveGitIdentity(ctx context.Context, git coordination.GitDirectories, root string) (coordination.LocalIdentity, error) {
	gitDir, err := git.GitDir(ctx, root)
	if err != nil {
		return coordination.LocalIdentity{}, fmt.Errorf("discover worktree Git directory: %w", err)
	}
	commonDir, err := git.GitCommonDir(ctx, root)
	if err != nil {
		return coordination.LocalIdentity{}, fmt.Errorf("discover shared Git common directory: %w", err)
	}
	gitDir, err = canonicalDirectory(gitDir)
	if err != nil {
		return coordination.LocalIdentity{}, fmt.Errorf("resolve worktree Git directory: %w", err)
	}
	commonDir, err = canonicalDirectory(commonDir)
	if err != nil {
		return coordination.LocalIdentity{}, fmt.Errorf("resolve shared Git common directory: %w", err)
	}
	coordinatorID, _, err := readIdentityFile(coordinatorIdentityPath(commonDir))
	if err != nil {
		return coordination.LocalIdentity{}, err
	}
	worktreeID, _, err := readIdentityFile(worktreeIdentityPath(gitDir))
	if err != nil {
		return coordination.LocalIdentity{}, err
	}
	return coordination.LocalIdentity{CoordinatorID: coordinatorID, WorktreeID: worktreeID, GitDir: gitDir, CommonDir: commonDir}, nil
}

func canonicalDirectory(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", resolved)
	}
	return filepath.Clean(resolved), nil
}

func validateStateRoot(root, stateRoot string) error {
	root, err := canonicalDirectory(root)
	if err != nil {
		return fmt.Errorf("resolve repository root for coordinator state: %w", err)
	}
	statePath, err := filepath.Abs(stateRoot)
	if err != nil {
		return fmt.Errorf("resolve coordinator state root: %w", err)
	}
	resolved, err := canonicalPathForCreate(statePath)
	if err != nil {
		return fmt.Errorf("resolve coordinator state root: %w", err)
	}
	coordPath := filepath.Join(resolved, "dyad", "new")
	if pathWithin(root, coordPath) {
		return fmt.Errorf("coordinator state resolves inside the repository; choose an XDG state path outside the checkout")
	}
	return nil
}

func canonicalPathForCreate(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	current := abs
	var suffix []string
	for {
		resolved, evalErr := filepath.EvalSymlinks(current)
		if evalErr == nil {
			for index := len(suffix) - 1; index >= 0; index-- {
				resolved = filepath.Join(resolved, suffix[index])
			}
			return filepath.Clean(resolved), nil
		}
		if !errors.Is(evalErr, os.ErrNotExist) {
			return "", evalErr
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", evalErr
		}
		suffix = append(suffix, filepath.Base(current))
		current = parent
	}
}

func pathWithin(root, candidate string) bool {
	relative, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)))
}

func coordinatorIdentityPath(commonDir string) string {
	return filepath.Join(commonDir, "dyad", "coordinator-id")
}
func worktreeIdentityPath(gitDir string) string { return filepath.Join(gitDir, "dyad", "worktree-id") }
func domainDir(stateRoot, coordinatorID string) string {
	return filepath.Join(coordination.CoordinatorStateDir(stateRoot), "coordinators", coordinatorID)
}

func readIdentityFile(path string) (string, bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("inspect local identity %s: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", true, fmt.Errorf("local identity %s is not a regular file", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", true, fmt.Errorf("read local identity %s: %w", path, err)
	}
	id := strings.TrimSpace(string(raw))
	parsed, err := uuid.Parse(id)
	if err != nil || parsed.Version() != 4 || parsed.String() != id {
		return "", true, fmt.Errorf("local identity %s is invalid; run explicit recovery", path)
	}
	return id, true, nil
}

func writeIdentityFile(path, id, expectedOld string, replace bool) error {
	dir := filepath.Dir(path)
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("create local Git identity directory: %w", err)
	}
	dirInfo, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("inspect local Git identity directory: %w", err)
	}
	if dirInfo.Mode()&os.ModeSymlink != 0 || !dirInfo.IsDir() {
		return fmt.Errorf("local Git identity directory is not a real directory")
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("protect local Git identity directory: %w", err)
	}
	if !replace {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return fmt.Errorf("create local Git identity: %w", err)
		}
		if _, err := file.WriteString(id + "\n"); err != nil {
			_ = file.Close()
			return fmt.Errorf("write local Git identity: %w", err)
		}
		if err := file.Sync(); err != nil {
			_ = file.Close()
			return fmt.Errorf("sync local Git identity: %w", err)
		}
		if err := file.Close(); err != nil {
			return fmt.Errorf("close local Git identity: %w", err)
		}
		return nil
	}
	current, exists, err := readIdentityFile(path)
	if err != nil {
		return err
	}
	if !exists || current != expectedOld {
		return coordination.ErrIdentityConflict
	}
	temporary, err := os.CreateTemp(dir, ".dyad-identity-*")
	if err != nil {
		return fmt.Errorf("create local identity temporary file: %w", err)
	}
	tmp := temporary.Name()
	defer os.Remove(tmp)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.WriteString(id + "\n"); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	latest, exists, err := readIdentityFile(path)
	if err != nil || !exists || latest != expectedOld {
		return coordination.ErrIdentityConflict
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace local Git identity: %w", err)
	}
	return nil
}

func newLocalID() (string, error) {
	id, err := uuid.NewRandom()
	if err != nil {
		return "", err
	}
	return id.String(), nil
}

func readMarker(path string) (identityMarker, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return identityMarker{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return identityMarker{}, fmt.Errorf("coordinator identity marker is not a regular file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return identityMarker{}, err
	}
	var marker identityMarker
	if err := json.Unmarshal(raw, &marker); err != nil {
		return identityMarker{}, err
	}
	return marker, nil
}

func writeMarker(path string, marker identityMarker) error {
	raw, err := json.Marshal(marker)
	if err != nil {
		return fmt.Errorf("encode coordinator marker: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create coordinator marker directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fmt.Errorf("protect coordinator marker directory: %w", err)
	}
	temporary, err := os.CreateTemp(dir, ".dyad-marker-*")
	if err != nil {
		return fmt.Errorf("create coordinator marker temporary file: %w", err)
	}
	tmp := temporary.Name()
	defer os.Remove(tmp)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(append(raw, '\n')); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("install coordinator marker: %w", err)
	}
	return nil
}

func quarantine(path string) error {
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	backup := path + ".recovery-" + time.Now().UTC().Format("20060102T150405.000000000Z")
	if err := os.Rename(path, backup); err != nil {
		return err
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Lstat(path + suffix); err == nil {
			if err := os.Rename(path+suffix, backup+suffix); err != nil {
				return err
			}
		}
	}
	return nil
}
