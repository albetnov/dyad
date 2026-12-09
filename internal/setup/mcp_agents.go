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
	"runtime"
	"strings"

	"github.com/albetnov/dyad/internal/workspace"
	"github.com/google/uuid"
	"github.com/pelletier/go-toml/v2"
	"github.com/tailscale/hujson"
)

// MCPScope selects project-local or user-wide MCP configuration.
type MCPScope string

const (
	MCPProject MCPScope = "project"
	MCPUser    MCPScope = "user"
)

// MCPClient describes an MCP client supported by setup.
type MCPClient struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Supported bool   `json:"supported"`
	Detected  bool   `json:"detected"`
}

// MCPAction describes a planned MCP configuration change.
type MCPAction struct {
	Client string `json:"client"`
	Path   string `json:"path"`
	Action string `json:"action"`
}

// MCPResult is a write-free preview or result of configuring MCP clients.
type MCPResult struct {
	Scope      string      `json:"scope"`
	DryRun     bool        `json:"dry_run"`
	PlanDigest string      `json:"plan_digest"`
	Actions    []MCPAction `json:"actions"`
	Notes      []string    `json:"notes"`
}

const mcpServerKey = "dyad_workspace"

type mcpLocation struct {
	root  string
	paths []string
}

type mcpAgent struct {
	id, name, binary, container string
	user, project               bool
	entry                       func(string) map[string]any
	paths                       func(*Service, MCPScope, string) (mcpLocation, error)
	toml                        bool
	cli                         bool
	schema                      string
}

var mcpCatalog = []mcpAgent{
	{id: "omp", name: "OMP", binary: "omp", container: "mcpServers", user: true, project: true, entry: stdioMCPEntry, paths: ompMCPPaths, schema: "https://raw.githubusercontent.com/can1357/oh-my-pi/main/packages/coding-agent/src/config/mcp-schema.json"},
	{id: "opencode", name: "OpenCode", binary: "opencode", container: "mcp/servers", user: true, project: true, entry: openCodeMCPEntry, paths: opencodeMCPPaths, cli: true},
	{id: "claude", name: "Claude Code", binary: "claude", container: "mcpServers", user: true, project: true, entry: stdioMCPEntry, paths: claudeMCPPaths, cli: true},
	{id: "codex", name: "Codex", binary: "codex", container: "mcp_servers", user: true, project: true, entry: plainMCPEntry, paths: codexMCPPaths, toml: true},
	{id: "pi", name: "Pi", binary: "pi", container: "mcpServers", user: true, project: true, entry: plainMCPEntry, paths: piMCPPaths},
	{id: "agy", name: "Antigravity (agy)", binary: "agy", container: "mcpServers", user: true, entry: plainMCPEntry, paths: fixedMCPPath(".gemini", "config", "mcp_config.json")},
	{id: "cursor", name: "Cursor", binary: "cursor", container: "mcpServers", user: true, project: true, entry: stdioMCPEntry, paths: fixedMCPPath(".cursor", "mcp.json")},
	{id: "copilot", name: "GitHub Copilot CLI", binary: "copilot", container: "mcpServers", user: true, project: true, entry: localMCPEntry, paths: copilotMCPPaths, cli: true},
	{id: "zed", name: "Zed", binary: "zed", container: "context_servers", user: true, entry: plainMCPEntry, paths: zedMCPPaths},
}

func stdioMCPEntry(command string) map[string]any {
	return map[string]any{"type": "stdio", "command": command, "args": []string{"mcp"}}
}
func plainMCPEntry(command string) map[string]any {
	return map[string]any{"command": command, "args": []string{"mcp"}}
}
func localMCPEntry(command string) map[string]any {
	return map[string]any{"type": "local", "command": command, "args": []string{"mcp"}}
}
func openCodeMCPEntry(command string) map[string]any {
	return map[string]any{"type": "local", "command": []string{command, "mcp"}}
}

func mcpCLICommand(client string, scope MCPScope, server string) (string, []string) {
	switch client {
	case "opencode":
		args := []string{"mcp", "add"}
		if scope == MCPUser {
			args = append(args, "--global")
		}
		args = append(args, mcpServerKey, "--", server, "mcp")
		return "opencode", args
	case "claude":
		return "claude", []string{"mcp", "add", "--scope", string(scope), "--transport", "stdio", mcpServerKey, "--", server, "mcp"}
	case "copilot":
		return "copilot", []string{"mcp", "add", mcpServerKey, "--", server, "mcp"}
	default:
		return "", nil
	}
}

