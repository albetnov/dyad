// Package setup prepares a repository for new-Dyad project and agent use.
package setup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/albetnov/dyad/internal/workspace"
	"github.com/albetnov/dyad/skills"
	"github.com/google/uuid"
)

const instructions = "<!-- dyad:begin -->\n## Dyad\n\nWhen a repository contains `.dyad/manifest.yaml`, read `.dyad/CONTEXT.md` first, then work the execute loop:\n\n- Every code/doc change needs a task — no size exception. Read-only questions and reviews are exempt.\n- Find the covering task with `dyad search`, `dyad context resolve --for-path PATH`, or `dyad ready`. No covering task: `dyad prepare task --title … --scope … --criteria …`, then `dyad task claim TASK_UUID` — all before editing. Task references accept a canonical UUIDv7 or the task path (`@.dyad/tasks/<slug>.md`); the UUID is the stable identity underneath.\n- Before running any Dyad command through bash, check your tool list for the connected Dyad MCP server. Its typed tools (`search_tasks`, `list_ready_tasks`, `resolve_context`, `prepare_task`, `claim_task`, `validate_workspace`, `complete_task`, `heartbeat_task`, `release_task`, `transition_task`, `verify_task_criterion`, `update_task_scopes`, `cancel_task`, `reopen_task`, `accept_revision_task`, `accept_decision`, `reject_decision`, `supersede_decision`, `cut_release`) are the primary interface. If any Dyad MCP tools are available, use them for every Dyad operation; use the `dyad …` CLI forms above only when the MCP server is not connected. Do not default to the CLI out of habit. Direct Markdown editing is only for content and titles.\n- Lifecycle and scope metadata is tool-owned: never hand-edit status, updated_at, event timestamps (`decided_at`, `superseded_at`, `resolved_at`, `cut_at`), criterion `satisfied`, supersession links, release cut metadata, or `path_scopes` after claim. Include every planned edit path in `path_scopes` at prepare time (prefer directory or glob scopes, including planned tests); if scope changes during execution, use `update_task_scopes` (CLI `dyad task set-scopes`) rather than patching frontmatter. Use the lifecycle tools so timestamps and digests are generated consistently.\n- Record progress and handoff in the task body as you go; mark a criterion satisfied with `dyad task verify-criterion` (MCP `verify_task_criterion`) only after its verification evidence is in hand.\n- Validation hooks installed by setup validate managed-document edits automatically; when hooks are not wired (unsupported harness, hooks declined, or no binary), run `dyad validate` yourself, then `dyad task complete TASK_UUID` (retry with `--accept-revision` after reviewing the exact file if it reports a revision conflict). Blocked mid-work: record the blocker in the task and `dyad task release TASK_UUID`.\n- Consult the `dyad` skill (`init`, `explore`, `plan`, `decide`, `refine`, `execute`) when available — execute covers the loop around the edit.\n- Raise consequential ambiguity quietly during any workflow with `dyad question raise` (routine choices stay in task notes), describe every filed question in full in your report (verbatim text, priority, anchor, what it blocks), invite an in-session answer, and resolve it in the same session when the human decides; never report only that questions were recorded.\n\n<!-- dyad:end -->\n"
const manifestPath = ".dyad/setup.json"

// Git is the repository boundary required to prepare project files.
type Git interface{ workspace.Git }

// Service coordinates workspace initialization and project onboarding.
type Service struct {
	git                    Git
	workspace              *workspace.Service
	skillFiles             fs.FS
	beforeApplyFile        func(string) error
	beforeReplaceFile      func(string) error
	afterReplaceQuarantine func(string) error
	afterApplyFile         func(string) error
	beforeTeardownTarget   func(int) error
	userHome               func() (string, error)
	userInstructions       func(string) (string, error)
	mcpEnv                 func(string) string
	mcpLookPathFn          func(string) (string, error)
	mcpRunFn               func(context.Context, string, string, []string, map[string]string) ([]byte, error)
}

// NewService constructs a project setup service.
func NewService(git Git, workspaceService *workspace.Service) *Service {
	return &Service{git: git, workspace: workspaceService, skillFiles: skills.Files, userHome: os.UserHomeDir, userInstructions: codexInstructionsPath, mcpEnv: os.Getenv, mcpLookPathFn: exec.LookPath, mcpRunFn: runMCPCommand}
}

func runMCPCommand(ctx context.Context, dir, name string, args []string, env map[string]string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Stdin = strings.NewReader("")
	values := make(map[string]string, len(env)+1)
	for key, value := range env {
		values[key] = value
	}
	values["CI"] = "1"
	isolatedKeys := map[string]bool{
		"HOME": true, "XDG_CONFIG_HOME": true, "XDG_STATE_HOME": true, "XDG_DATA_HOME": true,
		"COPILOT_HOME": true, "CLAUDE_CONFIG_DIR": true, "OPENCODE_CONFIG": true, "OPENCODE_CONFIG_DIR": true,
		"CODEX_HOME": true, "PI_CODING_AGENT_DIR": true,
	}
	cmd.Env = nil
	for _, existing := range os.Environ() {
		key, _, _ := strings.Cut(existing, "=")
		if isolatedKeys[key] {
			continue
		}
		cmd.Env = append(cmd.Env, existing)
	}
	for key, value := range values {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	return cmd.CombinedOutput()
}

// ErrModifiedContent reports agent content that differs from recognized
// managed content and would otherwise be preserved.
var ErrModifiedContent = errors.New("modified agent content")

// Options chooses onboarding components and whether to update them.
type Options struct {
	Instructions bool
	Skills       bool
	Update       bool
	Scope        string
	ExpectedPlan string
	// Migrating plans agent files for a workspace that migration will create.
	Migrating bool
	// ForceReplace, during migration only, replaces modified content inside
	// the marked Dyad instruction section and removes modified Classic
	// skills. Content outside the markers and unmarked files are preserved.
	ForceReplace bool
}

// Action describes a planned or applied project file operation.
type Action struct {
	Path   string `json:"path"`
	Action string `json:"action"`
}

// Result describes the workspace and project onboarding files.
type Result struct {
	Root       string   `json:"root"`
	Scope      string   `json:"scope"`
	DryRun     bool     `json:"dry_run"`
	PlanDigest string   `json:"plan_digest"`
	Actions    []Action `json:"actions"`
	Conflicts  []string `json:"conflicts,omitempty"`
	// ForceReplaced reports that the plan discards modified Classic agent
	// content under Options.ForceReplace.
	ForceReplaced bool `json:"force_replaced,omitempty"`
}

type manifest struct {
	Schema     string                    `json:"schema"`
	Files      map[string]string         `json:"files"`
	Owned      map[string]bool           `json:"owned"`
	Separators map[string]string         `json:"instruction_separators,omitempty"`
	Created    map[string]bool           `json:"created,omitempty"`
	Pending    map[string]pendingInstall `json:"pending_installs,omitempty"`
}

type pendingInstall struct {
	Marker         string `json:"marker"`
	Digest         string `json:"digest"`
	CurrentID      string `json:"current_file_identity,omitempty"`
	PreviousDigest string `json:"previous_digest,omitempty"`
	PreviousMarker string `json:"previous_marker,omitempty"`
	PreviousID     string `json:"previous_file_identity,omitempty"`
	Backup         string `json:"backup,omitempty"`
}

type plannedFile struct {
	path                string
	action              string
	before              []byte
	content             []byte
	instruction         bool
	skill               bool
	forced              bool
	conflict            string
	receiptPath         string
	receiptHash         string
	receiptResume       bool
	receiptPreviousPath string
	receiptPreviousHash string
	backupPath          string
	receiptKey          string
	rootPath            string
	rootInfo            fs.FileInfo
	objectInfo          fs.FileInfo
}

type retiredSkillPlan struct {
	files     []plannedFile
	conflicts []plannedFile
	clearKeys []string
}

type skillFile struct {
	path    string
	content []byte
}

func skillFiles(source fs.FS) ([]skillFile, error) {
	var files []skillFile
	err := fs.WalkDir(source, "dyad", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("embedded skill entry %s is not a regular file", path)
		}
		content, err := fs.ReadFile(source, path)
		if err != nil {
			return fmt.Errorf("read embedded skill %s: %w", path, err)
		}
		relative, err := filepath.Rel("dyad", filepath.FromSlash(path))
		if err != nil {
			return err
		}
		files = append(files, skillFile{path: filepath.ToSlash(filepath.Join("dyad", relative)), content: content})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk embedded dyad skill: %w", err)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("embedded dyad skill is missing or empty")
	}
	return files, nil
}

