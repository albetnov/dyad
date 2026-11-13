package setup

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
)

// dyadKey is the MCP server name every agent configuration uses.
const dyadKey = "dyad"

// ompSchemaURL is written into a newly created oh-my-pi MCP configuration.
const ompSchemaURL = "https://raw.githubusercontent.com/can1357/oh-my-pi/main/packages/coding-agent/src/config/mcp-schema.json"

// target is one scope-specific MCP configuration destination for an agent.
type target interface {
	// describe returns the display path or description.
	describe(s *Service) (string, error)
	present(ctx context.Context, s *Service) (bool, error)
	apply(ctx context.Context, s *Service) error
}

// jsonTarget merges a JSON or JSONC member into an agent configuration file.
type jsonTarget struct {
	path      func(s *Service) (string, error)
	container string
	entry     func(s *Service) map[string]any
	// schema is written only when the file is created from scratch.
	schema string
}

func (t jsonTarget) describe(s *Service) (string, error) {
	return t.path(s)
}

func (t jsonTarget) present(_ context.Context, s *Service) (bool, error) {
	path, err := t.path(s)
	if err != nil {
		return false, err
	}
	return jsonPresent(s, path, t.container)
}

func (t jsonTarget) apply(_ context.Context, s *Service) error {
	path, err := t.path(s)
	if err != nil {
		return err
	}
	return jsonMerge(s, path, t.container, t.entry(s), t.schema)
}

// tomlTarget appends a TOML table to an agent configuration file.
type tomlTarget struct {
	path      func(s *Service) (string, error)
	container string
	entry     func(s *Service) map[string]any
}

func (t tomlTarget) describe(s *Service) (string, error) {
	return t.path(s)
}

func (t tomlTarget) present(_ context.Context, s *Service) (bool, error) {
	path, err := t.path(s)
	if err != nil {
		return false, err
	}
	return tomlPresent(s, path, t.container)
}

func (t tomlTarget) apply(_ context.Context, s *Service) error {
	path, err := t.path(s)
	if err != nil {
		return err
	}
	return tomlMerge(s, path, t.container, t.entry(s))
}

// cliTarget registers the server through the agent's own CLI.
type cliTarget struct {
	label func(s *Service) (string, error)
	// dir is the working directory for the add command.
	dir   func(s *Service) string
	add   func(s *Service) []string
	probe func(ctx context.Context, s *Service) (bool, error)
}

func (t cliTarget) describe(s *Service) (string, error) {
	return t.label(s)
}

func (t cliTarget) present(ctx context.Context, s *Service) (bool, error) {
	return t.probe(ctx, s)
}

func (t cliTarget) apply(ctx context.Context, s *Service) error {
	argv := t.add(s)
	if len(argv) == 0 {
		return fmt.Errorf("configure %s", t.labelOrEmpty(s))
	}
	output, err := s.opts.Run(ctx, t.dir(s), argv[0], argv[1:]...)
	if err != nil {
		return fmt.Errorf("%s: %w%s", strings.Join(argv, " "), err, outputSuffix(output))
	}
	return nil
}

func (t cliTarget) labelOrEmpty(s *Service) string {
	label, err := t.label(s)
	if err != nil {
		return ""
	}
	return label
}

// staticLabel returns a descriptor that ignores the service.
func staticLabel(text string) func(*Service) (string, error) {
	return func(*Service) (string, error) { return text, nil }
}

// cliProbe reports an existing server by running the agent's read command.
func cliProbe(argv func(*Service) []string) func(context.Context, *Service) (bool, error) {
	return func(ctx context.Context, s *Service) (bool, error) {
		args := argv(s)
		if len(args) == 0 {
			return false, nil
		}
		if _, err := s.opts.Run(ctx, "", args[0], args[1:]...); err != nil {
			return false, nil
		}
		return true, nil
	}
}

// fileProbe reports an existing server by inspecting candidate files.
func fileProbe(paths func(*Service) ([]string, error), container string) func(context.Context, *Service) (bool, error) {
	return func(_ context.Context, s *Service) (bool, error) {
		resolved, err := paths(s)
		if err != nil {
			return false, err
		}
		for _, path := range resolved {
			present, err := jsonPresent(s, path, container)
			if err != nil {
				return false, err
			}
			if present {
				return true, nil
			}
		}
		return false, nil
	}
}

// outputSuffix appends the last non-empty output line to a command failure.
func outputSuffix(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if last == "" {
		return ""
	}
	return ": " + last
}

// stdioEntry is the JSON server entry for agents that name the transport.
func stdioEntry(s *Service) map[string]any {
	return map[string]any{"type": "stdio", "command": s.opts.ServerCommand, "args": []string{"mcp", "--api-version=2"}}
}

// plainEntry is the JSON server entry for agents that infer the transport.
func plainEntry(s *Service) map[string]any {
	return map[string]any{"command": s.opts.ServerCommand, "args": []string{"mcp", "--api-version=2"}}
}