// MCPClients returns the full supported catalog and marks scope limitations explicitly.
func (s *Service) MCPClients(scope string) ([]MCPClient, error) {
	parsed, err := parseMCPScope(scope)
	if err != nil {
		return nil, err
	}
	clients := make([]MCPClient, 0, len(mcpCatalog))
	for _, spec := range mcpCatalog {
		path, err := s.mcpLookPath(spec.binary)
		clients = append(clients, MCPClient{ID: spec.id, Name: spec.name, Supported: spec.supports(parsed), Detected: err == nil && path != ""})
	}
	return clients, nil
}

// DefaultMCPSelection returns detected clients supported by the selected scope.
func (s *Service) DefaultMCPSelection(scope string) ([]string, error) {
	clients, err := s.MCPClients(scope)
	if err != nil {
		return nil, err
	}
	var selected []string
	for _, client := range clients {
		if client.Supported && client.Detected {
			selected = append(selected, client.ID)
		}
	}
	return selected, nil
}

// ClassicMCPSelection finds existing Classic registrations, including clients
// whose executables are not currently on PATH.
func (s *Service) ClassicMCPSelection(start, scope string) ([]string, error) {
	parsed, err := parseMCPScope(scope)
	if err != nil {
		return nil, err
	}
	var selected []string
	for _, spec := range mcpCatalog {
		if !spec.supports(parsed) {
			continue
		}
		location, err := spec.paths(s, parsed, start)
		if err != nil {
			return nil, err
		}
		location, err = anchorMCPLocation(location)
		if err != nil {
			return nil, err
		}
		root, err := os.OpenRoot(location.root)
		if err != nil {
			return nil, err
		}
		for _, path := range location.paths {
			if err := rejectMCPPath(root, path); err != nil {
				_ = root.Close()
				return nil, err
			}
			data, err := root.ReadFile(path)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				_ = root.Close()
				return nil, err
			}
			present, err := hasClassicMCPEntry(spec, data)
			if err != nil {
				_ = root.Close()
				return nil, fmt.Errorf("inspect %s: %w", path, err)
			}
			if present {
				selected = append(selected, spec.id)
				break
			}
		}
		if err := root.Close(); err != nil {
			return nil, err
		}
	}
	return selected, nil
}

// ConfigureMCP preflights every selected destination before writing any file.
// A matching dyad_workspace entry is an idempotent no-op; a different entry conflicts.
func (s *Service) ConfigureMCP(ctx context.Context, start, scope string, ids []string, command string, dryRun bool, expectedPlan string) (MCPResult, error) {
	return s.configureMCP(ctx, start, scope, ids, command, dryRun, expectedPlan, false)
}

// MigrateMCP plans or applies project MCP changes alongside a Classic migration.
func (s *Service) MigrateMCP(ctx context.Context, start, scope string, ids []string, command string, dryRun bool, expectedPlan string) (MCPResult, error) {
	return s.configureMCP(ctx, start, scope, ids, command, dryRun, expectedPlan, true)
}