func manifestKey(target, path, scope string) string {
	if scope == "user" {
		return filepath.ToSlash(filepath.Join(target, path))
	}
	return filepath.ToSlash(path)
}

func setupReceiptPath(skillBase, scope, key, contentHash string) string {
	name := digest([]byte(key+"\x00"+contentHash)) + ".link"
	if scope == "user" {
		return filepath.Join(skillBase, ".agents", "dyad", "setup-pending", name)
	}
	return filepath.Join(".dyad", "local", "setup-pending", name)
}

func setupBackupPath(path, key, previousHash, contentHash string) string {
	name := ".dyad-setup-backup-" + digest([]byte(key + "\x00" + previousHash + "\x00" + contentHash))[:24]
	return filepath.Join(filepath.Dir(path), name)
}

func retiredSkillPaths(skillBase, scope string) []string {
	paths := make([]string, 0, 10)
	for _, name := range []string{"dyad-planning", "dyad-migration"} {
		for _, file := range []string{"SKILL.md", "agents/openai.yaml"} {
			paths = append(paths, filepath.Join(skillBase, ".agents", "skills", name, filepath.FromSlash(file)))
		}
		if scope == "project" {
			paths = append(paths, filepath.Join(".claude", "skills", name, "SKILL.md"))
		}
	}
	return paths
}

func cloneManifest(state manifest) manifest {
	clone := manifest{Schema: state.Schema, Files: map[string]string{}, Owned: map[string]bool{}, Separators: map[string]string{}, Created: map[string]bool{}, Pending: map[string]pendingInstall{}}
	for key, value := range state.Files {
		clone.Files[key] = value
	}
	for key, value := range state.Owned {
		clone.Owned[key] = value
	}
	for key, value := range state.Separators {
		clone.Separators[key] = value
	}
	for key, value := range state.Created {
		clone.Created[key] = value
	}
	for key, value := range state.Pending {
		clone.Pending[key] = value
	}
	return clone
}

