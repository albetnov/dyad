package setup

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/tailscale/hujson"
)

// HookAction describes one planned hook-manifest change.
type HookAction struct {
	Client string `json:"client"`
	Path   string `json:"path"`
	Action string `json:"action"`
}

// HookResult is a write-free preview or result of configuring hooks.
type HookResult struct {
	Scope      string       `json:"scope"`
	DryRun     bool         `json:"dry_run"`
	PlanDigest string       `json:"plan_digest"`
	Actions    []HookAction `json:"actions"`
	Notes      []string     `json:"notes"`
}

// HookStatus reports the wiring truth for one harness hook manifest as
// found on disk. State is one of installed, missing, drifted, or
// binary-missing.
type HookStatus struct {
	Client  string `json:"client"`
	Path    string `json:"path"`
	State   string `json:"state"`
	Command string `json:"command,omitempty"`
}

type hookAgent struct {
	id, name string
	paths    func(*Service, MCPScope, string) (mcpLocation, error)
	plugin   bool
}

var hookCatalog = []hookAgent{
	{id: "claude", name: "Claude Code", paths: claudeHookPaths},
	{id: "codex", name: "Codex", paths: codexHookPaths},
	{id: "opencode", name: "OpenCode", paths: opencodeHookPaths, plugin: true},
}

func opencodeHookPaths(s *Service, scope MCPScope, root string) (mcpLocation, error) {
	if scope == MCPProject {
		return projectMCPPath(root, filepath.Join(".opencode", "plugins", "dyad.ts")), nil
	}
	config, err := configRoot(s, "XDG_CONFIG_HOME", ".config")
	return userMCPPath(config, filepath.Join("opencode", "plugins", "dyad.ts")), err
}

func claudeHookPaths(s *Service, scope MCPScope, root string) (mcpLocation, error) {
	if scope == MCPProject {
		return projectMCPPath(root, filepath.Join(".claude", "settings.local.json")), nil
	}
	if base := strings.TrimSpace(s.mcpEnv("CLAUDE_CONFIG_DIR")); base != "" {
		return userMCPPath(base, "settings.json"), nil
	}
	home, err := s.userHome()
	return userMCPPath(home, filepath.Join(".claude", "settings.json")), err
}

func codexHookPaths(s *Service, scope MCPScope, root string) (mcpLocation, error) {
	if scope == MCPProject {
		return projectMCPPath(root, filepath.Join(".codex", "hooks.json")), nil
	}
	home, err := s.userHome()
	if err != nil {
		return mcpLocation{}, err
	}
	base := s.mcpEnv("CODEX_HOME")
	if base == "" {
		base = filepath.Join(home, ".codex")
	}
	return userMCPPath(base, "hooks.json"), nil
}

// hookCommandFor renders the shell command a manifest invokes for the
// resolved dyad binary.
func hookCommandFor(binary string) string {
	if binary == "" {
		binary = "dyad"
	}
	return shellQuote(binary) + " hook"
}