func (s *Service) configureMCP(ctx context.Context, start, scope string, ids []string, command string, dryRun bool, expectedPlan string, migrating bool) (MCPResult, error) {
	parsed, err := parseMCPScope(scope)
	if err != nil {
		return MCPResult{}, err
	}
	if command == "" {
		command = "dyad"
	}
	var workspaceRoot string
	if migrating {
		workspaceRoot, err = s.git.TopLevel(ctx, start)
	} else {
		var result workspace.InitResult
		result, err = s.workspace.Init(ctx, start, true)
		workspaceRoot = result.Root
	}
	if err != nil {
		return MCPResult{}, err
	}
	selected := make(map[string]bool, len(ids))
	for _, id := range ids {
		selected[id] = true
	}
	result := MCPResult{Scope: string(parsed), DryRun: dryRun, Actions: []MCPAction{}, Notes: []string{}}
	if parsed == MCPProject {
		for _, spec := range mcpCatalog {
			if !spec.supports(parsed) {
				result.Notes = append(result.Notes, fmt.Sprintf("%s: project scope unsupported by the Classic-compatible setup catalog", spec.name))
			}
		}
	}
	var plans []mcpWrite
	var roots []*os.Root
	defer func() {
		for _, root := range roots {
			_ = root.Close()
		}
	}()
	for _, spec := range mcpCatalog {
		if !selected[spec.id] {
			continue
		}
		if !spec.supports(parsed) {
			continue
		}
		location, err := spec.paths(s, parsed, workspaceRoot)
		if err != nil {
			return result, fmt.Errorf("resolve %s configuration: %w", spec.name, err)
		}
		location, err = anchorMCPLocation(location)
		if err != nil {
			return result, fmt.Errorf("resolve %s configuration root: %w", spec.name, err)
		}
		safeRoot, err := os.OpenRoot(location.root)
		if err != nil {
			return result, fmt.Errorf("open %s configuration root: %w", spec.name, err)
		}
		roots = append(roots, safeRoot)
		if migrating {
			location, err = prioritizeClassicMCP(safeRoot, location, spec)
			if err != nil {
				return result, fmt.Errorf("%s: %w", spec.name, err)
			}
		}
		plan, err := planMCPFile(safeRoot, location, spec, command)
		if err != nil {
			return result, fmt.Errorf("%s: %w", spec.name, err)
		}
		if migrating {
			plan, err = migrateMCPFile(plan)
			if err != nil {
				return result, fmt.Errorf("%s: %w", spec.name, err)
			}
		}
		if usesMCPCLI(spec, parsed) && plan.action != "unchanged" {
			plan.scope = parsed
			plan.client = spec.id
			plan.cliName, plan.cliArgs = mcpCLICommand(spec.id, parsed, command)
			if _, err := s.mcpLookPath(plan.cliName); err != nil {
				if !dryRun {
					return result, fmt.Errorf("%s requires %q on PATH to configure the managed MCP entry; install it or skip this client", spec.name, plan.cliName)
				}
				plan.previewAction = "unavailable"
				result.Notes = append(result.Notes, fmt.Sprintf("%s preview unavailable: install %s to register and verify %s", spec.name, plan.cliName, mcpServerKey))
			} else {
				plan.previewAction = "verify_on_apply"
				if dryRun {
					result.Notes = append(result.Notes, fmt.Sprintf("%s will be registered through its CLI and read back during apply", spec.name))
				}
			}
		}
		result.Actions = append(result.Actions, MCPAction{Client: spec.id, Path: filepath.Join(location.root, plan.path), Action: plan.displayAction(dryRun)})
		plans = append(plans, plan)
	}
	for id := range selected {
		found := false
		for _, spec := range mcpCatalog {
			if spec.id == id {
				found = true
				break
			}
		}
		if !found {
			return result, fmt.Errorf("unknown MCP client %q", id)
		}
	}
	result.PlanDigest = mcpPlanDigest(plans)
	if expectedPlan != "" && expectedPlan != result.PlanDigest {
		return result, fmt.Errorf("MCP setup plan changed after preview; review a new preview before applying")
	}
	if dryRun {
		return result, nil
	}
	applied := make([]string, 0, len(plans))
	for _, plan := range plans {
		if plan.action == "unchanged" {
			continue
		}
		if err := ensureMCPUnchanged(plan); err != nil {
			return result, partialMCPError(plan, applied, err)
		}
		if plan.cliName != "" {
			_, err := runMCPCLIStaged(ctx, s, plan)
			if err != nil {
				return result, partialMCPError(plan, applied, err)
			}
		}
		if err := safeWriteMCP(plan); err != nil {
			return result, partialMCPError(plan, applied, err)
		}
		if err := verifyMCPApplied(plan); err != nil {
			return result, partialMCPError(plan, append(applied, filepath.Join(plan.rootPath, plan.path)), err)
		}
		applied = append(applied, filepath.Join(plan.rootPath, plan.path))
		if plan.cliName != "" {
			for i := range result.Actions {
				if result.Actions[i].Client == plan.client {
					result.Actions[i].Action = "verified"
				}
			}
		}
	}
	return result, nil
}