// Run prepares a workspace and selected agent files. Dry runs write nothing.
// Updates require a matching recorded digest and preserve unrelated content.
func (s *Service) Run(ctx context.Context, start string, dryRun bool, options Options) (Result, error) {
	var preview workspace.InitResult
	var err error
	if options.Migrating {
		preview.Root, err = s.git.TopLevel(ctx, start)
		if err == nil {
			preview.Root, err = filepath.Abs(preview.Root)
		}
		preview.Noop = true
	} else {
		preview, err = s.workspace.Init(ctx, start, true)
	}
	if err != nil {
		return Result{}, err
	}
	scope := options.Scope
	if scope == "" {
		scope = "project"
	}
	if scope != "project" && scope != "user" {
		return Result{}, fmt.Errorf("scope must be project or user")
	}
	result := Result{Root: preview.Root, Scope: scope, DryRun: dryRun, Actions: make([]Action, 0)}
	if options.Update && !preview.Noop {
		return result, fmt.Errorf("initialize the workspace before updating setup")
	}
	target := preview.Root
	instructionPath := "AGENTS.md"
	metadataPath := manifestPath
	skillBase := "."
	if scope == "user" {
		target, err = s.userHome()
		if err != nil {
			return result, fmt.Errorf("resolve user home: %w", err)
		}
		home, err := filepath.Abs(target)
		if err != nil {
			return result, fmt.Errorf("resolve user home: %w", err)
		}
		target = home
		if options.Instructions {
			instructionFile, resolveErr := s.userInstructions(home)
			if resolveErr != nil {
				return result, resolveErr
			}
			instructionFile, err = filepath.Abs(instructionFile)
			if err != nil {
				return result, fmt.Errorf("resolve Codex instruction path: %w", err)
			}
			target, err = commonAncestor(home, filepath.Dir(instructionFile))
			if err != nil {
				return result, err
			}
			instructionPath, err = filepath.Rel(target, instructionFile)
			if err != nil {
				return result, err
			}
		}
		skillBase, err = filepath.Rel(target, home)
		if err != nil {
			return result, err
		}
		metadataPath = filepath.Join(skillBase, ".agents", "dyad", "setup.json")
	}
	root, err := os.OpenRoot(target)
	if err != nil {
		return result, fmt.Errorf("open repository root: %w", err)
	}
	defer root.Close()
	rootInfo, err := root.Stat(".")
	if err != nil {
		return result, err
	}
	plan, err := s.plan(ctx, root, preview.Root, target, instructionPath, metadataPath, skillBase, scope, options)
	if err != nil {
		return result, err
	}
	for _, path := range preview.Files {
		result.Actions = append(result.Actions, Action{Path: path, Action: "create"})
	}
	for _, file := range plan {
		path := filepath.ToSlash(file.path)
		if scope == "user" {
			if filepath.IsAbs(file.path) {
				path = file.path
			} else {
				path = filepath.Join(target, file.path)
			}
		}
		result.Actions = append(result.Actions, Action{Path: path, Action: file.action})
		if file.forced {
			result.ForceReplaced = true
		}
		if file.conflict != "" {
			result.Conflicts = append(result.Conflicts, file.conflict)
		}
	}
	result.PlanDigest = planDigest(preview, scope, target, plan)
	if options.ExpectedPlan != "" && options.ExpectedPlan != result.PlanDigest {
		return result, fmt.Errorf("setup plan changed after preview; review a new preview before applying")
	}
	if dryRun {
		return result, nil
	}
	if !options.Migrating {
		if _, err := s.workspace.Init(ctx, start, false); err != nil {
			return result, err
		}
	}
	currentIdentities := map[string]string{}
	for i := range plan {
		file := plan[i]
		if file.path == metadataPath && len(currentIdentities) > 0 {
			before := file.before
			for j := i; j < len(plan); j++ {
				if plan[j].path != metadataPath {
					continue
				}
				var state manifest
				if err := json.Unmarshal(plan[j].content, &state); err != nil {
					return result, fmt.Errorf("update setup identity checkpoint: %w", err)
				}
				for key, identity := range currentIdentities {
					pending, ok := state.Pending[key]
					if !ok {
						return result, fmt.Errorf("setup identity checkpoint lost pending install %s", key)
					}
					pending.CurrentID = identity
					state.Pending[key] = pending
				}
				content, err := json.MarshalIndent(state, "", "  ")
				if err != nil {
					return result, err
				}
				plan[j].before = before
				plan[j].content = append(content, '\n')
				if bytes.Equal(plan[j].before, plan[j].content) {
					plan[j].action = "unchanged"
				} else {
					plan[j].action = "update"
				}
				before = plan[j].content
			}
			file = plan[i]
		}
		if s.beforeApplyFile != nil {
			if err := s.beforeApplyFile(file.path); err != nil {
				return result, fmt.Errorf("setup stopped before writing %s: %w", file.path, err)
			}
		}
		if file.action == "unchanged" || file.action == "receipt-recovered" || file.action == "not-installed" || file.action == "conflict" {
			continue
		}
		file.rootPath = target
		file.rootInfo = rootInfo
		if err := applyFile(root, file, s.beforeReplaceFile, s.afterReplaceQuarantine); err != nil {
			return result, fmt.Errorf("setup stopped while writing %s; earlier changes may already have been applied: %w", file.path, err)
		}
		if file.receiptKey != "" && file.receiptPath != "" && (file.action == "create" || file.action == "update") {
			identity, err := fileIdentityAt(root, file.path)
			if err == nil {
				currentIdentities[file.receiptKey] = identity
			}
		}
		if s.afterApplyFile != nil {
			if err := s.afterApplyFile(file.path); err != nil {
				return result, fmt.Errorf("setup stopped after writing %s; earlier changes may already have been applied: %w", file.path, err)
			}
		}
	}
	return result, nil
}

func planDigest(preview workspace.InitResult, scope, target string, plan []plannedFile) string {
	var input bytes.Buffer
	fmt.Fprintf(&input, "%q %q %q %t %q\n", preview.Root, scope, target, preview.Noop, preview.Workspace)
	for _, path := range preview.Files {
		fmt.Fprintf(&input, "%q\n", path)
	}
	for _, file := range plan {
		fmt.Fprintf(&input, "%q %q %s %s %q %q %t %q %q %q\n", file.path, file.action, digest(file.before), digest(file.content), file.receiptPath, file.receiptHash, file.receiptResume, file.receiptPreviousPath, file.backupPath, file.receiptPreviousHash)
	}
	return digest(input.Bytes())
}

