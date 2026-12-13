package setup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/albetnov/dyad/internal/document"
	indexsqlite "github.com/albetnov/dyad/internal/index/sqlite"
	"github.com/google/uuid"
	"github.com/tailscale/hujson"
)

// TeardownOptions selects optional agent configuration removal.
type TeardownOptions struct {
	RemoveAll    bool
	Scope        string
	ExpectedPlan string
}

// TeardownResult describes a preview or applied teardown.
type TeardownResult struct {
	Root       string   `json:"root"`
	DryRun     bool     `json:"dry_run"`
	RemoveAll  bool     `json:"remove_all"`
	Scope      string   `json:"scope"`
	PlanDigest string   `json:"plan_digest"`
	Actions    []Action `json:"actions"`
	Completed  []string `json:"completed,omitempty"`
	Conflicts  []string `json:"conflicts,omitempty"`
	Notes      []string `json:"notes"`
}

type teardownFile struct {
	rootPath    string
	rootRel     string
	path        string
	rootInfo    fs.FileInfo
	objectInfo  fs.FileInfo
	before      []byte
	after       []byte
	mode        fs.FileMode
	remove      bool
	description string
	finalize    bool
}

type teardownTree struct {
	rootPath   string
	rootRel    string
	path       string
	digest     string
	rootInfo   fs.FileInfo
	objectInfo fs.FileInfo
	action     string
}

type teardownPlan struct {
	files     []teardownFile
	trees     []teardownTree
	actions   []Action
	conflicts []string
	notes     []string
}

// Teardown previews and applies removal. Every file and tree is planned before
// the first change; an expected digest binds apply to the reviewed preview.
func (s *Service) Teardown(ctx context.Context, start string, dryRun bool, options TeardownOptions) (TeardownResult, error) {
	root, err := s.git.TopLevel(ctx, start)
	if err != nil {
		return TeardownResult{}, fmt.Errorf("discover Git repository: %w", err)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return TeardownResult{}, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return TeardownResult{}, fmt.Errorf("resolve repository path: %w", err)
	}
	scope := options.Scope
	if scope == "" {
		scope = "project"
	}
	if scope != "project" && scope != "user" {
		return TeardownResult{}, fmt.Errorf("scope must be project or user")
	}
	plan := teardownPlan{}
	if options.RemoveAll {
		files, actions, conflicts, notes, err := s.planAgentTeardown(root, scope)
		if err != nil {
			return TeardownResult{}, err
		}
		plan.files = append(plan.files, files...)
		plan.actions = append(plan.actions, actions...)
		plan.conflicts = append(plan.conflicts, conflicts...)
		plan.notes = append(plan.notes, notes...)
		files, actions, conflicts, notes, err = s.planMCPTeardown(root, MCPScope(scope))
		if err != nil {
			return TeardownResult{}, err
		}
		plan.files = append(plan.files, files...)
		plan.actions = append(plan.actions, actions...)
		plan.conflicts = append(plan.conflicts, conflicts...)
		plan.notes = append(plan.notes, notes...)
		files, actions, conflicts, notes, err = s.planHooksTeardown(root, MCPScope(scope))
		if err != nil {
			return TeardownResult{}, err
		}
		plan.files = append(plan.files, files...)
		plan.actions = append(plan.actions, actions...)
		plan.conflicts = append(plan.conflicts, conflicts...)
		plan.notes = append(plan.notes, notes...)
	}
	workspaceConflict, workspaceExists, err := validateTeardownWorkspace(root)
	if err != nil {
		return TeardownResult{}, err
	}
	if workspaceConflict != "" {
		plan.conflicts = append(plan.conflicts, workspaceConflict)
	} else if workspaceExists {
		workspaceTree, found, err := planTree(root, filepath.Join(root, ".dyad"), "remove authoritative workspace documents, setup metadata, migrations, and local attachments")
		if err != nil {
			return TeardownResult{}, err
		}
		if found {
			plan.trees = append(plan.trees, workspaceTree)
			plan.notes = append(plan.notes, "DESTRUCTIVE: deleting .dyad/ destroys authoritative tasks, decisions, releases, migrations, and any local attachments it contains")
		}
	} else {
		plan.notes = append(plan.notes, "workspace documents are already absent")
	}
	cacheRoot, indexDir, err := indexsqlite.WorktreeIndexLocation(root)
	if err != nil {
		return TeardownResult{}, fmt.Errorf("resolve worktree index: %w", err)
	}
	indexTree, found, err := planTree(cacheRoot, indexDir, "remove this worktree's disposable search index")
	if err != nil {
		return TeardownResult{}, fmt.Errorf("inspect worktree index: %w", err)
	}
	if found {
		plan.trees = append(plan.trees, indexTree)
	} else {
		plan.notes = append(plan.notes, "worktree search index is already absent")
	}
	if len(plan.trees) > 0 && !teardownNoReplaceRenameAvailable() {
		plan.conflicts = append(plan.conflicts, "this platform has no safe atomic no-replace directory quarantine; teardown preserved all targets")
	}
	plan.notes = append(plan.notes, "local coordinator database, claims, shared registry, and Git identity markers are retained because they may be shared with linked worktrees or active workers")
	if options.RemoveAll && scope == "user" {
		plan.notes = append(plan.notes, "user-scoped instructions, skills, and MCP settings are shared across projects; this preview lists every selected user-level target")
	}
	sort.Slice(plan.files, func(i, j int) bool {
		if plan.files[i].finalize != plan.files[j].finalize {
			return !plan.files[i].finalize
		}
		return plan.files[i].path < plan.files[j].path
	})
	sort.Slice(plan.actions, func(i, j int) bool {
		if plan.actions[i].Path == plan.actions[j].Path {
			return plan.actions[i].Action < plan.actions[j].Action
		}
		return plan.actions[i].Path < plan.actions[j].Path
	})
	sort.Strings(plan.conflicts)
	sort.Strings(plan.notes)
	result := TeardownResult{Root: root, DryRun: dryRun, RemoveAll: options.RemoveAll, Scope: scope, Actions: plan.actions, Conflicts: plan.conflicts, Notes: plan.notes, Completed: []string{}}
	for _, target := range plan.files {
		description := target.description
		if description == "" {
			description = fileAction(target)
		}
		result.Actions = append(result.Actions, Action{Path: target.path, Action: description})
	}
	for _, target := range plan.trees {
		result.Actions = append(result.Actions, Action{Path: target.path, Action: target.action})
	}
	result.PlanDigest = teardownDigest(root, scope, options.RemoveAll, plan)
	if options.ExpectedPlan != "" && options.ExpectedPlan != result.PlanDigest {
		return result, fmt.Errorf("teardown plan changed after preview; review a new preview before applying")
	}
	if dryRun {
		return result, nil
	}
	if len(plan.conflicts) > 0 {
		return result, fmt.Errorf("teardown stopped before changing files because cleanup conflicts require review: %s", strings.Join(plan.conflicts, "; "))
	}
	// Recheck every planned input before any mutation, then each target again at
	// its commit point. Root-relative operations confine deletion to the selected
	// repository, cache directory, or explicitly selected user configuration root.
	if err := verifyTeardownPlan(plan); err != nil {
		return result, err
	}
	if err := preflightTeardownTreeRenames(plan.trees); err != nil {
		return result, err
	}
	if err := verifyTeardownPlan(plan); err != nil {
		return result, err
	}
	result.Completed, err = applyTeardownPlan(plan, s.beforeTeardownTarget)
	if err != nil {
		return result, err
	}
	return result, nil
}