func verifyMCPApplied(plan mcpWrite) error {
	if err := rejectMCPPath(plan.root, plan.path); err != nil {
		return err
	}
	data, err := plan.root.ReadFile(plan.path)
	if err != nil {
		return fmt.Errorf("read back MCP config after write: %w", err)
	}
	present, entry, err := existingMCPEntry(plan.spec, data)
	if err != nil {
		return fmt.Errorf("verify MCP config after write: %w", err)
	}
	if !present || !equalMCP(entry, plan.spec.entry(plan.command)) {
		return fmt.Errorf("MCP server %s was not present after writing %s", mcpServerKey, filepath.Join(plan.rootPath, plan.path))
	}
	return nil
}

// anchorMCPLocation allows dry runs to inspect configuration roots that do not
// exist yet while keeping every target relative to an existing os.Root.
func anchorMCPLocation(location mcpLocation) (mcpLocation, error) {
	original := location.root
	root := original
	for {
		if info, err := os.Stat(root); err == nil && info.IsDir() {
			break
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return location, err
		}
		parent := filepath.Dir(root)
		if parent == root {
			return location, fmt.Errorf("no existing directory ancestor for %s", original)
		}
		root = parent
	}
	prefix, err := filepath.Rel(root, original)
	if err != nil {
		return location, err
	}
	if prefix != "." {
		for i, path := range location.paths {
			location.paths[i] = filepath.Join(prefix, path)
		}
	}
	location.root = root
	return location, nil
}

type mcpWrite struct {
	root            *os.Root
	rootPath, path  string
	before, after   []byte
	exists          bool
	mode            fs.FileMode
	action          string
	client, cliName string
	cliArgs         []string
	scope           MCPScope
	previewAction   string
	spec            mcpAgent
	command         string
}

func (p mcpWrite) displayAction(dryRun bool) string {
	if dryRun && p.previewAction != "" {
		return p.previewAction
	}
	return p.action
}

func partialMCPError(plan mcpWrite, applied []string, err error) error {
	path := filepath.Join(plan.rootPath, plan.path)
	if len(applied) == 0 {
		return fmt.Errorf("MCP setup stopped before changing %s: %w", path, err)
	}
	return fmt.Errorf("MCP setup partially applied to %s; stopped at %s: %w", strings.Join(applied, ", "), path, err)
}

func (a mcpAgent) supports(scope MCPScope) bool {
	return (scope == MCPUser && a.user) || (scope == MCPProject && a.project)
}

func usesMCPCLI(spec mcpAgent, scope MCPScope) bool {
	return spec.cli && (spec.id != "copilot" || scope == MCPUser)
}

func planMCPFile(root *os.Root, location mcpLocation, spec mcpAgent, command string) (mcpWrite, error) {
	plan := mcpWrite{root: root, rootPath: location.root, spec: spec, command: command, action: "create"}
	for _, candidate := range location.paths {
		if err := rejectMCPPath(root, candidate); err != nil {
			return plan, err
		}
		data, err := root.ReadFile(candidate)
		exists := err == nil
		if errors.Is(err, fs.ErrNotExist) {
			data, err = nil, nil
		}
		if err != nil {
			return plan, err
		}
		if exists {
			info, err := root.Lstat(candidate)
			if err != nil {
				return plan, err
			}
			if plan.path == "" {
				plan.path, plan.before, plan.exists, plan.mode = candidate, data, true, info.Mode().Perm()
			}
			present, entry, err := existingMCPEntry(spec, data)
			if err != nil {
				return plan, fmt.Errorf("parse %s: %w", candidate, err)
			}
			if present {
				if !equalMCP(entry, spec.entry(command)) {
					return plan, fmt.Errorf("existing %s server entry differs; review it before setup", mcpServerKey)
				}
				plan.path, plan.before, plan.after, plan.exists, plan.mode, plan.action = candidate, data, bytes.Clone(data), true, info.Mode().Perm(), "unchanged"
				return plan, nil
			}
		}
	}
	if plan.path == "" {
		if len(location.paths) == 0 {
			return plan, errors.New("no MCP configuration target")
		}
		plan.path = location.paths[0]
		plan.action = "create"
	} else if plan.exists {
		plan.action = "add"
	}
	if err := rejectMCPPath(root, plan.path); err != nil {
		return plan, err
	}
	var err error
	if spec.toml {
		plan.after, err = mergeMCPToml(plan.before, spec.container, command)
	} else {
		plan.after, err = mergeMCPJSON(plan.before, spec.container, spec.entry(command), spec.schema)
	}
	if err != nil {
		return plan, err
	}
	return plan, nil
}