func (s *Service) plan(ctx context.Context, root *os.Root, repo, target, instructionPath, metadataPath, skillBase, scope string, options Options) ([]plannedFile, error) {
	var files []plannedFile
	if options.Instructions {
		files = append(files, plannedFile{path: instructionPath, content: []byte(instructions), instruction: true})
	}
	if options.Skills {
		entries, err := skillFiles(s.skillFiles)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			files = append(files, plannedFile{path: filepath.Join(skillBase, ".agents", "skills", filepath.FromSlash(entry.path)), content: entry.content, skill: true})
		}
	}
	if len(files) == 0 {
		return files, nil
	}
	if err := rejectSymlinks(root, metadataPath); err != nil {
		return nil, err
	}
	oldManifest, readErr := root.ReadFile(metadataPath)
	if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
		return nil, fmt.Errorf("read setup metadata: %w", readErr)
	}
	if options.Update && errors.Is(readErr, fs.ErrNotExist) {
		return nil, fmt.Errorf("no setup metadata found; run dyad setup before updating")
	}
	state := manifest{Schema: "dyad/setup@1", Files: map[string]string{}, Owned: map[string]bool{}, Separators: map[string]string{}, Created: map[string]bool{}, Pending: map[string]pendingInstall{}}
	if readErr == nil {
		if err := json.Unmarshal(oldManifest, &state); err != nil || state.Schema != "dyad/setup@1" || state.Files == nil {
			return nil, fmt.Errorf("invalid setup metadata; review %s before setup", metadataPath)
		}
		if state.Owned == nil {
			state.Owned = map[string]bool{}
		}
		if state.Separators == nil {
			state.Separators = map[string]string{}
		}
		if state.Created == nil {
			state.Created = map[string]bool{}
		}
		if state.Pending == nil {
			state.Pending = map[string]pendingInstall{}
		}
	}
	priorState := cloneManifest(state)
	var pendingKeys []string
	var cleanupFiles []plannedFile
	for i := range files {
		file := &files[i]
		key := filepath.ToSlash(file.path)
		if scope == "user" {
			key = filepath.ToSlash(filepath.Join(target, file.path))
		}
		if scope == "project" {
			ignored, err := s.git.IsIgnored(ctx, repo, key)
			if err != nil {
				return nil, fmt.Errorf("check ignore rules for %s: %w", key, err)
			}
			if ignored {
				return nil, fmt.Errorf("%s is ignored by Git; adjust ignore rules before setup", key)
			}
		}
		_, ownershipKnown := state.Owned[key]
		if err := rejectSymlinks(root, file.path); err != nil {
			return nil, err
		}
		data, err := root.ReadFile(file.path)
		if errors.Is(err, fs.ErrNotExist) {
			pending, found := state.Pending[key]
			if found && file.skill && pending.Marker != setupReceiptPath(skillBase, scope, key, pending.Digest) {
				return nil, fmt.Errorf("%s has an incomplete or ambiguous setup receipt; preserved", key)
			}
			if found && file.skill && pending.Backup != "" {
				wantBackup := setupBackupPath(file.path, key, pending.PreviousDigest, pending.Digest)
				if pending.Backup != wantBackup {
					return nil, fmt.Errorf("%s has an ambiguous update backup path; preserved", key)
				}
				file.backupPath = pending.Backup
			}
			if options.Update && file.instruction {
				file.action = "not-installed"
			} else {
				file.action = "create"
				state.Files[key] = digest(file.content)
				state.Owned[key] = true
				state.Created[key] = true
				if file.skill {
					hash := digest(file.content)
					marker := setupReceiptPath(skillBase, scope, key, hash)
					if !found {
						if _, markerErr := root.Lstat(marker); markerErr == nil {
							return nil, fmt.Errorf("setup receipt path %s already exists without ownership intent; preserved", marker)
						} else if !errors.Is(markerErr, fs.ErrNotExist) {
							return nil, markerErr
						}
					}
					file.receiptPath = marker
					file.receiptHash = hash
					file.receiptKey = key
					file.receiptResume = found && pending.Digest == hash
					if found && pending.Digest == hash {
						file.backupPath = pending.Backup
						file.receiptPreviousPath = pending.PreviousMarker
						file.receiptPreviousHash = pending.PreviousDigest
						state.Pending[key] = pending
					} else if found && options.Update {
						file.backupPath = pending.Backup
						file.receiptPreviousPath = pending.Marker
						file.receiptPreviousHash = pending.Digest
						state.Pending[key] = pendingInstall{Marker: marker, Digest: hash, PreviousDigest: pending.Digest, PreviousMarker: pending.Marker, PreviousID: pending.PreviousID, Backup: pending.Backup}
					} else {
						state.Pending[key] = pendingInstall{Marker: marker, Digest: hash}
					}
					pendingKeys = append(pendingKeys, key)
				}
			}
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file.path, err)
		}
		fileInfo, statErr := root.Lstat(file.path)
		if statErr != nil || !fileInfo.Mode().IsRegular() {
			return nil, fmt.Errorf("inspect %s before planning: %w", file.path, statErr)
		}
		latestInfo, statErr := root.Lstat(file.path)
		if statErr != nil || !os.SameFile(fileInfo, latestInfo) {
			return nil, fmt.Errorf("%s changed while setup was planning; rerun setup", file.path)
		}
		file.objectInfo = latestInfo
		pending, hasPending := state.Pending[key]
		if hasPending && file.skill {
			if pending.Marker != setupReceiptPath(skillBase, scope, key, pending.Digest) {
				return nil, fmt.Errorf("%s has an incomplete or ambiguous setup receipt; preserved", key)
			}
			markerInfo, markerErr := root.Lstat(pending.Marker)
			targetInfo, targetErr := root.Lstat(file.path)
			markerBytes, markerReadErr := root.ReadFile(pending.Marker)
			validReceipt := markerErr == nil && targetErr == nil && markerReadErr == nil && markerInfo.Mode().IsRegular() && targetInfo.Mode().IsRegular() && os.SameFile(markerInfo, targetInfo) && digest(markerBytes) == pending.Digest && digest(data) == pending.Digest
			if validReceipt {
				if pending.Digest != digest(file.content) && (!options.Update || pending.Digest != state.Files[key]) {
					return nil, fmt.Errorf("%s has an installed receipt for different content; update ownership is ambiguous", key)
				}
			} else {
				validPrevious := pending.PreviousDigest != "" && digest(data) == pending.PreviousDigest && options.Update && state.Files[key] == pending.Digest
				if validPrevious && pending.PreviousMarker != "" {
					previousMarker := setupReceiptPath(skillBase, scope, key, pending.PreviousDigest)
					previousInfo, previousErr := root.Lstat(previousMarker)
					previousData, previousReadErr := root.ReadFile(previousMarker)
					validPrevious = pending.PreviousMarker == previousMarker && previousErr == nil && previousReadErr == nil && previousInfo.Mode().IsRegular() && os.SameFile(previousInfo, targetInfo) && digest(previousData) == pending.PreviousDigest
				}
				if !validPrevious {
					return nil, fmt.Errorf("%s has an incomplete or ambiguous setup receipt; preserved", key)
				}
			}
		}
		file.before = data
		owned := data
		if file.instruction {
			start, end, err := instructionRange(data)
			if err != nil {
				return nil, err
			}
			if start < 0 {
				if options.Migrating && (bytes.Contains(data, []byte("start_task")) || bytes.Contains(data, []byte("central XDG ledger")) || bytes.Contains(data, []byte("get_task_execution_bundle"))) {
					return nil, fmt.Errorf("%s contains unmarked Classic instructions; move them inside the Dyad markers or remove them before migration (--force-agent-cutover does not replace unmarked files)", key)
				}
				if options.Update {
					file.action = "not-installed"
				} else {
					file.action = "append"
					state.Files[key] = digest(file.content)
					state.Owned[key] = true
					state.Separators[key] = instructionSeparator(data)
				}
				continue
			}
			owned = data[start:end]
			forceReplace := options.Migrating && options.ForceReplace
			if !bytes.Equal(owned, file.content) && ((options.Update && state.Files[key] == digest(owned)) || (options.Migrating && classicManagedDigest(key, digest(owned))) || forceReplace) {
				if forceReplace && !classicManagedDigest(key, digest(owned)) {
					file.forced = true
				}
				file.content = append(append(append([]byte{}, data[:start]...), file.content...), data[end:]...)
			}
		}
		if file.instruction && bytes.Equal(owned, []byte(instructions)) || !file.instruction && bytes.Equal(owned, file.content) {
			file.action = "unchanged"
			state.Files[key] = digest(owned)
			if pending, found := state.Pending[key]; found && file.skill {
				if pending.Digest == digest(file.content) && pending.Marker == setupReceiptPath(skillBase, scope, key, pending.Digest) {
					state.Owned[key] = true
					state.Created[key] = true
					if pending.CurrentID == "" {
						if identity, identityErr := fileIdentityAt(root, file.path); identityErr == nil {
							pending.CurrentID = identity
							state.Pending[key] = pending
						}
					}
					file.action = "unchanged"
					file.receiptPath = pending.Marker
					file.receiptHash = pending.Digest
					file.receiptKey = key
					file.receiptResume = true
					if pending.Backup != "" {
						if pending.Backup != setupBackupPath(file.path, key, pending.PreviousDigest, pending.Digest) {
							return nil, fmt.Errorf("%s has an ambiguous update backup path; preserved", key)
						}
						backupInfo, backupErr := root.Lstat(pending.Backup)
						if backupErr == nil {
							if err := verifyBackupFile(root, pending.Backup, pending.PreviousDigest, pending.PreviousMarker, backupInfo); err != nil {
								return nil, err
							}
							backupBytes, readErr := root.ReadFile(pending.Backup)
							if readErr != nil {
								return nil, readErr
							}
							cleanupFiles = append(cleanupFiles, plannedFile{path: pending.Backup, action: "backup-cleanup", before: backupBytes, objectInfo: backupInfo, receiptPreviousPath: pending.PreviousMarker, receiptPreviousHash: pending.PreviousDigest})
						} else if !errors.Is(backupErr, fs.ErrNotExist) {
							return nil, backupErr
						}
					}
				}
			} else if !ownershipKnown {
				state.Owned[key] = false
			}
		} else if (options.Update && state.Files[key] != "" && state.Files[key] == digest(owned)) || (hasPending && file.skill && options.Update && pending.PreviousDigest == digest(owned) && state.Files[key] == pending.Digest) || (options.Migrating && classicManagedDigest(key, digest(owned))) || (options.Migrating && options.ForceReplace && file.instruction) {
			file.action = "update"
			if file.instruction {
				state.Files[key] = digest([]byte(instructions))
			} else {
				state.Files[key] = digest(file.content)
			}
			state.Owned[key] = true
			if file.skill && options.Update {
				previous := digest(owned)
				hash := digest(file.content)
				marker := setupReceiptPath(skillBase, scope, key, hash)
				file.receiptPath = marker
				file.receiptHash = hash
				file.receiptKey = key
				file.receiptResume = hasPending && pending.Digest == hash
				previousMarker := ""
				if hasPending && pending.Digest == previous {
					previousMarker = pending.Marker
				} else if hasPending && pending.PreviousDigest == previous {
					previousMarker = pending.PreviousMarker
				}
				if previousMarker != "" {
					file.receiptPreviousPath = previousMarker
					file.receiptPreviousHash = previous
				}
				previousID := ""
				if previousMarker != "" {
					if hasPending && pending.PreviousDigest == previous && pending.PreviousMarker == previousMarker && pending.PreviousID != "" {
						previousID = pending.PreviousID
					} else {
						var identityErr error
						previousID, identityErr = fileIdentityAt(root, file.path)
						if identityErr != nil {
							return nil, fmt.Errorf("record durable identity for prior skill %s: %w", key, identityErr)
						}
					}
				}
				backup := setupBackupPath(file.path, key, previous, hash)
				file.backupPath = backup
				file.objectInfo = latestInfo
				state.Pending[key] = pendingInstall{Marker: marker, Digest: hash, PreviousDigest: previous, PreviousMarker: previousMarker, PreviousID: previousID, Backup: backup}
				pendingKeys = append(pendingKeys, key)
			}
		} else if options.Migrating && file.instruction {
			return nil, fmt.Errorf("%w: %s has different or modified content inside the Dyad markers; move your edits outside the markers, or rerun with --force-agent-cutover to replace the marked section", ErrModifiedContent, key)
		} else {
			return nil, fmt.Errorf("%w: %s has different or modified content; review it before setup", ErrModifiedContent, key)
		}
	}
	files = append(files, cleanupFiles...)
	// A pending intent is written before any new skill file is linked into
	// place. The receipt's hard-link identity distinguishes our interrupted
	// install from a byte-identical file that existed before setup.
	intentState := cloneManifest(priorState)
	for _, key := range pendingKeys {
		intentState.Files[key] = state.Files[key]
		intentState.Owned[key] = true
		intentState.Created[key] = true
		intentState.Pending[key] = state.Pending[key]
	}
	var intentCheckpoint *plannedFile
	if len(pendingKeys) > 0 {
		encoded, err := json.MarshalIndent(intentState, "", "  ")
		if err != nil {
			return nil, err
		}
		encoded = append(encoded, '\n')
		intentCheckpoint = &plannedFile{path: metadataPath, before: oldManifest, content: encoded, action: "create"}
		if readErr == nil {
			intentCheckpoint.action = "update"
		}
	}
	retired := retiredSkillPlan{}
	if options.Skills {
		retired = s.planRetiredSkills(root, target, instructionPath, skillBase, scope, state, options)
		files = append(files, retired.conflicts...)
	}
	if scope == "project" {
		ignored, err := s.git.IsIgnored(ctx, repo, metadataPath)
		if err != nil {
			return nil, fmt.Errorf("check setup metadata ignore rules: %w", err)
		}
		if ignored {
			return nil, fmt.Errorf("%s is ignored by Git; adjust ignore rules before setup", metadataPath)
		}
	}
	encoded, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return nil, err
	}
	encoded = append(encoded, '\n')
	metadata := plannedFile{path: metadataPath, before: oldManifest, content: encoded, action: "unchanged"}
	if readErr != nil {
		metadata.action = "create"
	} else if !bytes.Equal(oldManifest, encoded) {
		metadata.action = "update"
	}
	// Record the new skill ownership before deleting obsolete files. If a later
	// removal fails, a retry can recognize the installed dyad tree while the
	// manifest still proves ownership of every remaining old file.
	current := append([]plannedFile(nil), files...)
	checkpoint := metadata
	checkpoint.before = oldManifest
	checkpoint.content = encoded
	if len(retired.files) > 0 && metadata.action != "unchanged" {
		current = append(current, checkpoint)
	}
	current = append(current, retired.files...)
	if len(retired.files) == 0 {
		finalState := cloneManifest(state)
		for _, key := range retired.clearKeys {
			delete(finalState.Files, key)
			delete(finalState.Owned, key)
			delete(finalState.Created, key)
			delete(finalState.Separators, key)
		}
		finalBytes, err := json.MarshalIndent(finalState, "", "  ")
		if err != nil {
			return nil, err
		}
		finalBytes = append(finalBytes, '\n')
		if readErr != nil {
			metadata.action = "create"
			metadata.content = finalBytes
			current = append(current, metadata)
		} else if !bytes.Equal(oldManifest, finalBytes) || len(pendingKeys) > 0 {
			current = append(current, plannedFile{path: metadataPath, before: oldManifest, content: finalBytes, action: "update"})
		}
	} else {
		// A second manifest write clears ownership records for files that have
		// now been removed. The earlier checkpoint remains a retry point.
		currentState := cloneManifest(state)
		for _, key := range retired.clearKeys {
			delete(currentState.Files, key)
			delete(currentState.Owned, key)
			delete(currentState.Created, key)
			delete(currentState.Separators, key)
		}
		finalBytes, err := json.MarshalIndent(currentState, "", "  ")
		if err != nil {
			return nil, err
		}
		finalBytes = append(finalBytes, '\n')
		if !bytes.Equal(encoded, finalBytes) || len(pendingKeys) > 0 {
			current = append(current, plannedFile{path: metadataPath, before: encoded, content: finalBytes, action: "update"})
		}
	}
	if intentCheckpoint != nil {
		// Existing manifest writes become the next checkpoint after install.
		// Preserve their exact planned content while rebasing their expected
		// before-image to the intent checkpoint.
		var metadataFiles []plannedFile
		var ordinary, installs []plannedFile
		for _, file := range current {
			if file.path == metadataPath {
				metadataFiles = append(metadataFiles, file)
			} else if file.receiptPath != "" && (file.action == "create" || file.action == "update") {
				installs = append(installs, file)
			} else {
				ordinary = append(ordinary, file)
			}
		}
		if len(metadataFiles) > 0 {
			metadataFiles[0].before = intentCheckpoint.content
			if bytes.Equal(metadataFiles[0].content, intentCheckpoint.content) && len(pendingKeys) == 0 {
				metadataFiles[0].action = "unchanged"
			} else {
				metadataFiles[0].action = "update"
			}
			for i := 1; i < len(metadataFiles); i++ {
				metadataFiles[i].before = metadataFiles[i-1].content
			}
		}
		var removals, other []plannedFile
		for _, file := range ordinary {
			if file.action == "remove" {
				removals = append(removals, file)
			} else {
				other = append(other, file)
			}
		}
		ordered := []plannedFile{*intentCheckpoint}
		ordered = append(ordered, installs...)
		ordered = append(ordered, other...)
		ordered = append(ordered, metadataFiles...)
		ordered = append(ordered, removals...)
		current = ordered
	}
	return current, nil
}