func preflightTeardownTreeRenames(trees []teardownTree) error {
	return preflightTeardownTreeRenamesWith(trees, renameTeardownNoReplace)
}

func preflightTeardownTreeRenamesWith(trees []teardownTree, rename func(string, string, string, fs.FileInfo) error) error {
	for _, target := range trees {
		root, err := openTeardownRoot(target.rootPath, target.rootInfo)
		if err != nil {
			return err
		}
		parent := filepath.Dir(target.rootRel)
		if parent != "." {
			if err := rejectTreePathSymlinks(root, parent); err != nil {
				_ = root.Close()
				return err
			}
			parentInfo, err := root.Stat(parent)
			if err != nil || !parentInfo.IsDir() {
				_ = root.Close()
				if err != nil {
					return fmt.Errorf("inspect quarantine parent for %s: %w", target.path, err)
				}
				return fmt.Errorf("quarantine parent for %s is not a directory", target.path)
			}
		}
		id, err := uuid.NewV7()
		if err != nil {
			_ = root.Close()
			return err
		}
		probe := filepath.Join(parent, ".dyad-teardown-capability-"+id.String())
		moved := probe + "-moved"
		if err := root.Mkdir(probe, 0o700); err != nil {
			_ = root.Close()
			return fmt.Errorf("cannot prepare a private quarantine capability probe beside %s: %w", target.path, err)
		}
		if err := rename(target.rootPath, probe, moved, target.rootInfo); err != nil {
			_ = root.RemoveAll(probe)
			_ = root.Close()
			return fmt.Errorf("filesystem cannot safely quarantine %s; no teardown targets were changed: %w", target.path, err)
		}
		if err := rename(target.rootPath, moved, probe, target.rootInfo); err != nil {
			_ = root.Close()
			return fmt.Errorf("quarantine capability probe for %s moved to %s but could not be restored: %w", target.path, filepath.Join(target.rootPath, moved), err)
		}
		if err := root.RemoveAll(probe); err != nil {
			_ = root.Close()
			return fmt.Errorf("remove quarantine capability probe %s: %w", filepath.Join(target.rootPath, probe), err)
		}
		if err := root.Close(); err != nil {
			return err
		}
	}
	return nil
}

func validateTeardownWorkspace(root string) (string, bool, error) {
	dir := filepath.Join(root, ".dyad")
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("inspect .dyad workspace candidate: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return ".dyad is not a regular directory; preserve it and inspect the path manually", true, nil
	}
	ledger := filepath.Join(dir, "ledger")
	if _, err := os.Lstat(ledger); err == nil {
		return "found .dyad/ledger, the legacy Classic raw mirror; teardown preserves this data, so migrate or archive the Classic ledger and remove it manually before retrying", true, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", true, fmt.Errorf("inspect legacy Classic mirror: %w", err)
	}
	manifestPath := filepath.Join(dir, "manifest.yaml")
	manifestInfo, err := os.Lstat(manifestPath)
	if errors.Is(err, fs.ErrNotExist) {
		return ".dyad exists without a Dyad workspace manifest; teardown cannot identify this directory safely and left it unchanged", true, nil
	}
	if err != nil {
		return "", true, fmt.Errorf("inspect workspace identity manifest: %w", err)
	}
	if manifestInfo.Mode()&os.ModeSymlink != 0 || !manifestInfo.Mode().IsRegular() {
		return ".dyad/manifest.yaml is not a regular file; teardown cannot identify this directory safely and left it unchanged", true, nil
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return "", true, fmt.Errorf("read workspace identity manifest: %w", err)
	}
	fields, _, diagnostics := document.ParseYAMLMapping(".dyad/manifest.yaml", raw)
	if len(diagnostics) != 0 || fields["schema"] != "dyad/workspace@1" {
		return ".dyad/manifest.yaml does not identify a supported Dyad workspace; preserve it and inspect it manually", true, nil
	}
	id, _ := fields["id"].(string)
	parsed, err := uuid.Parse(id)
	if err != nil || parsed.Version() != 7 || parsed.String() != id {
		return ".dyad/manifest.yaml has no canonical Dyad workspace ID; preserve it and inspect it manually", true, nil
	}
	return "", true, nil
}

func applyTeardownPlan(plan teardownPlan, beforeTarget func(int) error) ([]string, error) {
	var completed []string
	index := 0
	for _, target := range plan.files {
		if beforeTarget != nil {
			if err := beforeTarget(index); err != nil {
				return completed, fmt.Errorf("teardown partially applied after %v; stopped at %s: %w", completed, target.path, err)
			}
		}
		index++
		if err := applyTeardownFile(target); err != nil {
			return completed, fmt.Errorf("teardown partially applied after %v; stopped at %s: %w", completed, target.path, err)
		}
		completed = append(completed, target.path)
	}
	for _, target := range plan.trees {
		if beforeTarget != nil {
			if err := beforeTarget(index); err != nil {
				return completed, fmt.Errorf("teardown partially applied after %v; stopped at %s: %w", completed, target.path, err)
			}
		}
		index++
		if err := removeTreeGuarded(target); err != nil {
			return completed, fmt.Errorf("teardown partially applied after %v; stopped at %s: %w", completed, target.path, err)
		}
		completed = append(completed, target.path)
	}
	return completed, nil
}