func rejectMCPPath(root *os.Root, path string) error {
	clean := filepath.Clean(path)
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("MCP target %q escapes its configuration root", path)
	}
	parts := strings.Split(clean, string(filepath.Separator))
	for i := range parts {
		part := filepath.Join(parts[:i+1]...)
		info, err := root.Lstat(part)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("inspect MCP target %s: %w", part, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("MCP target %s is a symlink; refusing to follow it", part)
		}
		if i < len(parts)-1 && !info.IsDir() {
			return fmt.Errorf("MCP target parent %s is not a directory", part)
		}
		if i == len(parts)-1 && !info.Mode().IsRegular() {
			return fmt.Errorf("MCP target %s is not a regular file", part)
		}
	}
	return nil
}

func ensureMCPUnchanged(plan mcpWrite) error {
	if err := rejectMCPPath(plan.root, plan.path); err != nil {
		return err
	}
	current, err := plan.root.ReadFile(plan.path)
	exists := err == nil
	if errors.Is(err, fs.ErrNotExist) {
		current, err = nil, nil
	}
	if err != nil {
		return fmt.Errorf("re-read MCP config before apply: %w", err)
	}
	if exists != plan.exists || !bytes.Equal(current, plan.before) {
		return fmt.Errorf("%s changed after MCP preview; review the new contents before applying", filepath.Join(plan.rootPath, plan.path))
	}
	if exists {
		info, err := plan.root.Lstat(plan.path)
		if err != nil {
			return err
		}
		if info.Mode().Perm() != plan.mode {
			return fmt.Errorf("%s permissions changed after MCP preview; review before applying", filepath.Join(plan.rootPath, plan.path))
		}
	}
	return nil
}

func safeWriteMCP(plan mcpWrite) error {
	return safeWriteMCPWithCommit(plan, commitMCPFile)
}

