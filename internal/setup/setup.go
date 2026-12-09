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
	"strings"

	"github.com/albetnov/dyad/internal/workspace"
	"github.com/albetnov/dyad/skills"
	"github.com/google/uuid"
)

const instructions = "<!-- dyad:begin -->\n## Dyad\n\nWhen a repository contains `.dyad/manifest.yaml`, read `.dyad/CONTEXT.md` and the relevant task before working. Use `dyad context resolve TASK_UUID` to discover linked context, `dyad ready` and `dyad task claim TASK_UUID` for local coordination, and `dyad validate` before guarded completion. Record task progress and handoff in repository documents. Consult the `dyad-planning` skill when available.\n<!-- dyad:end -->\n"
const manifestPath = ".dyad/setup.json"

// Git is the repository boundary required to prepare project files.
type Git interface{ workspace.Git }

// Service coordinates workspace initialization and project onboarding.
type Service struct {
	git              Git
	workspace        *workspace.Service
	userHome         func() (string, error)
	userInstructions func(string) (string, error)
	mcpEnv           func(string) string
	mcpLookPathFn    func(string) (string, error)
	mcpRunFn         func(context.Context, string, string, []string, map[string]string) ([]byte, error)
}

// NewService constructs a project setup service.
func NewService(git Git, workspaceService *workspace.Service) *Service {
	return &Service{git: git, workspace: workspaceService, userHome: os.UserHomeDir, userInstructions: codexInstructionsPath, mcpEnv: os.Getenv, mcpLookPathFn: exec.LookPath, mcpRunFn: runMCPCommand}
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

// Options chooses onboarding components and whether to update them.
type Options struct {
	Instructions bool
	Skills       bool
	Update       bool
	Scope        string
	ExpectedPlan string
	// Migrating plans agent files for a workspace that migration will create.
	Migrating bool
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
}

type manifest struct {
	Schema     string            `json:"schema"`
	Files      map[string]string `json:"files"`
	Owned      map[string]bool   `json:"owned"`
	Separators map[string]string `json:"instruction_separators,omitempty"`
	Created    map[string]bool   `json:"created,omitempty"`
}
type plannedFile struct {
	path        string
	action      string
	before      []byte
	content     []byte
	instruction bool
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
			path = filepath.Join(target, file.path)
		}
		result.Actions = append(result.Actions, Action{Path: path, Action: file.action})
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
	for _, file := range plan {
		if file.action == "unchanged" || file.action == "not-installed" {
			continue
		}
		if err := applyFile(root, file); err != nil {
			return result, fmt.Errorf("setup stopped while writing %s; earlier changes may already have been applied: %w", file.path, err)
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
		fmt.Fprintf(&input, "%q %q %s %s\n", file.path, file.action, digest(file.before), digest(file.content))
	}
	return digest(input.Bytes())
}

func (s *Service) plan(ctx context.Context, root *os.Root, repo, target, instructionPath, metadataPath, skillBase, scope string, options Options) ([]plannedFile, error) {
	var files []plannedFile
	if options.Instructions {
		files = append(files, plannedFile{path: instructionPath, content: []byte(instructions), instruction: true})
	}
	if options.Skills {
		for _, path := range []string{"dyad-planning/SKILL.md", "dyad-planning/agents/openai.yaml", "dyad-migration/SKILL.md", "dyad-migration/agents/openai.yaml"} {
			content, err := fs.ReadFile(skills.Files, path)
			if err != nil {
				return nil, fmt.Errorf("read embedded skill %s: %w", path, err)
			}
			files = append(files, plannedFile{path: filepath.Join(skillBase, ".agents", "skills", filepath.FromSlash(path)), content: content})
		}
		// Classic also installed skills in Claude's project-local layout.
		if options.Migrating && scope == "project" {
			for _, name := range []string{"dyad-planning", "dyad-migration"} {
				path := filepath.Join(".claude", "skills", name, "SKILL.md")
				if err := rejectSymlinks(root, path); err != nil {
					return nil, err
				}
				if _, err := root.Lstat(path); err == nil {
					content, readErr := fs.ReadFile(skills.Files, name+"/SKILL.md")
					if readErr != nil {
						return nil, readErr
					}
					files = append(files, plannedFile{path: path, content: content})
				} else if !errors.Is(err, fs.ErrNotExist) {
					return nil, err
				}
			}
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
	state := manifest{Schema: "dyad/setup@1", Files: map[string]string{}, Owned: map[string]bool{}, Separators: map[string]string{}, Created: map[string]bool{}}
	manifestExisted := readErr == nil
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
	}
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
			if options.Update {
				file.action = "not-installed"
			} else {
				file.action = "create"
				state.Files[key] = digest(file.content)
				state.Owned[key] = true
				state.Created[key] = true
			}
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file.path, err)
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
					return nil, fmt.Errorf("%s contains unmarked Classic instructions; review and update them before migration", key)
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
			if !bytes.Equal(owned, file.content) && ((options.Update && state.Files[key] == digest(owned)) || (options.Migrating && classicManagedDigest(key, digest(owned)))) {
				file.content = append(append(append([]byte{}, data[:start]...), file.content...), data[end:]...)
			}
		}
		if file.instruction && bytes.Equal(owned, []byte(instructions)) || !file.instruction && bytes.Equal(owned, file.content) {
			file.action = "unchanged"
			if !options.Update || state.Files[key] != "" {
				state.Files[key] = digest(owned)
			}
			if !ownershipKnown && !manifestExisted {
				state.Owned[key] = false
			}
		} else if (options.Update && state.Files[key] != "" && state.Files[key] == digest(owned)) || (options.Migrating && classicManagedDigest(key, digest(owned))) {
			file.action = "update"
			if file.instruction {
				state.Files[key] = digest([]byte(instructions))
			} else {
				state.Files[key] = digest(file.content)
			}
			state.Owned[key] = true
		} else {
			return nil, fmt.Errorf("%s has different or modified content; review it before setup", key)
		}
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
	return append(files, metadata), nil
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

func applyFile(root *os.Root, plan plannedFile) error {
	if err := rejectSymlinks(root, plan.path); err != nil {
		return err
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

func instructionSeparator(before []byte) string {
	if len(before) == 0 || bytes.HasSuffix(before, []byte("\n\n")) {
		return ""
	}
	if bytes.HasSuffix(before, []byte("\n")) {
		return "\n"
	}
	return "\n\n"
}