// localEntry is the JSON server entry Copilot project scope uses.
func localEntry(s *Service) map[string]any {
	return map[string]any{"type": "local", "command": s.opts.ServerCommand, "args": []string{"mcp", "--api-version=2"}}
}

// tomlEntry is the server table Codex expects.
func tomlEntry(s *Service) map[string]any {
	return map[string]any{"command": s.opts.ServerCommand, "args": []string{"mcp", "--api-version=2"}}
}

// skillLayout identifies the Agent Skills discovery layout an agent supports.
type skillLayout string

// Agent Skills layouts. The universal .agents/skills directory is read by every
// supported agent except Claude Code, which uses .claude/skills.
const (
	skillUniversal skillLayout = "agents"
	skillClaude    skillLayout = "claude"
)

// agentSpec describes one agent CLI and its scope-specific targets.
type agentSpec struct {
	id      AgentID
	name    string
	command string
	user    target
	// project is nil when the agent has no project-local MCP configuration.
	project target
	// skills identifies where the agent discovers the Dyad planning skill.
	// instructionsSection tells the agent to load it.
	skills skillLayout
}

func (s agentSpec) supports(scope Scope) bool {
	return scope == ScopeUser || s.project != nil
}

// target returns the target for a scope and whether the agent supports it.
func (s agentSpec) target(scope Scope) (target, bool) {
	if scope == ScopeUser {
		return s.user, s.user != nil
	}
	return s.project, s.project != nil
}

// catalog lists the supported agent CLIs in wizard priority order.
var catalog = []agentSpec{
	{
		id:      AgentOMP,
		name:    "omp",
		command: "omp",
		user: jsonTarget{
			path:      func(s *Service) (string, error) { return s.homeFile(".omp", "agent", "mcp.json") },
			container: "mcpServers",
			entry:     stdioEntry,
			schema:    ompSchemaURL,
		},
		project: jsonTarget{
			path:      func(s *Service) (string, error) { return s.projectFile(".omp", "mcp.json"), nil },
			container: "mcpServers",
			entry:     stdioEntry,
			schema:    ompSchemaURL,
		},
		skills: skillUniversal,
	},
	{
		id:      AgentOpenCode,
		name:    "opencode",
		command: "opencode",
		user: cliTarget{
			label: staticLabel("opencode global config"),
			dir:   func(*Service) string { return "" },
			add: func(s *Service) []string {
				return []string{"opencode", "mcp", "add", "--global", dyadKey, "--", s.opts.ServerCommand, "mcp", "--api-version=2"}
			},
			probe: fileProbe(opencodeGlobalPaths, "mcp"),
		},
		project: cliTarget{
			label: func(s *Service) (string, error) { return s.projectFile("opencode.json"), nil },
			dir:   func(s *Service) string { return s.opts.ProjectRoot },
			add: func(s *Service) []string {
				return []string{"opencode", "mcp", "add", dyadKey, "--", s.opts.ServerCommand, "mcp", "--api-version=2"}
			},
			probe: fileProbe(opencodeProjectPaths, "mcp"),
		},
		skills: skillUniversal,
	},
	{
		id:      AgentClaude,
		name:    "claude",
		command: "claude",
		user: cliTarget{
			label: staticLabel("~/.claude.json"),
			dir:   func(*Service) string { return "" },
			add: func(s *Service) []string {
				return []string{"claude", "mcp", "add", "--scope", "user", "--transport", "stdio", dyadKey, "--", s.opts.ServerCommand, "mcp", "--api-version=2"}
			},
			probe: cliProbe(func(*Service) []string { return []string{"claude", "mcp", "get", dyadKey} }),
		},
		project: cliTarget{
			label: func(s *Service) (string, error) { return s.projectFile(".mcp.json"), nil },
			dir:   func(s *Service) string { return s.opts.ProjectRoot },
			add: func(s *Service) []string {
				return []string{"claude", "mcp", "add", "--scope", "project", "--transport", "stdio", dyadKey, "--", s.opts.ServerCommand, "mcp", "--api-version=2"}
			},
			probe: fileProbe(func(s *Service) ([]string, error) {
				return []string{s.projectFile(".mcp.json")}, nil
			}, "mcpServers"),
		},
		skills: skillClaude,
	},
	{
		id:      AgentCodex,
		name:    "codex",
		command: "codex",
		user: tomlTarget{
			path:      codexUserConfigPath,
			container: "mcp_servers",
			entry:     tomlEntry,
		},
		project: tomlTarget{
			path:      func(s *Service) (string, error) { return s.projectFile(".codex", "config.toml"), nil },
			container: "mcp_servers",
			entry:     tomlEntry,
		},
		skills: skillUniversal,
	},
	{
		id:      AgentPi,
		name:    "pi",
		command: "pi",
		user: jsonTarget{
			path:      piUserConfigPath,
			container: "mcpServers",
			entry:     plainEntry,
		},
		project: jsonTarget{
			path:      func(s *Service) (string, error) { return s.projectFile(".pi", "mcp.json"), nil },
			container: "mcpServers",
			entry:     plainEntry,
		},
		skills: skillUniversal,
	},
	{
		id:      AgentAgy,
		name:    "agy",
		command: "agy",
		user: jsonTarget{
			path:      func(s *Service) (string, error) { return s.homeFile(".gemini", "config", "mcp_config.json") },
			container: "mcpServers",
			entry:     plainEntry,
		},
		skills: skillUniversal,
	},
	{
		id:      AgentCursor,
		name:    "cursor",
		command: "cursor",
		user: jsonTarget{
			path:      func(s *Service) (string, error) { return s.homeFile(".cursor", "mcp.json") },
			container: "mcpServers",
			entry:     stdioEntry,
		},
		project: jsonTarget{
			path:      func(s *Service) (string, error) { return s.projectFile(".cursor", "mcp.json"), nil },
			container: "mcpServers",
			entry:     stdioEntry,
		},
		skills: skillUniversal,
	},
	{
		id:      AgentCopilot,
		name:    "copilot",
		command: "copilot",
		user: cliTarget{
			label: staticLabel("~/.copilot/mcp-config.json"),
			dir:   func(*Service) string { return "" },
			add: func(s *Service) []string {
				return []string{"copilot", "mcp", "add", dyadKey, "--", s.opts.ServerCommand, "mcp", "--api-version=2"}
			},
			probe: cliProbe(func(*Service) []string { return []string{"copilot", "mcp", "get", dyadKey} }),
		},
		project: jsonTarget{
			path:      func(s *Service) (string, error) { return s.projectFile(".github", "mcp.json"), nil },
			container: "mcpServers",
			entry:     localEntry,
		},
		skills: skillUniversal,
	},
	{
		id:      AgentZed,
		name:    "zed",
		command: "zed",
		user: jsonTarget{
			path:      zedSettingsPath,
			container: "context_servers",
			entry:     plainEntry,
		},
		skills: skillUniversal,
	},
}