func teardownDigest(root, scope string, removeAll bool, plan teardownPlan) string {
	h := sha256.New()
	fmt.Fprintf(h, "%q %q %t\n", root, scope, removeAll)
	for _, file := range plan.files {
		var objectIdentity any
		if file.objectInfo != nil {
			objectIdentity = file.objectInfo.Sys()
		}
		fmt.Fprintf(h, "file %q %q %o %t %q %q %x %x\n", file.rootPath, file.rootRel, file.mode, file.remove, fmt.Sprintf("%#v", file.rootInfo.Sys()), fmt.Sprintf("%#v", objectIdentity), sha256.Sum256(file.before), sha256.Sum256(file.after))
	}
	for _, tree := range plan.trees {
		fmt.Fprintf(h, "tree %q %q %q %q %s\n", tree.rootPath, tree.rootRel, fmt.Sprintf("%#v", tree.rootInfo.Sys()), tree.action, tree.digest)
	}
	for _, action := range plan.actions {
		fmt.Fprintf(h, "action %q %q\n", action.Path, action.Action)
	}
	for _, conflict := range plan.conflicts {
		fmt.Fprintf(h, "conflict %q\n", conflict)
	}
	for _, note := range plan.notes {
		fmt.Fprintf(h, "note %q\n", note)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func fileAction(file teardownFile) string {
	if file.remove {
		return "remove setup-owned file"
	}
	return "remove Dyad-managed section; preserve surrounding content"
}

func planTree(anchor, path, action string) (teardownTree, bool, error) {
	anchor, err := filepath.Abs(anchor)
	if err != nil {
		return teardownTree{}, false, err
	}
	anchor, err = filepath.EvalSymlinks(anchor)
	if errors.Is(err, fs.ErrNotExist) {
		return teardownTree{}, false, nil
	}
	if err != nil {
		return teardownTree{}, false, err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return teardownTree{}, false, err
	}
	rel, err := filepath.Rel(anchor, path)
	if err != nil || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return teardownTree{}, false, fmt.Errorf("teardown target %s escapes its safety root", path)
	}
	root, err := os.OpenRoot(anchor)
	if err != nil {
		return teardownTree{}, false, err
	}
	defer root.Close()
	rootInfo, err := root.Stat(".")
	if err != nil {
		return teardownTree{}, false, err
	}
	objectInfo, err := root.Lstat(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return teardownTree{}, false, nil
	}
	if err != nil {
		return teardownTree{}, false, err
	}
	digest, exists, err := safeTreeDigestAt(root, rel)
	if err != nil {
		return teardownTree{}, false, err
	}
	if !exists {
		return teardownTree{}, false, nil
	}
	latestInfo, err := root.Lstat(rel)
	if err != nil {
		return teardownTree{}, false, err
	}
	if !os.SameFile(objectInfo, latestInfo) {
		return teardownTree{}, false, fmt.Errorf("%s changed during teardown preview", path)
	}
	return teardownTree{rootPath: anchor, rootRel: rel, path: path, digest: digest, rootInfo: rootInfo, objectInfo: objectInfo, action: action}, true, nil
}

func safeTreeDigestAt(root *os.Root, path string) (string, bool, error) {
	if err := rejectTreePathSymlinks(root, path); err != nil {
		return "", false, err
	}
	info, err := root.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", false, fmt.Errorf("%s is a symlink; refusing teardown", path)
	}
	if !info.IsDir() {
		return "", false, fmt.Errorf("%s is not a directory; refusing teardown", path)
	}
	h := sha256.New()
	var walk func(*os.Root, string, string) error
	walk = func(currentRoot *os.Root, name, display string) error {
		info, err := currentRoot.Lstat(name)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symlink; refusing teardown", display)
		}
		if info.IsDir() {
			dirRoot, err := currentRoot.OpenRoot(name)
			if err != nil {
				return err
			}
			defer dirRoot.Close()
			opened, err := dirRoot.Stat(".")
			if err != nil || !os.SameFile(info, opened) {
				return fmt.Errorf("%s changed during teardown preview", display)
			}
			fmt.Fprintf(h, "dir %q %o\n", display, info.Mode().Perm())
			entries, err := fs.ReadDir(dirRoot.FS(), ".")
			if err != nil {
				return err
			}
			for _, entry := range entries {
				child := entry.Name()
				if err := walk(dirRoot, child, filepath.Join(display, child)); err != nil {
					return err
				}
			}
			return nil
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file; refusing teardown", display)
		}
		file, err := currentRoot.Open(name)
		if err != nil {
			return err
		}
		opened, err := file.Stat()
		if err != nil {
			_ = file.Close()
			return err
		}
		if !os.SameFile(info, opened) || !opened.Mode().IsRegular() {
			_ = file.Close()
			return fmt.Errorf("%s changed during teardown preview", display)
		}
		data, readErr := io.ReadAll(file)
		closeErr := file.Close()
		if err := errors.Join(readErr, closeErr); err != nil {
			return err
		}
		fmt.Fprintf(h, "file %q %o %x\n", display, info.Mode().Perm(), sha256.Sum256(data))
		return nil
	}
	if err := walk(root, path, "."); err != nil {
		return "", false, err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), true, nil
}

func rejectTreePathSymlinks(root *os.Root, path string) error {
	clean := filepath.Clean(path)
	if filepath.IsAbs(clean) || clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("tree target %q is not a safe root-relative path", path)
	}
	parts := strings.Split(clean, string(filepath.Separator))
	for i := range parts {
		part := filepath.Join(parts[:i+1]...)
		info, err := root.Lstat(part)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("inspect tree path %s: %w", part, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("tree path component %s is a symlink; refusing teardown", part)
		}
		if i < len(parts)-1 && !info.IsDir() {
			return fmt.Errorf("tree path component %s is not a directory", part)
		}
	}
	return nil
}

func verifyTeardownPlan(plan teardownPlan) error {
	for _, file := range plan.files {
		root, err := openTeardownRoot(file.rootPath, file.rootInfo)
		if err != nil {
			return err
		}
		if err := rejectSymlinks(root, file.rootRel); err != nil {
			_ = root.Close()
			return err
		}
		data, err := root.ReadFile(file.rootRel)
		info, statErr := root.Lstat(file.rootRel)
		closeErr := root.Close()
		if err := errors.Join(err, statErr, closeErr); err != nil {
			return err
		}
		if !bytes.Equal(data, file.before) || info.Mode().Perm() != file.mode || (file.objectInfo != nil && !os.SameFile(file.objectInfo, info)) {
			return fmt.Errorf("%s changed after teardown preview; review a new preview", file.path)
		}
	}
	for _, tree := range plan.trees {
		root, err := openTeardownRoot(tree.rootPath, tree.rootInfo)
		if err != nil {
			return err
		}
		digest, exists, digestErr := safeTreeDigestAt(root, tree.rootRel)
		info, infoErr := root.Lstat(tree.rootRel)
		closeErr := root.Close()
		if err := errors.Join(digestErr, infoErr, closeErr); err != nil {
			return err
		}
		if !exists || digest != tree.digest || !os.SameFile(tree.objectInfo, info) {
			return fmt.Errorf("%s changed after teardown preview; review a new preview", tree.path)
		}
	}
	return nil
}

func applyTeardownFile(target teardownFile) error {
	root, err := openTeardownRoot(target.rootPath, target.rootInfo)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := rejectSymlinks(root, target.rootRel); err != nil {
		return err
	}
	data, err := root.ReadFile(target.rootRel)
	if err != nil {
		return err
	}
	info, err := root.Lstat(target.rootRel)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, target.before) || info.Mode().Perm() != target.mode || (target.objectInfo != nil && !os.SameFile(target.objectInfo, info)) {
		return fmt.Errorf("%s changed after preview; rerun teardown", target.path)
	}
	return commitTeardownFile(root, target)
}