func shellQuote(value string) string {
	if value != "" && !strings.ContainsAny(value, " \t'\"\\$`!") {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

// isDyadHookCommand reports whether a manifest command invokes a dyad
// binary's hook subcommand, regardless of the binary's install path.
func isDyadHookCommand(command string) bool {
	trimmed := strings.TrimSpace(command)
	if !strings.HasSuffix(trimmed, " hook") {
		return false
	}
	binary := strings.Trim(strings.TrimSpace(trimmed[:len(trimmed)-len(" hook")]), "'\"")
	return strings.Contains(filepath.Base(binary), "dyad")
}

func desiredHookGroups(command string) map[string]any {
	hook := map[string]any{"type": "command", "command": command}
	return map[string]any{
		"PostToolUse": []any{map[string]any{
			"matcher": "Edit|Write|MultiEdit",
			"hooks":   []any{hook},
		}},
		"Stop": []any{map[string]any{
			"hooks": []any{hook},
		}},
	}
}

// dyadHookGroupIndexes locates Dyad-owned groups per event in a decoded
// settings document. It returns event -> indexes into that event's array.
func dyadHookGroupIndexes(root map[string]any) (map[string][]int, error) {
	result := map[string][]int{}
	rawHooks, present := root["hooks"]
	if !present {
		return result, nil
	}
	hooksObject, ok := rawHooks.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("hooks is not an object; review it before setup")
	}
	events := make([]string, 0, len(hooksObject))
	for event := range hooksObject {
		events = append(events, event)
	}
	sort.Strings(events)
	for _, event := range events {
		groups, ok := hooksObject[event].([]any)
		if !ok {
			return nil, fmt.Errorf("hooks.%s is not an array; review it before setup", event)
		}
		for index, group := range groups {
			if hookGroupIsDyad(group) {
				result[event] = append(result[event], index)
			}
		}
	}
	return result, nil
}

func hookGroupIsDyad(group any) bool {
	object, ok := group.(map[string]any)
	if !ok {
		return false
	}
	hooks, ok := object["hooks"].([]any)
	if !ok {
		return false
	}
	for _, entry := range hooks {
		if command, ok := entry.(map[string]any)["command"].(string); ok && isDyadHookCommand(command) {
			return true
		}
	}
	return false
}

func hookGroupCommand(group any) string {
	object, ok := group.(map[string]any)
	if !ok {
		return ""
	}
	hooks, ok := object["hooks"].([]any)
	if !ok || len(hooks) == 0 {
		return ""
	}
	command, _ := hooks[0].(map[string]any)["command"].(string)
	return command
}

// mergeDyadHooks returns data with Dyad hook groups merged in, preserving
// unrelated settings and foreign hook groups (hujson patch, like MCP
// merging). changed reports whether the bytes differ semantically.
func mergeDyadHooks(data []byte, command string) (after []byte, changed bool, err error) {
	desired := desiredHookGroups(command)
	if len(bytes.TrimSpace(data)) == 0 {
		document := map[string]any{"hooks": desired}
		encoded, err := json.MarshalIndent(document, "", "  ")
		if err != nil {
			return nil, false, err
		}
		return append(encoded, '\n'), true, nil
	}
	root, err := decodeMCPJSONObject(data)
	if err != nil {
		return nil, false, err
	}
	indexes, err := dyadHookGroupIndexes(root)
	if err != nil {
		return nil, false, err
	}
	value, err := hujson.Parse(bytes.Clone(data))
	if err != nil {
		return nil, false, err
	}
	var ops []map[string]any
	rawHooks, hooksPresent := root["hooks"]
	if !hooksPresent {
		ops = append(ops, map[string]any{"op": "add", "path": "/hooks", "value": desired})
	} else {
		hooksObject := rawHooks.(map[string]any)
		for _, event := range []string{"PostToolUse", "Stop"} {
			groups, present := hooksObject[event]
			if !present {
				ops = append(ops, map[string]any{"op": "add", "path": "/hooks/" + event, "value": desired[event]})
				continue
			}
			groupList := groups.([]any)
			found := indexes[event]
			if len(found) == 0 {
				ops = append(ops, map[string]any{"op": "add", "path": "/hooks/" + event + "/-", "value": desired[event].([]any)[0]})
				continue
			}
			index := found[0]
			if hookGroupCommand(groupList[index]) != command {
				ops = append(ops, map[string]any{
					"op":    "replace",
					"path":  fmt.Sprintf("/hooks/%s/%d/hooks/0/command", event, index),
					"value": command,
				})
			}
		}
	}
	if len(ops) == 0 {
		return bytes.Clone(data), false, nil
	}
	patch, _ := json.Marshal(ops)
	if err := value.Patch(patch); err != nil {
		return nil, false, err
	}
	return value.Pack(), true, nil
}

// removeDyadHooks returns data with Dyad-owned hook groups removed,
// preserving foreign entries. Empty event arrays and an empty hooks object
// are removed as well.
func removeDyadHooks(data []byte) ([]byte, bool, error) {
	root, err := decodeMCPJSONObject(data)
	if err != nil {
		return nil, false, err
	}
	indexes, err := dyadHookGroupIndexes(root)
	if err != nil {
		return nil, false, err
	}
	if len(indexes) == 0 {
		return bytes.Clone(data), false, nil
	}
	hooksObject := root["hooks"].(map[string]any)
	var ops []map[string]any
	events := make([]string, 0, len(indexes))
	for event := range indexes {
		events = append(events, event)
	}
	sort.Strings(events)
	remainingEvents := 0
	for _, event := range events {
		groups := hooksObject[event].([]any)
		idx := append([]int(nil), indexes[event]...)
		sort.Sort(sort.Reverse(sort.IntSlice(idx)))
		for _, index := range idx {
			ops = append(ops, map[string]any{"op": "remove", "path": fmt.Sprintf("/hooks/%s/%d", event, index)})
		}
		if len(groups)-len(idx) > 0 {
			remainingEvents++
		}
	}
	for _, event := range events {
		groups := hooksObject[event].([]any)
		if len(groups)-len(indexes[event]) == 0 {
			ops = append(ops, map[string]any{"op": "remove", "path": "/hooks/" + event})
		}
	}
	otherEvents := len(hooksObject) - len(events)
	if remainingEvents == 0 && otherEvents == 0 {
		ops = append(ops, map[string]any{"op": "remove", "path": "/hooks"})
	}
	value, err := hujson.Parse(bytes.Clone(data))
	if err != nil {
		return nil, false, err
	}
	patch, _ := json.Marshal(ops)
	if err := value.Patch(patch); err != nil {
		return nil, false, err
	}
	return value.Pack(), true, nil
}

type hookWrite struct {
	root           *os.Root
	rootPath, path string
	before, after  []byte
	exists         bool
	action, client string
	mode           fs.FileMode
	plugin         bool
}

func hookPlanDigest(plans []hookWrite) string {
	h := sha256.New()
	for _, plan := range plans {
		fmt.Fprintf(h, "%s\x00%s\x00%s\x00%t\x00%o\x00%x\x00%x\n", plan.rootPath, plan.path, plan.action, plan.exists, plan.mode, sha256.Sum256(plan.before), sha256.Sum256(plan.after))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// ConfigureHooks preflights and applies Dyad hook manifests for the
// selected Claude Code/Codex clients. It is opt-in by construction: only
// explicitly selected clients are touched, and the command in every
// manifest is the binary resolved by the caller.
func (s *Service) ConfigureHooks(ctx context.Context, start, scope string, ids []string, binary string, dryRun bool, expectedPlan string) (HookResult, error) {
	parsed, err := parseMCPScope(scope)
	if err != nil {
		return HookResult{}, err
	}
	command := hookCommandFor(binary)
	result0, err := s.workspace.Init(ctx, start, true)
	if err != nil {
		return HookResult{}, err
	}
	workspaceRoot := result0.Root
	selected := make(map[string]bool, len(ids))
	for _, id := range ids {
		selected[id] = true
	}
	result := HookResult{Scope: string(parsed), DryRun: dryRun, Actions: []HookAction{}, Notes: []string{
		"Hooks run the dyad binary with your agent's environment; approve them in the harness trust prompt before relying on them.",
	}}
	var plans []hookWrite
	var roots []*os.Root
	defer func() {
		for _, root := range roots {
			_ = root.Close()
		}
	}()
	known := map[string]bool{}
	for _, spec := range hookCatalog {
		known[spec.id] = true
		if !selected[spec.id] {
			continue
		}
		location, err := spec.paths(s, parsed, workspaceRoot)
		if err != nil {
			return HookResult{}, fmt.Errorf("resolve %s hooks: %w", spec.name, err)
		}
		location, err = anchorMCPLocation(location)
		if err != nil {
			return HookResult{}, fmt.Errorf("resolve %s hooks root: %w", spec.name, err)
		}
		safeRoot, err := os.OpenRoot(location.root)
		if err != nil {
			return HookResult{}, fmt.Errorf("open %s hooks root: %w", spec.name, err)
		}
		roots = append(roots, safeRoot)
		path := location.paths[0]
		if err := rejectMCPPath(safeRoot, path); err != nil {
			return HookResult{}, fmt.Errorf("%s: %w", spec.name, err)
		}
		plan := hookWrite{root: safeRoot, rootPath: location.root, path: path, client: spec.id, action: "create", plugin: spec.plugin}
		data, err := safeRoot.ReadFile(path)
		if err == nil {
			info, err := safeRoot.Lstat(path)
			if err != nil {
				return HookResult{}, err
			}
			plan.before, plan.exists, plan.mode = data, true, info.Mode().Perm()
			plan.action = "update"
		} else if errors.Is(err, fs.ErrNotExist) {
			plan.mode = 0o600
		} else {
			return HookResult{}, err
		}
		if spec.plugin {
			desired := opencodePluginSource(binary)
			if plan.exists && !bytes.Equal(plan.before, desired) && !isDyadPluginSource(plan.before) {
				return HookResult{}, fmt.Errorf("%s: %s exists and is not a Dyad-generated plugin; review it before setup", spec.name, filepath.Join(location.root, path))
			}
			plan.after = desired
			if plan.exists && bytes.Equal(plan.before, desired) {
				plan.action = "unchanged"
			}
		} else {
			after, changed, err := mergeDyadHooks(plan.before, command)
			if err != nil {
				return HookResult{}, fmt.Errorf("%s: %w", spec.name, err)
			}
			plan.after = after
			if !changed {
				plan.action = "unchanged"
			}
		}
		result.Actions = append(result.Actions, HookAction{Client: spec.id, Path: filepath.Join(location.root, path), Action: plan.action})
		plans = append(plans, plan)
	}
	for id := range selected {
		if !known[id] {
			return HookResult{}, fmt.Errorf("unknown hooks client %q (supported: claude, codex, opencode)", id)
		}
	}
	result.PlanDigest = hookPlanDigest(plans)
	if expectedPlan != "" && expectedPlan != result.PlanDigest {
		return HookResult{}, fmt.Errorf("hooks setup plan changed after preview; review a new preview before applying")
	}
	if dryRun {
		return result, nil
	}
	var applied []string
	for _, plan := range plans {
		if plan.action == "unchanged" {
			continue
		}
		if err := safeWriteHooks(plan); err != nil {
			if len(applied) == 0 {
				return HookResult{}, fmt.Errorf("hooks setup stopped before changing %s: %w", filepath.Join(plan.rootPath, plan.path), err)
			}
			return HookResult{}, fmt.Errorf("hooks setup partially applied to %s; stopped at %s: %w", strings.Join(applied, ", "), filepath.Join(plan.rootPath, plan.path), err)
		}
		applied = append(applied, filepath.Join(plan.rootPath, plan.path))
	}
	return result, nil
}

func ensureHooksUnchanged(plan hookWrite) error {
	if err := rejectMCPPath(plan.root, plan.path); err != nil {
		return err
	}
	current, err := plan.root.ReadFile(plan.path)
	exists := err == nil
	if errors.Is(err, fs.ErrNotExist) {
		current, err = nil, nil
	}
	if err != nil {
		return fmt.Errorf("re-read hook manifest before apply: %w", err)
	}
	if exists != plan.exists || !bytes.Equal(current, plan.before) {
		return fmt.Errorf("%s changed after hooks preview; review the new contents before applying", filepath.Join(plan.rootPath, plan.path))
	}
	if exists {
		info, err := plan.root.Lstat(plan.path)
		if err != nil {
			return err
		}
		if info.Mode().Perm() != plan.mode {
			return fmt.Errorf("%s permissions changed after hooks preview; review before applying", filepath.Join(plan.rootPath, plan.path))
		}
	}
	return nil
}

func safeWriteHooks(plan hookWrite) error {
	if err := ensureHooksUnchanged(plan); err != nil {
		return err
	}
	parent := filepath.Dir(plan.path)
	if parent != "." {
		if err := plan.root.MkdirAll(parent, 0o755); err != nil {
			return fmt.Errorf("create hooks directory: %w", err)
		}
	}
	if err := rejectMCPPath(plan.root, plan.path); err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	temp := filepath.Join(parent, ".dyad-hooks-"+id.String())
	mode := plan.mode
	if !plan.exists {
		mode = 0o600
	}
	file, err := plan.root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	defer plan.root.Remove(temp)
	if _, err := file.Write(plan.after); err != nil {
		_ = file.Close()
		return fmt.Errorf("write temporary hook manifest: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("sync temporary hook manifest: %w", err)
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := plan.root.Chmod(temp, mode); err != nil {
		return err
	}
	if err := ensureHooksUnchanged(plan); err != nil {
		return err
	}
	if plan.exists {
		return plan.root.Rename(temp, plan.path)
	}
	if err := plan.root.Link(temp, plan.path); err != nil {
		return fmt.Errorf("create hook manifest without replacing a concurrent file: %w", err)
	}
	// Verify the manifest applies cleanly after writing.
	data, err := plan.root.ReadFile(plan.path)
	if err != nil {
		return err
	}
	if plan.plugin {
		if !isDyadPluginSource(data) {
			return fmt.Errorf("written hook plugin failed verification")
		}
		return nil
	}
	if _, _, err := mergeDyadHooks(data, hookCommandFor("dyad")); err != nil {
		return err
	}
	return nil
}

// HookStatus reports on-disk wiring truth for every supported hook client
// in scope, without requiring a live agent session.
func (s *Service) HookStatus(ctx context.Context, start, scope, binary string) ([]HookStatus, error) {
	parsed, err := parseMCPScope(scope)
	if err != nil {
		return nil, err
	}
	result0, err := s.workspace.Init(ctx, start, true)
	if err != nil {
		return nil, err
	}
	desiredCommand := hookCommandFor(binary)
	binaryPath := strings.Trim(strings.TrimSpace(binary), "'\"")
	if binaryPath == "" {
		binaryPath = "dyad"
	}
	var statuses []HookStatus
	for _, spec := range hookCatalog {
		location, err := spec.paths(s, parsed, result0.Root)
		if err != nil {
			return nil, fmt.Errorf("resolve %s hooks: %w", spec.name, err)
		}
		location, err = anchorMCPLocation(location)
		if err != nil {
			return nil, err
		}
		status := HookStatus{Client: spec.id, Path: filepath.Join(location.root, location.paths[0]), State: "missing"}
		safeRoot, err := os.OpenRoot(location.root)
		if err != nil {
			statuses = append(statuses, status)
			continue
		}
		data, err := safeRoot.ReadFile(location.paths[0])
		_ = safeRoot.Close()
		if err != nil {
			statuses = append(statuses, status)
			continue
		}
		if spec.plugin {
			status.Command = hookCommandFor(binary)
			switch {
			case !isDyadPluginSource(data):
				status.State = "drifted"
			case bytes.Equal(data, opencodePluginSource(binary)):
				status.State = "installed"
				if filepath.IsAbs(binaryPath) {
					if _, err := os.Stat(binaryPath); err != nil {
						status.State = "binary-missing"
					}
				}
			default:
				status.State = "drifted"
			}
			statuses = append(statuses, status)
			continue
		}
		root, err := decodeMCPJSONObject(data)
		if err != nil {
			status.State = "drifted"
			statuses = append(statuses, status)
			continue
		}
		indexes, err := dyadHookGroupIndexes(root)
		if err != nil {
			status.State = "drifted"
			statuses = append(statuses, status)
			continue
		}
		hooksObject, _ := root["hooks"].(map[string]any)
		foundCommand := ""
		exact := true
		for _, event := range []string{"PostToolUse", "Stop"} {
			idx := indexes[event]
			if len(idx) == 0 {
				exact = false
				continue
			}
			group := hooksObject[event].([]any)[idx[0]]
			cmd := hookGroupCommand(group)
			if foundCommand == "" {
				foundCommand = cmd
			}
			if cmd != desiredCommand {
				exact = false
			}
		}
		status.Command = foundCommand
		switch {
		case len(indexes) == 0:
			status.State = "missing"
		case exact && len(indexes) == 2:
			status.State = "installed"
			if filepath.IsAbs(binaryPath) {
				if _, err := os.Stat(binaryPath); err != nil {
					status.State = "binary-missing"
				}
			}
		default:
			status.State = "drifted"
		}
		statuses = append(statuses, status)
	}
	return statuses, nil
}

// planHooksTeardown plans removal of Dyad-owned hook groups from Claude
// Code/Codex manifests, preserving foreign entries and settings. A file
// left with no settings at all is removed outright.
func (s *Service) planHooksTeardown(repo string, scope MCPScope) ([]teardownFile, []Action, []string, []string, error) {
	var files []teardownFile
	var actions []Action
	var conflicts []string
	var notes []string
	for _, spec := range hookCatalog {
		location, err := spec.paths(s, scope, repo)
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("resolve %s hooks configuration: %w", spec.name, err)
		}
		location, err = anchorMCPLocation(location)
		if err != nil {
			return nil, nil, nil, nil, fmt.Errorf("anchor %s hooks configuration: %w", spec.name, err)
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
		rel := location.paths[0]
		if err := rejectMCPPath(root, rel); err != nil {
			conflicts = append(conflicts, fmt.Sprintf("%s %s: %v", spec.name, filepath.Join(location.root, rel), err))
			actions = append(actions, Action{Path: filepath.Join(location.root, rel), Action: "conflict: unsafe hooks configuration path"})
			_ = root.Close()
			continue
		}
		before, err := root.ReadFile(rel)
		if errors.Is(err, fs.ErrNotExist) {
			_ = root.Close()
			continue
		}
		if err != nil {
			_ = root.Close()
			return nil, nil, nil, nil, err
		}
		if spec.plugin {
			if !isDyadPluginSource(before) {
				conflicts = append(conflicts, fmt.Sprintf("%s %s is not a Dyad-generated plugin; preserved", spec.name, filepath.Join(location.root, rel)))
				actions = append(actions, Action{Path: filepath.Join(location.root, rel), Action: "conflict: plugin differs from Dyad setup"})
				_ = root.Close()
				continue
			}
			info, err := root.Lstat(rel)
			if err != nil {
				_ = root.Close()
				return nil, nil, nil, nil, err
			}
			files = append(files, teardownFile{
				rootPath: location.root, rootRel: rel, path: filepath.Join(location.root, rel),
				rootInfo: rootInfo, objectInfo: info, before: before, remove: true,
				mode: info.Mode().Perm(), description: "remove Dyad OpenCode plugin",
			})
			_ = root.Close()
			continue
		}
		after, changed, err := removeDyadHooks(before)
		if err != nil {
			conflicts = append(conflicts, fmt.Sprintf("%s %s cannot be parsed safely: %v", spec.name, filepath.Join(location.root, rel), err))
			actions = append(actions, Action{Path: filepath.Join(location.root, rel), Action: "conflict: hooks configuration cannot be inspected"})
			_ = root.Close()
			continue
		}
		if !changed {
			_ = root.Close()
			continue
		}
		info, err := root.Lstat(rel)
		if err != nil {
			_ = root.Close()
			return nil, nil, nil, nil, err
		}
		file := teardownFile{
			rootPath: location.root, rootRel: rel, path: filepath.Join(location.root, rel),
			rootInfo: rootInfo, objectInfo: info, before: before, after: after,
			mode: info.Mode().Perm(), description: "remove Dyad hook entries; preserve other hooks and settings",
		}
		if decoded, err := decodeMCPJSONObject(after); err == nil && len(decoded) == 0 {
			file.remove = true
			file.after = nil
		}
		files = append(files, file)
		_ = root.Close()
	}
	if len(files) == 0 && len(conflicts) == 0 {
		notes = append(notes, fmt.Sprintf("no recognizable %s-scope dyad hook registrations were found", scope))
	}
	return files, actions, conflicts, notes, nil
}