func (s *Service) planRetiredSkills(root *os.Root, target, instructionPath, skillBase, scope string, state manifest, options Options) retiredSkillPlan {
	plan := retiredSkillPlan{}
	retired := retiredSkillPaths(skillBase, scope)
	retiredKeys := make(map[string]string, len(retired))
	for _, path := range retired {
		retiredKeys[manifestKey(target, path, scope)] = path
	}
	knownKeys := make(map[string]bool, len(retiredKeys)+1)
	for key := range retiredKeys {
		knownKeys[key] = true
	}
	knownKeys[manifestKey(target, instructionPath, scope)] = true
	newFiles, _ := skillFiles(s.skillFiles)
	for _, file := range newFiles {
		path := filepath.Join(skillBase, ".agents", "skills", filepath.FromSlash(file.path))
		knownKeys[manifestKey(target, path, scope)] = true
	}

	stateKeys := make([]string, 0, len(state.Files))
	for key := range state.Files {
		stateKeys = append(stateKeys, key)
	}
	sort.Strings(stateKeys)
	for _, key := range stateKeys {
		if !knownKeys[key] {
			plan.conflicts = append(plan.conflicts, plannedFile{path: filepath.FromSlash(key), action: "conflict", conflict: fmt.Sprintf("%s is an unknown setup manifest target; preserved", key)})
		}
	}
	for _, path := range retired {
		key := manifestKey(target, path, scope)
		expectedHash, tracked := state.Files[key]
		if err := rejectSymlinks(root, path); err != nil {
			plan.conflicts = append(plan.conflicts, plannedFile{path: path, action: "conflict", conflict: fmt.Sprintf("%s is unsafe; preserved: %v", path, err)})
			continue
		}
		info, err := root.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			if tracked {
				plan.clearKeys = append(plan.clearKeys, key)
			}
			continue
		}
		if err != nil {
			plan.conflicts = append(plan.conflicts, plannedFile{path: path, action: "conflict", conflict: fmt.Sprintf("inspect retired skill %s: %v; preserved", path, err)})
			continue
		}
		if !info.Mode().IsRegular() {
			plan.conflicts = append(plan.conflicts, plannedFile{path: path, action: "conflict", conflict: fmt.Sprintf("%s is not a regular file; preserved", path)})
			continue
		}
		content, err := root.ReadFile(path)
		if err != nil {
			plan.conflicts = append(plan.conflicts, plannedFile{path: path, action: "conflict", conflict: fmt.Sprintf("read retired skill %s: %v; preserved", path, err)})
			continue
		}
		if tracked {
			owned, ownershipKnown := state.Owned[key]
			if !ownershipKnown {
				plan.conflicts = append(plan.conflicts, plannedFile{path: path, action: "conflict", before: content, conflict: fmt.Sprintf("%s has ambiguous legacy ownership; preserved", path)})
				continue
			}
			if !owned {
				plan.conflicts = append(plan.conflicts, plannedFile{path: path, action: "conflict", before: content, conflict: fmt.Sprintf("%s is marked unowned; preserved", path)})
				continue
			}
			if digest(content) != expectedHash {
				plan.conflicts = append(plan.conflicts, plannedFile{path: path, action: "conflict", before: content, conflict: fmt.Sprintf("%s differs from its ownership digest; preserved", path)})
				continue
			}
		} else if !options.Migrating || !classicManagedDigest(path, digest(content)) {
			if !options.Migrating || !options.ForceReplace {
				plan.conflicts = append(plan.conflicts, plannedFile{path: path, action: "conflict", before: content, conflict: fmt.Sprintf("%s has no ownership record or recognized Classic content; preserved", path)})
				continue
			}
			plan.files = append(plan.files, plannedFile{path: path, action: "remove", before: content, forced: true})
			continue
		}
		plan.files = append(plan.files, plannedFile{path: path, action: "remove", before: content})
		if tracked {
			plan.clearKeys = append(plan.clearKeys, key)
		}
	}
	return plan
}