func commitTeardownFile(root *os.Root, target teardownFile) error {
	parent := filepath.Dir(target.rootRel)
	if parent == "." {
		parent = ""
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	suffix := id.String()
	backup := filepath.Join(parent, ".dyad-teardown-backup-"+suffix)
	if !target.remove {
		temp := filepath.Join(parent, ".dyad-teardown-write-"+suffix)
		file, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, target.mode)
		if err != nil {
			return err
		}
		_, writeErr := file.Write(target.after)
		if writeErr == nil {
			writeErr = file.Sync()
		}
		if err := errors.Join(writeErr, file.Close()); err != nil {
			_ = root.Remove(temp)
			return err
		}
		defer root.Remove(temp)
	}
	// Move the reviewed directory entry out of the way. This never follows a
	// symlink; the moved entry is inspected before deletion or replacement.
	if !teardownNoReplaceRenameAvailable() {
		return fmt.Errorf("this platform cannot move teardown targets without replacing concurrent content; preserved %s", target.path)
	}
	if err := renameTeardownNoReplace(target.rootPath, target.rootRel, backup, target.rootInfo); err != nil {
		return err
	}
	backupInfo, err := root.Lstat(backup)
	if err != nil {
		return fmt.Errorf("reviewed file moved to %s but cannot be inspected: %w", filepath.Join(target.rootPath, backup), err)
	}
	if backupInfo.Mode()&os.ModeSymlink != 0 || !backupInfo.Mode().IsRegular() {
		return restoreTeardownBackup(root, backup, target.rootRel, fmt.Errorf("%s was replaced by a symlink or special file", target.path))
	}
	if target.objectInfo != nil && !os.SameFile(target.objectInfo, backupInfo) {
		return restoreTeardownBackup(root, backup, target.rootRel, fmt.Errorf("%s was replaced after preview; preserving it", target.path))
	}
	current, err := root.ReadFile(backup)
	if err != nil {
		return restoreTeardownBackup(root, backup, target.rootRel, err)
	}
	if !bytes.Equal(current, target.before) || backupInfo.Mode().Perm() != target.mode {
		return restoreTeardownBackup(root, backup, target.rootRel, fmt.Errorf("%s changed after preview", target.path))
	}
	if target.remove {
		if _, err := root.Lstat(target.rootRel); err == nil {
			return fmt.Errorf("%s was concurrently recreated; original preserved at %s", target.path, filepath.Join(target.rootPath, backup))
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("inspect recreated %s: %w; original preserved at %s", target.path, err, filepath.Join(target.rootPath, backup))
		}
		if err := root.Remove(backup); err != nil {
			return err
		}
		if _, err := root.Lstat(target.rootRel); err == nil {
			return fmt.Errorf("%s was recreated during removal", target.path)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("inspect %s after removal: %w", target.path, err)
		}
		return nil
	}
	temp := filepath.Join(parent, ".dyad-teardown-write-"+suffix)
	if err := root.Link(temp, target.rootRel); err != nil {
		return fmt.Errorf("%s was concurrently recreated; original preserved at %s: %w", target.path, filepath.Join(target.rootPath, backup), err)
	}
	tempInfo, err := root.Stat(temp)
	if err != nil {
		return fmt.Errorf("installed %s but could not verify its temporary inode: %w", target.path, err)
	}
	latest, err := root.Lstat(target.rootRel)
	if err != nil || !os.SameFile(tempInfo, latest) {
		return fmt.Errorf("%s changed during replacement; reviewed old content is preserved at %s", target.path, filepath.Join(target.rootPath, backup))
	}
	if err := root.Remove(temp); err != nil {
		return fmt.Errorf("installed %s but could not remove temporary link %s: %w", target.path, filepath.Join(target.rootPath, temp), err)
	}
	latestData, err := root.ReadFile(target.rootRel)
	if err != nil || !bytes.Equal(latestData, target.after) {
		return fmt.Errorf("%s changed during replacement; reviewed old content is preserved at %s", target.path, filepath.Join(target.rootPath, backup))
	}
	if err := root.Remove(backup); err != nil {
		return fmt.Errorf("updated %s but preserved old content at %s: %w", target.path, filepath.Join(target.rootPath, backup), err)
	}
	return nil
}

