// Package setup registers a repository with Dyad and configures agent CLIs to
// launch Dyad's MCP server.
//
// The package owns the domain rules of the setup wizard: which agent CLIs exist,
// which of them support a given MCP scope, how each agent's configuration file is
// merged, and whether the repository instructions carry a Dyad section. It never
// imports the CLI, MCP, TUI, or storage adapters, and it never prompts; the caller
// selects agents and the service mutates files.
package setup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
)

// AgentID identifies a supported agent CLI.
type AgentID string

// Supported agent CLI identifiers.
const (
	AgentOMP      AgentID = "omp"
	AgentOpenCode AgentID = "opencode"
	AgentClaude   AgentID = "claude"
	AgentCodex    AgentID = "codex"
	AgentPi       AgentID = "pi"
	AgentAgy      AgentID = "agy"
	AgentCursor   AgentID = "cursor"
	AgentCopilot  AgentID = "copilot"
	AgentZed      AgentID = "zed"
)

// Scope is the breadth of an MCP server registration.
type Scope string

// Supported MCP configuration scopes.
const (
	// ScopeUser writes configuration that every project of the agent can use.
	ScopeUser Scope = "user"
	// ScopeProject writes configuration scoped to the current repository.
	ScopeProject Scope = "project"
)

// ParseScope validates an MCP scope value.
func ParseScope(value string) (Scope, error) {
	switch scope := Scope(strings.TrimSpace(value)); scope {
	case ScopeUser, ScopeProject:
		return scope, nil
	default:
		return "", fmt.Errorf("%w: unknown MCP scope %q", core.ErrInvalidInput, value)
	}
}

// AgentConfig is a per-agent override loaded from config.toml.
type AgentConfig struct {
	// Enabled hides the agent when false and offers it even when its binary is
	// missing when true.
	Enabled *bool
	// Command overrides the executable used for detection.
	Command string
}

// Config is the wizard configuration after defaults are applied.
type Config struct {
	// AgentsMD enables the AGENTS.md step.
	AgentsMD bool
	// Skills enables the agent planning-skill step.
	Skills bool
	// MCPScope is the default MCP scope.
	MCPScope Scope
	// Agents holds per-agent overrides keyed by identifier.
	Agents map[AgentID]AgentConfig
}

// ProjectRegistry is the slice of the project feature the wizard needs.
type ProjectRegistry interface {
	Resolve(ctx context.Context, path string) (project.Project, error)
	Register(ctx context.Context, input project.RegisterInput) (project.Project, error)
}

// Options configures a Service. Nil ports fall back to the production defaults
// described on NewService.
type Options struct {
	// ProjectRoot is the repository root the wizard configures.
	ProjectRoot string
	// Projects registers and resolves projects.
	Projects ProjectRegistry
	// Config carries the wizard defaults.
	Config Config
	// ServerCommand is the executable agent CLIs should launch.
	ServerCommand string
	LookPath      func(string) (string, error)
	Run           func(ctx context.Context, dir, name string, args ...string) (string, error)
	ReadFile      func(string) ([]byte, error)
	// WriteFile writes a file, creating parent directories.
	WriteFile func(path string, data []byte) error
	HomeDir   func() (string, error)
	Getenv    func(string) string
}

// Service performs setup actions against the filesystem and the project ledger.
type Service struct {
	opts Options
}

// NewService constructs a setup service. Nil ports default to exec.LookPath,
// exec.CommandContext with combined output, os.ReadFile, os.WriteFile after
// creating parent directories, os.UserHomeDir, and os.Getenv. A nil
// Config.Agents becomes an empty map and an empty Config.MCPScope becomes
// ScopeUser; Config.AgentsMD and Config.Skills have no implicit default and
// disable their steps when false.
func NewService(options Options) *Service {
	if options.LookPath == nil {
		options.LookPath = exec.LookPath
	}
	if options.Run == nil {
		options.Run = runCommand
	}
	if options.ReadFile == nil {
		options.ReadFile = os.ReadFile
	}
	if options.WriteFile == nil {
		options.WriteFile = writeFile
	}
	if options.HomeDir == nil {
		options.HomeDir = os.UserHomeDir
	}
	if options.Getenv == nil {
		options.Getenv = os.Getenv
	}
	if options.Config.Agents == nil {
		options.Config.Agents = map[AgentID]AgentConfig{}
	}
	if options.Config.MCPScope == "" {
		options.Config.MCPScope = ScopeUser
	}
	if options.ProjectRoot != "" {
		if normalized, err := project.NormalizePath(options.ProjectRoot); err == nil {
			options.ProjectRoot = normalized
		}
	}
	return &Service{opts: options}
}