func codexInstructionsPath(home string) (string, error) {
	codexDir := os.Getenv("CODEX_HOME")
	if codexDir == "" {
		codexDir = filepath.Join(home, ".codex")
	}
	return filepath.Join(codexDir, "AGENTS.md"), nil
}

func commonAncestor(first, second string) (string, error) {
	for {
		rel, err := filepath.Rel(first, second)
		if err != nil {
			return "", fmt.Errorf("user home and Codex home must be on the same volume: %w", err)
		}
		if rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return first, nil
		}
		parent := filepath.Dir(first)
		if parent == first {
			return "", fmt.Errorf("cannot find a common directory for user and Codex homes")
		}
		first = parent
	}
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func instructionRange(data []byte) (int, int, error) {
	begin, end := []byte("<!-- dyad:begin -->"), []byte("<!-- dyad:end -->")
	if bytes.Count(data, begin) == 0 && bytes.Count(data, end) == 0 {
		return -1, -1, nil
	}
	if bytes.Count(data, begin) != 1 || bytes.Count(data, end) != 1 {
		return 0, 0, fmt.Errorf("AGENTS.md has incomplete or duplicate Dyad section markers")
	}
	start := bytes.Index(data, begin)
	stop := bytes.Index(data, end) + len(end)
	if stop <= start {
		return 0, 0, fmt.Errorf("AGENTS.md has invalid Dyad section markers")
	}
	if stop < len(data) && data[stop] == '\n' {
		stop++
	}
	return start, stop, nil
}