func restoreTeardownBackup(root *os.Root, backup, target string, cause error) error {
	if _, err := root.Lstat(target); err == nil {
		return fmt.Errorf("%w; concurrent content occupies %s, reviewed file preserved at %s", cause, target, backup)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w; cannot inspect %s, reviewed file preserved at %s: %v", cause, target, backup, err)
	}
	info, err := root.Lstat(backup)
	if err != nil {
		return fmt.Errorf("%w; reviewed file preserved at %s: %v", cause, backup, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		link, err := root.Readlink(backup)
		if err == nil {
			err = root.Symlink(link, target)
		}
		if err == nil {
			err = root.Remove(backup)
		}
		if err != nil {
			return fmt.Errorf("%w; symlink preserved at %s because it could not be restored: %v", cause, backup, err)
		}
		return cause
	}
	if err := root.Link(backup, target); err != nil {
		return fmt.Errorf("%w; reviewed file preserved at %s because it could not be restored: %v", cause, backup, err)
	}
	if err := root.Remove(backup); err != nil {
		return fmt.Errorf("%w; restored %s but retained duplicate %s: %v", cause, target, backup, err)
	}
	return cause
}

func openTeardownRoot(path string, expected fs.FileInfo) (*os.Root, error) {
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	if expected != nil {
		actual, err := root.Stat(".")
		if err != nil {
			_ = root.Close()
			return nil, err
		}
		if !os.SameFile(expected, actual) {
			_ = root.Close()
			return nil, fmt.Errorf("safety root %s changed after teardown preview", path)
		}
	}
	return root, nil
}

func removeTreeGuarded(target teardownTree) error {
	return removeTreeGuardedWithHooks(target, nil, nil)
}

func removeTreeGuardedWithHooks(target teardownTree, beforeRename, afterRename func() error) error {
	return removeTreeGuardedWithNameGenerator(target, beforeRename, afterRename, uuid.NewV7)
}

func removeTreeGuardedWithNameGenerator(target teardownTree, beforeRename, afterRename func() error, newID func() (uuid.UUID, error)) error {
	root, err := openTeardownRoot(target.rootPath, target.rootInfo)
	if err != nil {
		return err
	}
	defer root.Close()
	digest, exists, err := safeTreeDigestAt(root, target.rootRel)
	if err != nil {
		return err
	}
	info, err := root.Lstat(target.rootRel)
	if err != nil {
		return err
	}
	if !exists || digest != target.digest || !os.SameFile(target.objectInfo, info) {
		return fmt.Errorf("%s changed after preview; rerun teardown", target.path)
	}
	if beforeRename != nil {
		if err := beforeRename(); err != nil {
			return err
		}
	}
	parent := filepath.Dir(target.rootRel)
	for attempt := 0; attempt < 8; attempt++ {
		id, err := newID()
		if err != nil {
			return err
		}
		quarantineRel := filepath.Join(parent, ".dyad-teardown-"+id.String())
		if err := renameTeardownNoReplace(target.rootPath, target.rootRel, quarantineRel, target.rootInfo); err != nil {
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			return fmt.Errorf("move %s into a unique quarantine: %w", target.path, err)
		}
		preserve := func(cause error) error {
			if restoreErr := renameTeardownNoReplace(target.rootPath, quarantineRel, target.rootRel, target.rootInfo); restoreErr != nil {
				return fmt.Errorf("%w; unreviewed tree preserved at %s because it could not be restored without overwriting concurrent content: %v", cause, filepath.Join(target.rootPath, quarantineRel), restoreErr)
			}
			return cause
		}
		movedInfo, infoErr := root.Lstat(quarantineRel)
		movedDigest, movedExists, digestErr := safeTreeDigestAt(root, quarantineRel)
		if err := errors.Join(infoErr, digestErr); err != nil {
			return preserve(fmt.Errorf("quarantined tree could not be verified: %w", err))
		}
		if !movedExists || !os.SameFile(target.objectInfo, movedInfo) || movedDigest != target.digest {
			return preserve(fmt.Errorf("%s changed while being quarantined; rerun teardown", target.path))
		}
		if afterRename != nil {
			if err := afterRename(); err != nil {
				return preserve(err)
			}
		}
		if _, err := root.Lstat(target.rootRel); err == nil {
			return fmt.Errorf("%s was concurrently recreated; reviewed tree is preserved at %s", target.path, filepath.Join(target.rootPath, quarantineRel))
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("inspect recreated %s: %w; reviewed tree is preserved at %s", target.path, err, filepath.Join(target.rootPath, quarantineRel))
		}
		latestInfo, err := root.Lstat(quarantineRel)
		if err != nil || !os.SameFile(target.objectInfo, latestInfo) {
			return fmt.Errorf("quarantined tree changed before deletion; preserved at %s", filepath.Join(target.rootPath, quarantineRel))
		}
		latestDigest, latestExists, err := safeTreeDigestAt(root, quarantineRel)
		if err != nil || !latestExists || latestDigest != target.digest {
			return fmt.Errorf("quarantined tree changed before deletion; preserved at %s", filepath.Join(target.rootPath, quarantineRel))
		}
		if err := root.RemoveAll(quarantineRel); err != nil {
			return fmt.Errorf("remove verified quarantine %s: %w", filepath.Join(target.rootPath, quarantineRel), err)
		}
		return nil
	}
	return fmt.Errorf("could not allocate a unique quarantine name for %s after repeated collisions", target.path)
}

// planPendingTeardownArtifacts removes only paths named by the durable pending
// install record. When an update backup and its prior receipt both remain, the
// hard-link identity is required before either is treated as setup-owned.
func planPendingTeardownArtifacts(root *os.Root, base string, rootInfo fs.FileInfo, skillBase, scope, key, targetRel, expectedHash string, pending pendingInstall, targetPresent bool) ([]teardownFile, string, error) {
	conflict := func(path, reason string) ([]teardownFile, string, error) {
		return nil, fmt.Sprintf("%s %s; preserved", filepath.Join(base, path), reason), nil
	}
	wantMarker := setupReceiptPath(skillBase, scope, key, expectedHash)
	if pending.Digest != expectedHash || pending.Marker != wantMarker {
		return conflict(pending.Marker, "has an ambiguous setup receipt")
	}
	var backupInfo fs.FileInfo
	if pending.Backup != "" {
		if pending.PreviousDigest == "" || pending.PreviousMarker == "" || pending.Backup != setupBackupPath(targetRel, key, pending.PreviousDigest, pending.Digest) || pending.PreviousMarker != setupReceiptPath(skillBase, scope, key, pending.PreviousDigest) {
			return conflict(pending.Backup, "has an ambiguous interrupted-update backup record")
		}
		if err := rejectSymlinks(root, pending.Backup); err != nil {
			return conflict(pending.Backup, "is unsafe or symlinked")
		}
		info, err := root.Lstat(pending.Backup)
		if err == nil {
			if !info.Mode().IsRegular() {
				return conflict(pending.Backup, "is not a regular interrupted-update backup")
			}
			data, readErr := root.ReadFile(pending.Backup)
			if readErr != nil || digest(data) != pending.PreviousDigest {
				return conflict(pending.Backup, "does not match its recorded prior digest")
			}
			backupInfo = info
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, "", err
		}
	}
	markers := []struct {
		path string
		hash string
	}{
		{path: pending.Marker, hash: pending.Digest},
	}
	if pending.PreviousMarker != "" {
		if pending.PreviousDigest == "" || pending.PreviousMarker != setupReceiptPath(skillBase, scope, key, pending.PreviousDigest) {
			return conflict(pending.PreviousMarker, "has an ambiguous prior setup receipt record")
		}
		markers = append(markers, struct {
			path string
			hash string
		}{path: pending.PreviousMarker, hash: pending.PreviousDigest})
	}
	markerInfos := make(map[string]fs.FileInfo, len(markers))
	markerBytes := make(map[string][]byte, len(markers))
	for _, marker := range markers {
		if err := rejectSymlinks(root, marker.path); err != nil {
			return conflict(marker.path, "is unsafe or symlinked")
		}
		info, err := root.Lstat(marker.path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, "", err
		}
		data, err := root.ReadFile(marker.path)
		if err != nil || !info.Mode().IsRegular() || digest(data) != marker.hash {
			return conflict(marker.path, "is modified or ambiguous")
		}
		markerInfos[marker.path] = info
		markerBytes[marker.path] = data
	}
	if currentInfo := markerInfos[pending.Marker]; currentInfo != nil {
		if pending.CurrentID == "" && !targetPresent {
			return conflict(pending.Marker, "has no durable identity record after its target disappeared")
		}
		if pending.CurrentID != "" {
			identity, identityErr := fileIdentityAt(root, pending.Marker)
			if identityErr != nil || identity != pending.CurrentID {
				return conflict(pending.Marker, "no longer matches its durable file identity")
			}
		}
	}
	if backupInfo != nil {
		previousInfo := markerInfos[pending.PreviousMarker]
		if previousInfo == nil || !os.SameFile(backupInfo, previousInfo) {
			return conflict(pending.Backup, "does not match its prior receipt identity")
		}
	}
	if pending.PreviousMarker != "" {
		previousInfo := markerInfos[pending.PreviousMarker]
		if previousInfo != nil {
			if pending.PreviousID == "" {
				if backupInfo == nil {
					return conflict(pending.PreviousMarker, "has no durable identity record or remaining backup to prove ownership")
				}
			} else {
				identity, identityErr := fileIdentityAt(root, pending.PreviousMarker)
				if identityErr != nil || identity != pending.PreviousID {
					return conflict(pending.PreviousMarker, "no longer matches its durable file identity")
				}
			}
		}
	}
	var files []teardownFile
	if backupInfo != nil {
		data := markerBytes[pending.Backup]
		if data == nil {
			data, _ = root.ReadFile(pending.Backup)
		}
		files = append(files, teardownFile{rootPath: base, rootRel: pending.Backup, path: filepath.Join(base, pending.Backup), rootInfo: rootInfo, objectInfo: backupInfo, before: bytes.Clone(data), mode: backupInfo.Mode().Perm(), remove: true, description: "remove verified quarantined update backup"})
	}
	if scope == "user" {
		for _, marker := range markers {
			if targetPresent && marker.path == pending.Marker {
				continue // the live target branch already planned this receipt
			}
			info := markerInfos[marker.path]
			if info == nil {
				continue
			}
			files = append(files, teardownFile{rootPath: base, rootRel: marker.path, path: filepath.Join(base, marker.path), rootInfo: rootInfo, objectInfo: info, before: bytes.Clone(markerBytes[marker.path]), mode: info.Mode().Perm(), remove: true, description: "remove verified setup receipt after managed skill and backup", finalize: true})
		}
	}
	return files, "", nil
}

func (s *Service) planAgentTeardown(repo, scope string) ([]teardownFile, []Action, []string, []string, error) {
	type manifestLocation struct {
		base, path, keyBase string
		skillBase           string
		expected            map[string]string
		relative            map[string]string
	}
	var locations []manifestLocation
	if scope == "project" {
		allowed := map[string]string{"AGENTS.md": "instructions"}
		for _, path := range []string{"dyad-planning/SKILL.md", "dyad-planning/agents/openai.yaml", "dyad-migration/SKILL.md", "dyad-migration/agents/openai.yaml"} {
			allowed[filepath.ToSlash(filepath.Join(".agents", "skills", filepath.FromSlash(path)))] = "skill"
		}
		for _, name := range []string{"dyad-planning", "dyad-migration"} {
			allowed[filepath.ToSlash(filepath.Join(".claude", "skills", name, "SKILL.md"))] = "skill"
		}
		if entries, err := skillFiles(s.skillFiles); err == nil {
			for _, entry := range entries {
				path := filepath.Join(".agents", "skills", filepath.FromSlash(entry.path))
				allowed[filepath.ToSlash(path)] = "skill"
			}
		}
		relative := make(map[string]string, len(allowed))
		for key := range allowed {
			relative[key] = filepath.FromSlash(key)
		}
		locations = append(locations, manifestLocation{base: repo, keyBase: repo, skillBase: ".", path: filepath.Join(repo, manifestPath), expected: allowed, relative: relative})
	} else {
		home, err := s.userHome()
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("resolve user home: %w", err)
		}
		home, err = filepath.Abs(home)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		codexPath, err := s.userInstructions(home)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		codexPath, err = filepath.Abs(codexPath)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		codexBase, err := commonAncestor(home, filepath.Dir(codexPath))
		if err != nil {
			return nil, nil, nil, nil, err
		}
		candidates := []string{home}
		if codexBase != home {
			candidates = append(candidates, codexBase)
		}
		var found []manifestLocation
		for _, base := range candidates {
			meta := filepath.Join(base, ".agents", "dyad", "setup.json")
			if _, err := os.Lstat(meta); err == nil {
				canonicalBase, resolveErr := filepath.EvalSymlinks(base)
				if resolveErr != nil {
					return nil, nil, nil, nil, resolveErr
				}
				found = append(found, manifestLocation{base: canonicalBase, keyBase: base, path: filepath.Join(canonicalBase, ".agents", "dyad", "setup.json"), expected: map[string]string{}, relative: map[string]string{}})
			} else if !errors.Is(err, fs.ErrNotExist) {
				return nil, nil, nil, nil, err
			}
		}
		if len(found) > 1 {
			return nil, nil, []string{"multiple user setup manifests exist; select one manually"}, nil, nil
		}
		if len(found) == 0 {
			return nil, nil, nil, []string{"no user setup ownership manifest was found; user instructions and skills were left unchanged"}, nil
		}
		loc := found[0]
		loc.skillBase, err = filepath.Rel(loc.keyBase, home)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		codexRel, err := filepath.Rel(loc.keyBase, codexPath)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		codexKey := filepath.ToSlash(codexPath)
		loc.expected[codexKey] = "instructions"
		loc.relative[codexKey] = codexRel
		for _, path := range []string{"dyad-planning/SKILL.md", "dyad-planning/agents/openai.yaml", "dyad-migration/SKILL.md", "dyad-migration/agents/openai.yaml"} {
			absolute := filepath.Join(home, ".agents", "skills", filepath.FromSlash(path))
			key := filepath.ToSlash(absolute)
			rel, err := filepath.Rel(loc.keyBase, absolute)
			if err != nil {
				return nil, nil, nil, nil, err
			}
			loc.expected[key] = "skill"
			loc.relative[key] = rel
		}
		if entries, err := skillFiles(s.skillFiles); err == nil {
			for _, entry := range entries {
				absolute := filepath.Join(home, ".agents", "skills", filepath.FromSlash(entry.path))
				key := filepath.ToSlash(absolute)
				rel, err := filepath.Rel(loc.keyBase, absolute)
				if err != nil {
					return nil, nil, nil, nil, err
				}
				loc.expected[key] = "skill"
				loc.relative[key] = rel
			}
		}
		locations = append(locations, loc)
	}
	var files []teardownFile
	var actions []Action
	var conflicts []string
	var notes []string
	initialFiles, initialConflicts := len(files), len(conflicts)
	for _, location := range locations {
		base, err := filepath.EvalSymlinks(location.base)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		root, err := os.OpenRoot(base)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		rootInfo, err := root.Stat(".")
		if err != nil {
			_ = root.Close()
			return nil, nil, nil, nil, err
		}
		metaRel, err := filepath.Rel(base, location.path)
		if err != nil {
			_ = root.Close()
			return nil, nil, nil, nil, err
		}
		if err := rejectSymlinks(root, metaRel); err != nil {
			_ = root.Close()
			conflicts = append(conflicts, err.Error())
			actions = append(actions, Action{Path: location.path, Action: "conflict: unsafe setup ownership metadata"})
			continue
		}
		data, err := root.ReadFile(metaRel)
		if errors.Is(err, fs.ErrNotExist) {
			_ = root.Close()
			notes = append(notes, fmt.Sprintf("no setup ownership metadata at %s; project instructions and skills were left unchanged", location.path))
			continue
		}
		if err != nil {
			_ = root.Close()
			return nil, nil, nil, nil, err
		}
		var state manifest
		if err := json.Unmarshal(data, &state); err != nil || state.Schema != "dyad/setup@1" || state.Files == nil {
			_ = root.Close()
			msg := fmt.Sprintf("%s is invalid; setup-owned files were preserved", location.path)
			conflicts = append(conflicts, msg)
			actions = append(actions, Action{Path: location.path, Action: "conflict: invalid setup ownership metadata"})
			continue
		}
		for key, expectedHash := range state.Files {
			kind, allowed := location.expected[key]
			if !allowed {
				conflicts = append(conflicts, fmt.Sprintf("%s records unknown target %s; preserved", location.path, key))
				actions = append(actions, Action{Path: key, Action: "conflict: unknown setup-owned target"})
				continue
			}
			rel, validRelative := location.relative[key]
			if !validRelative {
				conflicts = append(conflicts, fmt.Sprintf("%s has no safe resolved path for %s", location.path, key))
				continue
			}
			owned, ownershipKnown := state.Owned[key]
			if !ownershipKnown {
				_, statErr := root.Lstat(rel)
				if errors.Is(statErr, fs.ErrNotExist) {
					actions = append(actions, Action{Path: filepath.Join(base, rel), Action: "already absent"})
					continue
				}
				if statErr != nil {
					_ = root.Close()
					return nil, nil, nil, nil, statErr
				}
				msg := fmt.Sprintf("%s predates ownership markers; cannot distinguish a setup-installed file from pre-existing identical content", filepath.Join(base, rel))
				conflicts = append(conflicts, msg)
				actions = append(actions, Action{Path: filepath.Join(base, rel), Action: "conflict: legacy ownership is ambiguous"})
				continue
			}
			if !owned {
				actions = append(actions, Action{Path: filepath.Join(base, rel), Action: "preserve: setup metadata says Dyad did not create this file"})
				continue
			}
			targetInfo, targetErr := root.Lstat(rel)
			if errors.Is(targetErr, fs.ErrNotExist) {
				actions = append(actions, Action{Path: filepath.Join(base, rel), Action: "already absent"})
				if pending, exists := state.Pending[key]; exists && kind == "skill" {
					artifacts, conflict, artifactErr := planPendingTeardownArtifacts(root, base, rootInfo, location.skillBase, scope, key, rel, expectedHash, pending, false)
					if artifactErr != nil {
						_ = root.Close()
						return nil, nil, nil, nil, artifactErr
					}
					if conflict != "" {
						conflicts = append(conflicts, conflict)
						actions = append(actions, Action{Path: filepath.Join(base, rel), Action: "conflict: interrupted update artifacts are ambiguous"})
						continue
					}
					files = append(files, artifacts...)
				}
				continue
			}
			if targetErr != nil {
				_ = root.Close()
				return nil, nil, nil, nil, targetErr
			}
			if pending, exists := state.Pending[key]; exists && kind == "skill" {
				expectedMarker := setupReceiptPath(location.skillBase, scope, key, expectedHash)
				if pending.Digest != expectedHash || pending.Marker != expectedMarker || rejectSymlinks(root, pending.Marker) != nil {
					msg := fmt.Sprintf("%s has an incomplete or ambiguous setup receipt; preserved", filepath.Join(base, rel))
					conflicts = append(conflicts, msg)
					actions = append(actions, Action{Path: filepath.Join(base, rel), Action: "conflict: setup receipt is ambiguous"})
					continue
				}
				markerInfo, markerErr := root.Lstat(pending.Marker)
				markerBytes, markerReadErr := root.ReadFile(pending.Marker)
				if markerErr != nil || targetErr != nil || markerReadErr != nil || !markerInfo.Mode().IsRegular() || !targetInfo.Mode().IsRegular() || !os.SameFile(markerInfo, targetInfo) || digest(markerBytes) != pending.Digest {
					msg := fmt.Sprintf("%s has an incomplete or ambiguous setup receipt; preserved", filepath.Join(base, rel))
					conflicts = append(conflicts, msg)
					actions = append(actions, Action{Path: filepath.Join(base, rel), Action: "conflict: setup receipt does not identify this file"})
					continue
				}
				if scope == "user" {
					markerInfo, markerErr = root.Lstat(pending.Marker)
					if markerErr != nil {
						_ = root.Close()
						return nil, nil, nil, nil, markerErr
					}
					files = append(files, teardownFile{rootPath: base, rootRel: pending.Marker, path: filepath.Join(base, pending.Marker), rootInfo: rootInfo, objectInfo: markerInfo, before: bytes.Clone(markerBytes), mode: markerInfo.Mode().Perm(), remove: true, description: "remove verified setup receipt after managed skill", finalize: true})
				}
				artifacts, conflict, artifactErr := planPendingTeardownArtifacts(root, base, rootInfo, location.skillBase, scope, key, rel, expectedHash, pending, true)
				if artifactErr != nil {
					_ = root.Close()
					return nil, nil, nil, nil, artifactErr
				}
				if conflict != "" {
					conflicts = append(conflicts, conflict)
					actions = append(actions, Action{Path: filepath.Join(base, rel), Action: "conflict: interrupted update artifacts are ambiguous"})
					continue
				}
				files = append(files, artifacts...)
			}
			if err := rejectSymlinks(root, rel); err != nil {
				conflicts = append(conflicts, err.Error())
				actions = append(actions, Action{Path: filepath.Join(base, rel), Action: "conflict: unsafe managed file"})
				continue
			}
			before, err := root.ReadFile(rel)
			if errors.Is(err, fs.ErrNotExist) {
				actions = append(actions, Action{Path: filepath.Join(base, rel), Action: "already absent"})
				continue
			}
			if err != nil {
				_ = root.Close()
				return nil, nil, nil, nil, err
			}
			after := []byte(nil)
			remove := false
			if kind == "instructions" {
				start, end, rangeErr := instructionRange(before)
				if rangeErr != nil || start < 0 || digest(before[start:end]) != expectedHash {
					msg := fmt.Sprintf("%s Dyad instruction section is edited or unrecognized; preserved", filepath.Join(base, rel))
					conflicts = append(conflicts, msg)
					actions = append(actions, Action{Path: filepath.Join(base, rel), Action: "conflict: managed instruction section changed"})
					continue
				}
				prefix := bytes.Clone(before[:start])
				separator, hasSeparator := state.Separators[key]
				if !hasSeparator && len(prefix) > 0 {
					msg := fmt.Sprintf("%s predates separator ownership metadata; cannot safely restore the original surrounding instructions", filepath.Join(base, rel))
					conflicts = append(conflicts, msg)
					actions = append(actions, Action{Path: filepath.Join(base, rel), Action: "conflict: surrounding instruction boundary is ambiguous"})
					continue
				}
				if separator != "" {
					if !bytes.HasSuffix(prefix, []byte(separator)) {
						msg := fmt.Sprintf("%s separator around the managed section changed; preserved", filepath.Join(base, rel))
						conflicts = append(conflicts, msg)
						actions = append(actions, Action{Path: filepath.Join(base, rel), Action: "conflict: managed instruction boundary changed"})
						continue
					}
					prefix = prefix[:len(prefix)-len(separator)]
				}
				after = append(append([]byte{}, prefix...), before[end:]...)
				remove = len(after) == 0 && state.Created[key]
			} else {
				if digest(before) != expectedHash {
					msg := fmt.Sprintf("%s differs from its setup ownership digest; preserved", filepath.Join(base, rel))
					conflicts = append(conflicts, msg)
					actions = append(actions, Action{Path: filepath.Join(base, rel), Action: "conflict: managed skill was edited"})
					continue
				}
				remove = true
			}
			info, err := root.Lstat(rel)
			if err != nil {
				_ = root.Close()
				return nil, nil, nil, nil, err
			}
			files = append(files, teardownFile{rootPath: base, rootRel: rel, path: filepath.Join(base, rel), rootInfo: rootInfo, objectInfo: info, before: before, after: after, mode: info.Mode().Perm(), remove: remove})
		}
		if scope == "user" {
			info, err := root.Lstat(metaRel)
			if err != nil {
				_ = root.Close()
				return nil, nil, nil, nil, err
			}
			files = append(files, teardownFile{rootPath: base, rootRel: metaRel, path: location.path, rootInfo: rootInfo, objectInfo: info, before: bytes.Clone(data), mode: info.Mode().Perm(), remove: true, description: "remove user setup ownership metadata after managed files", finalize: true})
		}
		_ = root.Close()
	}
	if len(files) == initialFiles && len(conflicts) == initialConflicts {
		notes = append(notes, fmt.Sprintf("no setup-owned instructions or skills are eligible for removal in %s scope", scope))
	}
	if scope == "project" && len(locations) > 0 {
		notes = append(notes, "project instructions and skills are removed only when the setup manifest marks them as Dyad-owned and their content matches the recorded digest")
	}
	return files, actions, conflicts, notes, nil
}