func safeWriteMCPWithCommit(plan mcpWrite, commit func(*os.Root, string, string, bool) error) error {
	if err := ensureMCPUnchanged(plan); err != nil {
		return err
	}
	parent := filepath.Dir(plan.path)
	if parent != "." {
		if err := plan.root.MkdirAll(parent, 0o755); err != nil {
			return fmt.Errorf("create MCP config directory: %w", err)
		}
	}
	if err := rejectMCPPath(plan.root, plan.path); err != nil {
		return err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	temp := filepath.Join(parent, ".dyad-mcp-"+id.String())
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
		return fmt.Errorf("write temporary MCP config: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("sync temporary MCP config: %w", err)
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := plan.root.Chmod(temp, mode); err != nil {
		return err
	}
	if err := ensureMCPUnchanged(plan); err != nil {
		return err
	}
	return commit(plan.root, temp, plan.path, plan.exists)
}

func commitMCPFile(root *os.Root, temp, path string, exists bool) error {
	if exists {
		return root.Rename(temp, path)
	}
	if err := root.Link(temp, path); err != nil {
		return fmt.Errorf("create MCP config without replacing a concurrent file: %w", err)
	}
	return nil
}

func runMCPCLIStaged(ctx context.Context, service *Service, plan mcpWrite) ([]byte, error) {
	stage, err := os.MkdirTemp("", "dyad-mcp-preview-")
	if err != nil {
		return nil, fmt.Errorf("create isolated client config directory: %w", err)
	}
	defer os.RemoveAll(stage)
	target := filepath.Join(stage, plan.path)
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return nil, err
	}
	if plan.exists {
		if err := os.WriteFile(target, plan.before, plan.mode); err != nil {
			return nil, fmt.Errorf("stage existing client config: %w", err)
		}
	}
	env := map[string]string{
		"HOME":            stage,
		"XDG_CONFIG_HOME": filepath.Join(stage, "xdg-config"),
		"XDG_STATE_HOME":  filepath.Join(stage, "xdg-state"),
		"XDG_DATA_HOME":   filepath.Join(stage, "xdg-data"),
	}
	if plan.scope == MCPUser {
		if plan.client == "opencode" {
			env["XDG_CONFIG_HOME"] = stage
		}
		if plan.client == "claude" {
			env["HOME"] = stage
		}
		if plan.client == "copilot" {
			env["COPILOT_HOME"] = stage
			if strings.HasPrefix(plan.path, filepath.Join(".copilot", "")) {
				env["COPILOT_HOME"] = filepath.Join(stage, ".copilot")
			}
		}
	}
	output, err := service.mcpRunFn(ctx, stage, plan.cliName, plan.cliArgs, env)
	if err != nil {
		return nil, fmt.Errorf("%s registration command failed: %w: %s", plan.cliName, err, strings.TrimSpace(string(output)))
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return nil, fmt.Errorf("%s returned success but did not create expected config %s: %w", plan.cliName, plan.path, err)
	}
	present, actual, err := existingMCPEntry(plan.spec, data)
	if err != nil {
		return nil, fmt.Errorf("read back %s config: %w", plan.cliName, err)
	}
	if !present || !equalMCP(actual, plan.spec.entry(plan.command)) {
		return nil, fmt.Errorf("%s returned success but %s was not verified in %s", plan.cliName, mcpServerKey, plan.path)
	}
	if plan.exists {
		before, err := decodeMCPJSONObject(plan.before)
		if err != nil {
			return nil, err
		}
		after, err := decodeMCPJSONObject(data)
		if err != nil {
			return nil, err
		}
		pruneMCPJSONEntry(after, strings.Split(plan.spec.container, "/"), mcpServerKey)
		if !equalMCP(before, after) {
			return nil, fmt.Errorf("%s changed unrelated settings while registering %s; no project configuration was changed", plan.cliName, mcpServerKey)
		}
	}
	return data, nil
}

func pruneMCPJSONEntry(root map[string]any, containers []string, name string) {
	var prune func(map[string]any, int)
	prune = func(current map[string]any, depth int) {
		if depth == len(containers) {
			delete(current, name)
			return
		}
		part := containers[depth]
		child, ok := current[part].(map[string]any)
		if !ok {
			return
		}
		prune(child, depth+1)
		if len(child) == 0 {
			delete(current, part)
		}
	}
	prune(root, 0)
}

func existingMCPEntry(spec mcpAgent, data []byte) (bool, any, error) {
	if spec.toml {
		var root map[string]any
		if err := toml.Unmarshal(data, &root); err != nil {
			return false, nil, err
		}
		section, ok := root[spec.container].(map[string]any)
		if !ok {
			return false, nil, nil
		}
		entry, ok := section[mcpServerKey]
		return ok, entry, nil
	}
	root, err := decodeMCPJSONObject(data)
	if err != nil {
		return false, nil, err
	}
	entry, ok, err := lookupMCPJSONEntry(root, spec.container)
	if err != nil {
		return false, nil, err
	}
	return ok, entry, nil
}

func mergeMCPJSON(data []byte, container string, entry map[string]any, schema string) ([]byte, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		document := nestedMCPDocument(strings.Split(container, "/"), mcpServerKey, entry)
		if schema != "" {
			document["$schema"] = schema
		}
		encoded, err := json.MarshalIndent(document, "", "  ")
		return append(encoded, '\n'), err
	}
	root, err := decodeMCPJSONObject(data)
	if err != nil {
		return nil, err
	}
	if existing, present, err := lookupMCPJSONEntry(root, container); err != nil {
		return nil, err
	} else if present {
		if equalMCP(existing, entry) {
			return bytes.Clone(data), nil
		}
		return nil, fmt.Errorf("existing %s server entry differs; review it before setup", mcpServerKey)
	}
	value, err := hujson.Parse(data)
	if err != nil {
		return nil, err
	}
	ops, err := jsonMCPAddOperations(root, strings.Split(container, "/"), mcpServerKey, entry)
	if err != nil {
		return nil, err
	}
	patch, _ := json.Marshal(ops)
	if err := value.Patch(patch); err != nil {
		return nil, err
	}
	return value.Pack(), nil
}