func rejectSymlinks(root *os.Root, path string) error {
	parts := strings.Split(filepath.Clean(path), string(filepath.Separator))
	for i := range parts {
		part := filepath.Join(parts[:i+1]...)
		info, err := root.Lstat(part)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("inspect %s: %w", part, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symlink; setup requires ordinary project files", part)
		}
		if i < len(parts)-1 && !info.IsDir() {
			return fmt.Errorf("%s is not a directory", part)
		}
		if i == len(parts)-1 && !info.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", part)
		}
	}
	return nil
}

func applyFile(root *os.Root, plan plannedFile, beforeReplace, afterQuarantine func(string) error) error {
	if err := rejectSymlinks(root, plan.path); err != nil {
		return err
	}
	if plan.action == "backup-cleanup" {
		info, err := root.Lstat(plan.path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || !info.Mode().IsRegular() || (plan.objectInfo != nil && !os.SameFile(info, plan.objectInfo)) {
			return fmt.Errorf("update backup %s changed; preserved", plan.path)
		}
		data, err := root.ReadFile(plan.path)
		if err != nil || !bytes.Equal(data, plan.before) {
			return fmt.Errorf("update backup %s changed; preserved", plan.path)
		}
		if err := verifyBackupFile(root, plan.path, plan.receiptPreviousHash, plan.receiptPreviousPath, info); err != nil {
			return err
		}
		return root.Remove(plan.path)
	}
	if plan.action == "remove" {
		current, err := root.ReadFile(plan.path)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, plan.before) {
			return fmt.Errorf("file changed after setup preview; rerun setup")
		}
		info, err := root.Lstat(plan.path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s is no longer a regular file; rerun setup", plan.path)
		}
		return root.Remove(plan.path)
	}
	if plan.action == "create" {
		if dir := filepath.Dir(plan.path); dir != "." {
			if err := root.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			if err := rejectSymlinks(root, plan.path); err != nil {
				return err
			}
		}
		if plan.receiptPath != "" {
			if err := ensureSetupReceipt(root, plan.receiptPath, plan.content, plan.receiptHash, plan.receiptResume); err != nil {
				return err
			}
			if plan.backupPath != "" {
				backupInfo, err := root.Lstat(plan.backupPath)
				if err != nil || !backupInfo.Mode().IsRegular() {
					return fmt.Errorf("interrupted update backup %s is unavailable; preserved", plan.backupPath)
				}
				if err := verifyBackupFile(root, plan.backupPath, plan.receiptPreviousHash, plan.receiptPreviousPath, backupInfo); err != nil {
					return err
				}
			}
			if err := root.Link(plan.receiptPath, plan.path); err != nil {
				return err
			}
			if plan.backupPath != "" {
				backupInfo, err := root.Lstat(plan.backupPath)
				if err != nil || !backupInfo.Mode().IsRegular() {
					return fmt.Errorf("interrupted update backup %s changed after install; preserved", plan.backupPath)
				}
				if err := verifyBackupFile(root, plan.backupPath, plan.receiptPreviousHash, plan.receiptPreviousPath, backupInfo); err != nil {
					return err
				}
				if err := root.Remove(plan.backupPath); err != nil {
					return fmt.Errorf("installed updated skill but could not remove verified backup %s: %w", plan.backupPath, err)
				}
			}
			return nil
		}
		file, err := root.OpenFile(plan.path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return err
		}
		_, writeErr := file.Write(plan.content)
		return errors.Join(writeErr, file.Close())
	}
	current, err := root.ReadFile(plan.path)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, plan.before) {
		return fmt.Errorf("file changed after setup preview; rerun setup")
	}
	if plan.receiptPath != "" {
		if err := verifyReceiptLink(root, plan.receiptPreviousPath, plan.path, plan.receiptPreviousHash); err != nil {
			return err
		}
		if err := ensureSetupReceipt(root, plan.receiptPath, plan.content, plan.receiptHash, plan.receiptResume); err != nil {
			return err
		}
		if plan.objectInfo != nil {
			currentInfo, statErr := root.Lstat(plan.path)
			if statErr != nil || !os.SameFile(currentInfo, plan.objectInfo) {
				return fmt.Errorf("%s was replaced after setup preview; preserving it", plan.path)
			}
		}
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		temp := filepath.Join(filepath.Dir(plan.path), ".dyad-setup-"+id.String())
		if err := root.Link(plan.receiptPath, temp); err != nil {
			return err
		}
		defer root.Remove(temp)
		current, err = root.ReadFile(plan.path)
		if err != nil || !bytes.Equal(current, plan.before) {
			return fmt.Errorf("file changed during setup; rerun setup")
		}
		if err := verifyReceiptLink(root, plan.receiptPreviousPath, plan.path, plan.receiptPreviousHash); err != nil {
			return err
		}
		if beforeReplace != nil {
			if err := beforeReplace(plan.path); err != nil {
				return err
			}
		}
		return replaceSetupFileNoClobber(root, plan, temp, afterQuarantine)
	}
	content := plan.content
	if plan.action == "append" {
		content = append(append(append([]byte{}, current...), []byte(instructionSeparator(current))...), content...)
	}
	info, err := root.Stat(plan.path)
	if err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	temp := filepath.Join(filepath.Dir(plan.path), ".dyad-setup-"+id.String())
	file, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	_, writeErr := file.Write(content)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	if err := rejectSymlinks(root, plan.path); err != nil {
		return err
	}
	current, err = root.ReadFile(plan.path)
	if err != nil || !bytes.Equal(current, plan.before) {
		return fmt.Errorf("file changed during setup; rerun setup")
	}
	return root.Rename(temp, plan.path)
}