func (s *Service) planMCPTeardown(repo string, scope MCPScope) ([]teardownFile, []Action, []string, []string, error) {
	var files []teardownFile
	var actions []Action
	var conflicts []string
	var notes []string
	for _, spec := range mcpCatalog {
		if !spec.supports(scope) {
			if scope == MCPProject && spec.user && !spec.project {
				notes = append(notes, fmt.Sprintf("%s has user-scope configuration only; use --scope user to inspect it", spec.name))
			}
			continue
		}
		location, err := spec.paths(s, scope, repo)
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("resolve %s MCP configuration: %w", spec.name, err)
		}
		location, err = anchorMCPLocation(location)
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("anchor %s MCP configuration: %w", spec.name, err)
		}
		root, err := os.OpenRoot(location.root)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		rootInfo, err := root.Stat(".")
		if err != nil {
			_ = root.Close()
			return nil, nil, nil, nil, err
		}
		for _, rel := range location.paths {
			if err := rejectMCPPath(root, rel); err != nil {
				conflicts = append(conflicts, fmt.Sprintf("%s %s: %v", spec.name, filepath.Join(location.root, rel), err))
				actions = append(actions, Action{Path: filepath.Join(location.root, rel), Action: "conflict: unsafe MCP configuration path"})
				continue
			}
			before, err := root.ReadFile(rel)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				_ = root.Close()
				return nil, nil, nil, nil, err
			}
			present, entry, err := existingMCPEntry(spec, before)
			if err != nil {
				conflicts = append(conflicts, fmt.Sprintf("%s %s cannot be parsed safely: %v", spec.name, filepath.Join(location.root, rel), err))
				actions = append(actions, Action{Path: filepath.Join(location.root, rel), Action: "conflict: configuration cannot be inspected"})
				continue
			}
			if !present {
				continue
			}
			if !equalMCP(entry, spec.entry("dyad")) {
				msg := fmt.Sprintf("%s %s contains a customized or unrecognized %s entry; preserved", spec.name, filepath.Join(location.root, rel), mcpServerKey)
				conflicts = append(conflicts, msg)
				actions = append(actions, Action{Path: filepath.Join(location.root, rel), Action: "conflict: MCP entry differs from Dyad setup"})
				continue
			}
			comments, err := mcpEntryHasComments(spec, before)
			if err != nil || comments {
				detail := "contains user comments inside the managed entry"
				if err != nil {
					detail = err.Error()
				}
				msg := fmt.Sprintf("%s %s %s; preserved", spec.name, filepath.Join(location.root, rel), detail)
				conflicts = append(conflicts, msg)
				actions = append(actions, Action{Path: filepath.Join(location.root, rel), Action: "conflict: MCP entry contains comments or duplicate keys"})
				continue
			}
			after, err := removeMCPEntry(spec, before)
			if err != nil {
				msg := fmt.Sprintf("%s %s entry is recognizable but uses an unsupported removable layout: %v", spec.name, filepath.Join(location.root, rel), err)
				conflicts = append(conflicts, msg)
				actions = append(actions, Action{Path: filepath.Join(location.root, rel), Action: "conflict: unsupported MCP layout"})
				continue
			}
			if bytes.Equal(after, before) {
				continue
			}
			info, err := root.Lstat(rel)
			if err != nil {
				_ = root.Close()
				return nil, nil, nil, nil, err
			}
			files = append(files, teardownFile{rootPath: location.root, rootRel: rel, path: filepath.Join(location.root, rel), rootInfo: rootInfo, objectInfo: info, before: before, after: after, mode: info.Mode().Perm(), description: "remove Dyad MCP entry; preserve other server entries and settings"})
		}
		_ = root.Close()
	}
	if len(files) == 0 && len(conflicts) == 0 {
		notes = append(notes, fmt.Sprintf("no recognizable %s-scope dyad_workspace MCP registrations were found", scope))
	}
	return files, actions, conflicts, notes, nil
}