// specByID finds a catalog entry.
func specByID(id AgentID) (agentSpec, bool) {
	for _, spec := range catalog {
		if spec.id == id {
			return spec, true
		}
	}
	return agentSpec{}, false
}

// projectFile joins path elements onto the project root.
func (s *Service) projectFile(elements ...string) string {
	return filepath.Join(append([]string{s.opts.ProjectRoot}, elements...)...)
}

// homeFile joins path elements onto the user's home directory.
func (s *Service) homeFile(elements ...string) (string, error) {
	home, err := s.opts.HomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(append([]string{home}, elements...)...), nil
}

// envDirFile resolves an environment-provided directory, falling back to a
// home-relative directory, and joins the trailing elements.
func (s *Service) envDirFile(variable string, fallback []string, elements ...string) (string, error) {
	if dir := strings.TrimSpace(s.opts.Getenv(variable)); dir != "" {
		return filepath.Join(append([]string{dir}, elements...)...), nil
	}
	return s.homeFile(append(fallback, elements...)...)
}

// codexUserConfigPath is Codex's user configuration file.
func codexUserConfigPath(s *Service) (string, error) {
	return s.envDirFile("CODEX_HOME", []string{".codex"}, "config.toml")
}

// piUserConfigPath is the pi coding agent's MCP configuration file.
func piUserConfigPath(s *Service) (string, error) {
	return s.envDirFile("PI_CODING_AGENT_DIR", []string{".pi", "agent"}, "mcp.json")
}

// zedSettingsPath is Zed's user settings file.
func zedSettingsPath(s *Service) (string, error) {
	if dir := strings.TrimSpace(s.opts.Getenv("XDG_CONFIG_HOME")); dir != "" {
		return filepath.Join(dir, "zed", "settings.json"), nil
	}
	if runtime.GOOS == "windows" {
		if dir := strings.TrimSpace(s.opts.Getenv("APPDATA")); dir != "" {
			return filepath.Join(dir, "Zed", "settings.json"), nil
		}
	}
	return s.homeFile(".config", "zed", "settings.json")
}

// opencodeGlobalPaths are the files that may hold opencode's global servers.
func opencodeGlobalPaths(s *Service) ([]string, error) {
	dir, err := s.configHome()
	if err != nil {
		return nil, err
	}
	return []string{
		filepath.Join(dir, "opencode", "opencode.json"),
		filepath.Join(dir, "opencode", "opencode.jsonc"),
	}, nil
}

// opencodeProjectPaths are the files that may hold opencode's project servers.
func opencodeProjectPaths(s *Service) ([]string, error) {
	return []string{
		s.projectFile("opencode.json"),
		s.projectFile("opencode.jsonc"),
	}, nil
}