func ensureSetupReceipt(root *os.Root, path string, content []byte, contentHash string, allowExisting bool) error {
	if err := rejectSymlinks(root, path); err != nil {
		return err
	}
	if dir := filepath.Dir(path); dir != "." {
		if err := root.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	marker, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	if errors.Is(err, fs.ErrExist) && !allowExisting {
		return fmt.Errorf("setup receipt %s appeared after planning; preserving it", path)
	}
	if err == nil {
		_, writeErr := marker.Write(content)
		if writeErr == nil {
			writeErr = marker.Sync()
		}
		if closeErr := marker.Close(); writeErr != nil || closeErr != nil {
			return errors.Join(writeErr, closeErr)
		}
	}
	info, err := root.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("setup receipt %s is not a regular file", path)
	}
	data, err := root.ReadFile(path)
	if err != nil || digest(data) != contentHash {
		return fmt.Errorf("setup receipt %s has unexpected content", path)
	}
	return nil
}

func verifyBackupFile(root *os.Root, path, expectedHash, receipt string, info fs.FileInfo) error {
	if info == nil || !info.Mode().IsRegular() {
		return fmt.Errorf("update backup %s is not a regular file; preserved", path)
	}
	data, err := root.ReadFile(path)
	if err != nil || digest(data) != expectedHash {
		return fmt.Errorf("update backup %s does not match its recorded digest; preserved", path)
	}
	if receipt != "" {
		receiptInfo, receiptErr := root.Lstat(receipt)
		if receiptErr != nil || !receiptInfo.Mode().IsRegular() || !os.SameFile(receiptInfo, info) {
			return fmt.Errorf("update backup %s no longer matches its prior receipt; preserved", path)
		}
	}
	return nil
}

func replaceSetupFileNoClobber(root *os.Root, plan plannedFile, temp string, afterQuarantine func(string) error) error {
	if !teardownNoReplaceRenameAvailable() {
		return fmt.Errorf("this platform cannot move setup updates without replacing a concurrent file; preserved %s", plan.path)
	}
	if plan.backupPath == "" || plan.rootPath == "" || plan.rootInfo == nil {
		return fmt.Errorf("setup update for %s has no safe recovery path", plan.path)
	}
	if _, err := root.Lstat(plan.backupPath); err == nil {
		return fmt.Errorf("setup recovery path %s already exists; preserving target", plan.backupPath)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := renameTeardownNoReplace(plan.rootPath, plan.path, plan.backupPath, plan.rootInfo); err != nil {
		return fmt.Errorf("move reviewed target to no-clobber recovery path: %w", err)
	}
	if afterQuarantine != nil {
		if err := afterQuarantine(plan.path); err != nil {
			return fmt.Errorf("setup stopped with the reviewed target preserved at %s: %w", filepath.Join(plan.rootPath, plan.backupPath), err)
		}
	}
	restore := func(cause error) error {
		if restoreErr := renameTeardownNoReplace(plan.rootPath, plan.backupPath, plan.path, plan.rootInfo); restoreErr != nil {
			return fmt.Errorf("%w; reviewed file is preserved at %s because restoration would replace concurrent content: %v", cause, filepath.Join(plan.rootPath, plan.backupPath), restoreErr)
		}
		return cause
	}
	backupInfo, err := root.Lstat(plan.backupPath)
	if err != nil {
		return fmt.Errorf("reviewed file moved to recovery path %s but cannot be inspected: %w", plan.backupPath, err)
	}
	backupBytes, err := root.ReadFile(plan.backupPath)
	if err != nil {
		return restore(err)
	}
	if plan.objectInfo != nil && !os.SameFile(plan.objectInfo, backupInfo) || !bytes.Equal(backupBytes, plan.before) {
		return restore(fmt.Errorf("%s was replaced during setup; preserved it", plan.path))
	}
	if err := verifyReceiptLink(root, plan.receiptPreviousPath, plan.backupPath, plan.receiptPreviousHash); err != nil {
		return restore(err)
	}
	if err := root.Link(temp, plan.path); err != nil {
		return restore(fmt.Errorf("cannot install updated file without replacing concurrent content: %w", err))
	}
	tempInfo, err := root.Lstat(temp)
	if err != nil {
		return fmt.Errorf("updated target exists but temporary inode could not be inspected; prior file preserved at %s: %w", plan.backupPath, err)
	}
	targetInfo, err := root.Lstat(plan.path)
	if err != nil || !os.SameFile(tempInfo, targetInfo) {
		return fmt.Errorf("%s changed during no-clobber install; prior file preserved at %s", plan.path, plan.backupPath)
	}
	if err := verifyReceiptLink(root, plan.receiptPath, plan.path, plan.receiptHash); err != nil {
		return fmt.Errorf("updated target changed during install; prior file preserved at %s: %w", plan.backupPath, err)
	}
	if err := root.Remove(temp); err != nil {
		return fmt.Errorf("updated target installed but temporary link remains at %s: %w", temp, err)
	}
	backupInfo, err = root.Lstat(plan.backupPath)
	if err != nil || plan.objectInfo != nil && !os.SameFile(backupInfo, plan.objectInfo) {
		return fmt.Errorf("updated target installed but old file at %s changed and was preserved", plan.backupPath)
	}
	if err := root.Remove(plan.backupPath); err != nil {
		return fmt.Errorf("updated target installed but old file remains at %s: %w", plan.backupPath, err)
	}
	return nil
}

func verifyReceiptLink(root *os.Root, receipt, target, expectedHash string) error {
	if receipt == "" {
		return nil
	}
	receiptInfo, err := root.Lstat(receipt)
	if err != nil || !receiptInfo.Mode().IsRegular() {
		return fmt.Errorf("previous setup receipt %s is unavailable; preserving target", receipt)
	}
	targetInfo, err := root.Lstat(target)
	if err != nil || !targetInfo.Mode().IsRegular() || !os.SameFile(receiptInfo, targetInfo) {
		return fmt.Errorf("%s no longer matches its previous setup receipt; preserving target", target)
	}
	data, err := root.ReadFile(receipt)
	if err != nil || digest(data) != expectedHash {
		return fmt.Errorf("previous setup receipt %s has unexpected content; preserving target", receipt)
	}
	return nil
}

func instructionSeparator(before []byte) string {
	if len(before) == 0 || bytes.HasSuffix(before, []byte("\n\n")) {
		return ""
	}
	if bytes.HasSuffix(before, []byte("\n")) {
		return "\n"
	}
	return "\n\n"
}