func lookupMCPJSONEntry(root map[string]any, container string) (any, bool, error) {
	var current any = root
	for _, part := range strings.Split(container, "/") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false, fmt.Errorf("%s is not an object; review it before setup", part)
		}
		value, exists := object[part]
		if !exists {
			return nil, false, nil
		}
		current = value
	}
	object, ok := current.(map[string]any)
	if !ok {
		return nil, false, fmt.Errorf("%s is not an object; review it before setup", container)
	}
	entry, exists := object[mcpServerKey]
	return entry, exists, nil
}

func jsonMCPAddOperations(root map[string]any, containers []string, name string, entry map[string]any) ([]map[string]any, error) {
	ops := make([]map[string]any, 0, len(containers)+1)
	var current any = root
	path := ""
	for _, part := range containers {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s is not an object; review it before setup", strings.TrimPrefix(path, "/"))
		}
		path += "/" + escapeJSONPointer(part)
		value, exists := object[part]
		if exists {
			if _, ok := value.(map[string]any); !ok {
				return nil, fmt.Errorf("%s is not an object; review it before setup", strings.TrimPrefix(path, "/"))
			}
			current = value
			continue
		}
		ops = append(ops, map[string]any{"op": "add", "path": path, "value": map[string]any{}})
		current = map[string]any{}
	}
	ops = append(ops, map[string]any{"op": "add", "path": path + "/" + escapeJSONPointer(name), "value": entry})
	return ops, nil
}

func nestedMCPDocument(containers []string, name string, entry map[string]any) map[string]any {
	var value any = map[string]any{name: entry}
	for i := len(containers) - 1; i >= 0; i-- {
		value = map[string]any{containers[i]: value}
	}
	return value.(map[string]any)
}

func escapeJSONPointer(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "~", "~0"), "/", "~1")
}

func decodeMCPJSONObject(data []byte) (map[string]any, error) {
	standard, err := hujson.Standardize(bytes.Clone(data))
	if err != nil {
		return nil, err
	}
	var root map[string]any
	if err := json.Unmarshal(standard, &root); err != nil {
		return nil, err
	}
	if root == nil {
		return nil, errors.New("configuration root must be an object")
	}
	return root, nil
}

func mergeMCPToml(data []byte, container, command string) ([]byte, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		data = nil
	} else {
		var root map[string]any
		if err := toml.Unmarshal(data, &root); err != nil {
			return nil, err
		}
		if section, ok := root[container].(map[string]any); ok {
			if existing, ok := section[mcpServerKey]; ok {
				expected := map[string]any{"command": command, "args": []string{"mcp"}}
				if equalMCP(existing, expected) {
					return bytes.Clone(data), nil
				}
				return nil, fmt.Errorf("existing %s server entry differs; review it before setup", mcpServerKey)
			}
		} else if _, exists := root[container]; exists {
			return nil, fmt.Errorf("%s is not a table; review it before setup", container)
		}
	}
	var encoded bytes.Buffer
	if err := toml.NewEncoder(&encoded).Encode(map[string]any{container: map[string]any{mcpServerKey: map[string]any{"command": command, "args": []string{"mcp"}}}}); err != nil {
		return nil, err
	}
	out := bytes.Clone(data)
	if len(bytes.TrimSpace(out)) > 0 {
		if !bytes.HasSuffix(out, []byte("\n")) {
			out = append(out, '\n')
		}
		out = append(out, '\n')
	}
	return append(out, encoded.Bytes()...), nil
}

func equalMCP(a, b any) bool {
	left, err := json.Marshal(a)
	if err != nil {
		return false
	}
	right, err := json.Marshal(b)
	return err == nil && bytes.Equal(left, right)
}