func mcpEntryHasComments(spec mcpAgent, data []byte) (bool, error) {
	if spec.toml {
		return false, nil
	}
	value, err := hujson.Parse(bytes.Clone(data))
	if err != nil {
		return false, err
	}
	var current *hujson.Value = &value
	for _, part := range strings.Split(spec.container, "/") {
		object, ok := current.Value.(*hujson.Object)
		if !ok {
			return false, fmt.Errorf("%s is not an object", spec.container)
		}
		found := false
		matches := 0
		for i := range object.Members {
			name, ok := object.Members[i].Name.Value.(hujson.Literal)
			if !ok {
				continue
			}
			decoded := name.String()
			if decoded == part {
				matches++
				if found {
					continue
				}
				current = &object.Members[i].Value
				found = true
			}
		}
		if matches > 1 {
			return false, fmt.Errorf("duplicate %s object keys", part)
		}
		if !found {
			return false, nil
		}
	}
	object, ok := current.Value.(*hujson.Object)
	if !ok {
		return false, fmt.Errorf("%s is not an object", spec.container)
	}
	matches := 0
	var member *hujson.ObjectMember
	for i := range object.Members {
		name, ok := object.Members[i].Name.Value.(hujson.Literal)
		if !ok {
			continue
		}
		decoded := name.String()
		if decoded != mcpServerKey {
			continue
		}
		matches++
		if member == nil {
			member = &object.Members[i]
		}
	}
	if matches > 1 {
		return false, fmt.Errorf("duplicate %s keys", mcpServerKey)
	}
	if member != nil {
		if hujsonValueHasDuplicateKeys(&member.Value) {
			return false, fmt.Errorf("duplicate keys inside %s entry", mcpServerKey)
		}
		if hujsonExtraHasComment(member.Name.BeforeExtra) || hujsonExtraHasComment(member.Name.AfterExtra) || hujsonValueHasComment(&member.Value) {
			return true, nil
		}
		return false, nil
	}
	return false, nil
}