// Config returns the wizard configuration with defaults applied.
func (s *Service) Config() Config {
	return s.opts.Config
}

// Status reports whether the project root is registered.
type Status struct {
	Registered  bool
	Project     project.Project
	ProjectRoot string
}

// Status resolves the project root. Only an exact root-path match counts as
// registered: a resolved ancestor project does not register a nested
// repository, because setup has to be able to register one.
func (s *Service) Status(ctx context.Context) (Status, error) {
	status := Status{ProjectRoot: s.opts.ProjectRoot}

	resolved, err := s.opts.Projects.Resolve(ctx, s.opts.ProjectRoot)
	switch {
	case err == nil:
		status.Project = resolved
		status.Registered = filepath.Clean(resolved.RootPath) == filepath.Clean(s.opts.ProjectRoot)
		return status, nil
	case errors.Is(err, core.ErrNotFound):
		return status, nil
	default:
		return Status{}, err
	}
}

// Register registers the project root with Dyad. It is idempotent.
func (s *Service) Register(ctx context.Context) (project.Project, error) {
	return s.opts.Projects.Register(ctx, project.RegisterInput{Path: s.opts.ProjectRoot})
}

// Candidate is one agent CLI offered to the user.
type Candidate struct {
	ID   AgentID
	Name string
	// Detected reports that the agent's command resolved on PATH.
	Detected bool
	// Forced reports that config.toml enabled the agent explicitly.
	Forced bool
	// Supported reports whether the agent can be configured for the scope.
	Supported bool
	// Selected reports the default selection: supported and detected or forced.
	Selected bool
}

// Candidates lists the agents offered for a scope in catalog order. Agents
// disabled in config.toml are omitted; unsupported agents stay listed so the
// caller can explain why they are skipped.
func (s *Service) Candidates(scope Scope) []Candidate {
	candidates := make([]Candidate, 0, len(catalog))
	for _, spec := range catalog {
		override, configured := s.opts.Config.Agents[spec.id]
		if configured && override.Enabled != nil && !*override.Enabled {
			continue
		}

		command := spec.command
		if override.Command != "" {
			command = override.Command
		}
		detected := false
		if command != "" {
			if _, err := s.opts.LookPath(command); err == nil {
				detected = true
			}
		}
		forced := configured && override.Enabled != nil && *override.Enabled

		candidates = append(candidates, Candidate{
			ID:        spec.id,
			Name:      spec.name,
			Detected:  detected,
			Forced:    forced,
			Supported: spec.supports(scope),
			Selected:  spec.supports(scope) && (detected || forced),
		})
	}
	return candidates
}

// DefaultSelection returns the default agent identifiers for a scope in catalog
// order.
func (s *Service) DefaultSelection(scope Scope) []AgentID {
	candidates := s.Candidates(scope)
	selected := make([]AgentID, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Selected {
			selected = append(selected, candidate.ID)
		}
	}
	return selected
}

// Action is the outcome of one setup step.
type Action string

// Setup step outcomes.
const (
	ActionConfigured Action = "configured"
	ActionAlready    Action = "already_configured"
	ActionSkipped    Action = "skipped"
	ActionFailed     Action = "failed"
)

// ResultKind identifies the setup step a Result describes.
type ResultKind string

// Setup result kinds.
const (
	KindAgent        ResultKind = "agent"
	KindSkill        ResultKind = "skill"
	KindInstructions ResultKind = "instructions"
)

// Result is the outcome of one setup step. Agent is set for agent results.
type Result struct {
	Kind   ResultKind
	Agent  AgentID
	Name   string
	Action Action
	Target string
	Note   string
	Err    error
}