func mcpPlanDigest(plans []mcpWrite) string {
	h := sha256.New()
	for _, plan := range plans {
		fmt.Fprintf(h, "%s\x00%s\x00%s\x00%s\x00%s\x00%t\x00%o\x00%x\x00%x\n", plan.rootPath, plan.path, plan.action, plan.client, plan.previewAction, plan.exists, plan.mode, sha256.Sum256(plan.before), sha256.Sum256(plan.after))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func parseMCPScope(scope string) (MCPScope, error) {
	switch MCPScope(strings.TrimSpace(scope)) {
	case MCPProject:
		return MCPProject, nil
	case MCPUser:
		return MCPUser, nil
	default:
		return "", fmt.Errorf("MCP scope must be project or user")
	}
}

func (s *Service) mcpLookPath(binary string) (string, error) { return s.mcpLookPathFn(binary) }

func (s *Service) mcpHomePath(parts ...string) (string, error) {
	home, err := s.userHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(append([]string{home}, parts...)...), nil
}

func projectMCPPath(root string, path string) mcpLocation {
	return mcpLocation{root: root, paths: []string{path}}
}
func userMCPPath(root string, paths ...string) mcpLocation {
	return mcpLocation{root: root, paths: paths}
}

func ompMCPPaths(s *Service, scope MCPScope, root string) (mcpLocation, error) {
	if scope == MCPProject {
		return projectMCPPath(root, filepath.Join(".omp", "mcp.json")), nil
	}
	home, err := s.userHome()
	return userMCPPath(home, filepath.Join(".omp", "agent", "mcp.json")), err
}
func fixedMCPPath(parts ...string) func(*Service, MCPScope, string) (mcpLocation, error) {
	rel := filepath.Join(parts...)
	return func(s *Service, scope MCPScope, root string) (mcpLocation, error) {
		if scope == MCPProject {
			return projectMCPPath(root, rel), nil
		}
		home, err := s.userHome()
		return userMCPPath(home, rel), err
	}
}

func opencodeMCPPaths(s *Service, scope MCPScope, root string) (mcpLocation, error) {
	if scope == MCPProject {
		return mcpLocation{root: root, paths: []string{"opencode.json", "opencode.jsonc"}}, nil
	}
	config, err := configRoot(s, "XDG_CONFIG_HOME", ".config")
	return mcpLocation{root: config, paths: []string{filepath.Join("opencode", "opencode.json"), filepath.Join("opencode", "opencode.jsonc")}}, err
}

func claudeMCPPaths(s *Service, scope MCPScope, root string) (mcpLocation, error) {
	if scope == MCPProject {
		return projectMCPPath(root, ".mcp.json"), nil
	}
	home, err := s.userHome()
	return userMCPPath(home, ".claude.json"), err
}
func codexMCPPaths(s *Service, scope MCPScope, root string) (mcpLocation, error) {
	if scope == MCPProject {
		return projectMCPPath(root, filepath.Join(".codex", "config.toml")), nil
	}
	home, err := s.userHome()
	if err != nil {
		return mcpLocation{}, err
	}
	base := s.mcpEnv("CODEX_HOME")
	if base == "" {
		base = filepath.Join(home, ".codex")
	}
	return userMCPPath(base, "config.toml"), nil
}
func piMCPPaths(s *Service, scope MCPScope, root string) (mcpLocation, error) {
	if scope == MCPProject {
		return projectMCPPath(root, filepath.Join(".pi", "mcp.json")), nil
	}
	home, err := s.userHome()
	if err != nil {
		return mcpLocation{}, err
	}
	base := s.mcpEnv("PI_CODING_AGENT_DIR")
	if base == "" {
		base = filepath.Join(home, ".pi", "agent")
	}
	return userMCPPath(base, "mcp.json"), nil
}
func copilotMCPPaths(s *Service, scope MCPScope, root string) (mcpLocation, error) {
	if scope == MCPProject {
		return projectMCPPath(root, filepath.Join(".github", "mcp.json")), nil
	}
	if home := strings.TrimSpace(s.mcpEnv("COPILOT_HOME")); home != "" {
		return userMCPPath(home, "mcp-config.json"), nil
	}
	home, err := s.userHome()
	return userMCPPath(home, filepath.Join(".copilot", "mcp-config.json")), err
}
func zedMCPPaths(s *Service, _ MCPScope, _ string) (mcpLocation, error) {
	if runtime.GOOS == "windows" && s.mcpEnv("XDG_CONFIG_HOME") == "" && s.mcpEnv("APPDATA") != "" {
		return userMCPPath(s.mcpEnv("APPDATA"), filepath.Join("Zed", "settings.json")), nil
	}
	config, err := configRoot(s, "XDG_CONFIG_HOME", ".config")
	return userMCPPath(config, filepath.Join("zed", "settings.json")), err
}

func configRoot(s *Service, variable, fallback string) (string, error) {
	if value := strings.TrimSpace(s.mcpEnv(variable)); value != "" {
		return value, nil
	}
	home, err := s.userHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, fallback), nil
}