func hujsonValueHasDuplicateKeys(value *hujson.Value) bool {
	switch trimmed := value.Value.(type) {
	case *hujson.Object:
		seen := make(map[string]bool, len(trimmed.Members))
		for i := range trimmed.Members {
			name, ok := trimmed.Members[i].Name.Value.(hujson.Literal)
			if !ok {
				continue
			}
			key := name.String()
			if seen[key] {
				return true
			}
			seen[key] = true
			if hujsonValueHasDuplicateKeys(&trimmed.Members[i].Value) {
				return true
			}
		}
	case *hujson.Array:
		for i := range trimmed.Elements {
			if hujsonValueHasDuplicateKeys(&trimmed.Elements[i]) {
				return true
			}
		}
	}
	return false
}

func hujsonExtraHasComment(extra hujson.Extra) bool {
	return bytes.Contains(extra, []byte("//")) || bytes.Contains(extra, []byte("/*"))
}

func hujsonValueHasComment(value *hujson.Value) bool {
	if hujsonExtraHasComment(value.BeforeExtra) || hujsonExtraHasComment(value.AfterExtra) {
		return true
	}
	switch trimmed := value.Value.(type) {
	case *hujson.Object:
		if hujsonExtraHasComment(trimmed.AfterExtra) {
			return true
		}
		for i := range trimmed.Members {
			if hujsonExtraHasComment(trimmed.Members[i].Name.BeforeExtra) || hujsonExtraHasComment(trimmed.Members[i].Name.AfterExtra) || hujsonValueHasComment(&trimmed.Members[i].Value) {
				return true
			}
		}
	case *hujson.Array:
		if hujsonExtraHasComment(trimmed.AfterExtra) {
			return true
		}
		for i := range trimmed.Elements {
			if hujsonValueHasComment(&trimmed.Elements[i]) {
				return true
			}
		}
	}
	return false
}

func removeMCPEntry(spec mcpAgent, data []byte) ([]byte, error) {
	if spec.toml {
		return removeMCPTomlEntry(data, spec.container)
	}
	root, err := decodeMCPJSONObject(data)
	if err != nil {
		return nil, err
	}
	if _, present, err := lookupMCPJSONEntry(root, spec.container); err != nil {
		return nil, err
	} else if !present {
		return bytes.Clone(data), nil
	}
	value, err := hujson.Parse(bytes.Clone(data))
	if err != nil {
		return nil, err
	}
	pointer := ""
	for _, part := range strings.Split(spec.container, "/") {
		pointer += "/" + escapeJSONPointer(part)
	}
	patch, _ := json.Marshal([]map[string]any{{"op": "remove", "path": pointer + "/" + escapeJSONPointer(mcpServerKey)}})
	if err := value.Patch(patch); err != nil {
		return nil, err
	}
	return value.Pack(), nil
}

func removeMCPTomlEntry(data []byte, container string) ([]byte, error) {
	lines := strings.SplitAfter(string(data), "\n")
	header := "[" + container + "." + mcpServerKey + "]"
	start, end := -1, len(lines)
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == header {
			if start >= 0 {
				return nil, fmt.Errorf("duplicate %s table", header)
			}
			start = i
			continue
		}
		if start >= 0 && i > start && strings.HasPrefix(trimmed, "[") {
			end = i
			break
		}
	}
	if start < 0 {
		return nil, errors.New("entry is not in a standalone generated TOML table")
	}
	keys := map[string]bool{}
	for _, line := range lines[start+1 : end] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			return nil, errors.New("table contains comments not created by setup")
		}
		key, _, ok := strings.Cut(trimmed, "=")
		if !ok {
			return nil, errors.New("table contains custom content")
		}
		key = strings.TrimSpace(key)
		if (key != "command" && key != "args") || keys[key] {
			return nil, errors.New("table contains custom or duplicate fields")
		}
		keys[key] = true
	}
	if !keys["command"] || !keys["args"] {
		return nil, errors.New("table layout is incomplete")
	}
	return []byte(strings.Join(append(append([]string{}, lines[:start]...), lines[end:]...), "")), nil
}