// ConfigureMCP configures the given agents in input order. A failure is
// reported for that agent and never aborts the remaining ones.
func (s *Service) ConfigureMCP(ctx context.Context, scope Scope, ids []AgentID) []Result {
	return s.configureMCP(ctx, scope, ids, false)
}

// UpdateMCP refreshes Dyad's managed MCP entry for the given agents.
func (s *Service) UpdateMCP(ctx context.Context, scope Scope, ids []AgentID) []Result {
	return s.configureMCP(ctx, scope, ids, true)
}

func (s *Service) configureMCP(ctx context.Context, scope Scope, ids []AgentID, refresh bool) []Result {
	results := make([]Result, 0, len(ids))
	for _, id := range ids {
		results = append(results, s.configureAgent(ctx, scope, id, refresh))
	}
	return results
}

func (s *Service) configureAgent(ctx context.Context, scope Scope, id AgentID, refresh bool) Result {
	spec, known := specByID(id)
	if !known {
		return Result{
			Kind:   KindAgent,
			Agent:  id,
			Name:   string(id),
			Action: ActionFailed,
			Err:    fmt.Errorf("%w: unknown agent %q", core.ErrInvalidInput, id),
		}
	}

	result := Result{Kind: KindAgent, Agent: spec.id, Name: spec.name}
	target, supported := spec.target(scope)
	if !supported {
		result.Action = ActionSkipped
		result.Note = noteUnsupportedProject
		return result
	}

	described, err := target.describe(s)
	if err != nil {
		result.Action = ActionFailed
		result.Err = err
		return result
	}
	result.Target = described

	present, err := target.present(ctx, s)
	switch {
	case err != nil:
		result.Action = ActionFailed
		result.Err = err
	case present && !refresh:
		result.Action = ActionAlready
	default:
		if err := target.apply(ctx, s); err != nil {
			result.Action = ActionFailed
			result.Err = err
			return result
		}
		result.Action = ActionConfigured
	}
	return result
}

const noteUnsupportedProject = "no project-local MCP configuration support"

// InstructionsStatus describes the repository instructions file.
type InstructionsStatus struct {
	// Path is the AGENTS.md location in the project root.
	Path string
	// Present reports an existing Dyad section.
	Present bool
}

// InstructionsStatus reports whether AGENTS.md already carries a Dyad section.
// A missing file is not an error.
func (s *Service) InstructionsStatus(context.Context) (InstructionsStatus, error) {
	path := s.instructionsPath()
	status := InstructionsStatus{Path: path}

	data, err := s.opts.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return status, nil
	case err != nil:
		return InstructionsStatus{}, fmt.Errorf("read %s: %w", path, err)
	}

	status.Present = hasInstructions(data)
	return status, nil
}

// AddInstructions appends the Dyad section to AGENTS.md when it is absent. The
// existing content is preserved byte for byte.
func (s *Service) AddInstructions(context.Context) (Result, error) {
	path := s.instructionsPath()
	result := Result{Kind: KindInstructions, Name: instructionsName, Target: path}

	data, err := s.opts.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		data = nil
	case err != nil:
		return Result{}, fmt.Errorf("read %s: %w", path, err)
	}

	if hasInstructions(data) {
		result.Action = ActionAlready
		return result, nil
	}

	if err := s.opts.WriteFile(path, appendInstructions(data)); err != nil {
		return Result{}, fmt.Errorf("write %s: %w", path, err)
	}
	result.Action = ActionConfigured
	return result, nil
}

// runCommand runs argv in dir and returns its combined output.
func runCommand(ctx context.Context, dir, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	return string(output), err
}

// writeFile writes data, creating the parent directory first.
func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// configHome returns the directory that holds cross-application configuration.
func (s *Service) configHome() (string, error) {
	if dir := strings.TrimSpace(s.opts.Getenv("XDG_CONFIG_HOME")); dir != "" {
		return dir, nil
	}
	if runtime.GOOS == "windows" {
		if dir := strings.TrimSpace(s.opts.Getenv("APPDATA")); dir != "" {
			return dir, nil
		}
	}
	home, err := s.opts.HomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".config"), nil
}
