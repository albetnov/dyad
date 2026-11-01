package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/config"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/setup"
)

// setupReport mirrors the JSON report the setup command prints.
type setupReport struct {
	Project *struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		RootPath string `json:"root_path"`
	} `json:"project"`
	Scope  string `json:"scope"`
	Agents []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Action string `json:"action"`
		Target string `json:"target"`
		Note   string `json:"note"`
		Error  string `json:"error"`
	} `json:"agents"`
	AgentsMD struct {
		Action string `json:"action"`
		Path   string `json:"path"`
		Error  string `json:"error"`
	} `json:"agents_md"`
	Notes []string `json:"notes"`
}

func decodeSetupReport(t *testing.T, stdout string) setupReport {
	t.Helper()
	var report setupReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("decode setup report %q: %v", stdout, err)
	}
	return report
}

func writeExecutable(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// setupEnvironment isolates the wizard from the host: one temporary home, one
// config root, a PATH holding only the fake agent binaries, and a fresh Git
// repository.
type setupEnvironment struct {
	home      string
	configDir string
	repo      string
}

func newSetupEnvironment(t *testing.T, agents ...string) setupEnvironment {
	t.Helper()

	environment := setupEnvironment{
		home:      t.TempDir(),
		configDir: t.TempDir(),
		repo:      t.TempDir(),
	}
	t.Setenv("HOME", environment.home)
	t.Setenv("XDG_CONFIG_HOME", environment.configDir)

	bin := t.TempDir()
	for _, agent := range agents {
		writeExecutable(t, filepath.Join(bin, agent), "#!/bin/sh\nexit 0\n")
	}
	t.Setenv("PATH", bin)

	if err := os.Mkdir(filepath.Join(environment.repo, ".git"), 0o755); err != nil {
		t.Fatalf("create .git: %v", err)
	}
	t.Chdir(environment.repo)
	return environment
}

func TestSetupCommandRunYesEndToEnd(t *testing.T) {
	environment := newSetupEnvironment(t, "omp")
	instructions := filepath.Join(environment.repo, "AGENTS.md")
	original := "# Repo\n\nKeep this line.\n"
	if err := os.WriteFile(instructions, []byte(original), 0o644); err != nil {
		t.Fatalf("write AGENTS.md: %v", err)
	}

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	run := func(args ...string) (string, string) {
		t.Helper()
		out.Reset()
		errOut.Reset()
		if err := application.Run(context.Background(), args); err != nil {
			t.Fatalf("Run(%v) error = %v, stderr = %q", args, err, errOut.String())
		}
		return out.String(), errOut.String()
	}

	stdout, stderr := run("setup", "--yes", "--json")
	report := decodeSetupReport(t, stdout)
	if report.Project == nil {
		t.Fatalf("report.Project = nil, want the registered project (stderr %q)", stderr)
	}
	if report.Project.RootPath != environment.repo {
		t.Fatalf("root_path = %q, want %q", report.Project.RootPath, environment.repo)
	}
	if report.Scope != "user" {
		t.Fatalf("scope = %q, want user", report.Scope)
	}
	if len(report.Agents) != 1 {
		t.Fatalf("agents = %+v, want only omp", report.Agents)
	}
	if report.Agents[0].ID != "omp" || report.Agents[0].Action != "configured" {
		t.Fatalf("agents[0] = %+v, want omp configured", report.Agents[0])
	}
	if report.AgentsMD.Action != "configured" || report.AgentsMD.Path != instructions {
		t.Fatalf("agents_md = %+v, want configured at %q", report.AgentsMD, instructions)
	}
	if !strings.Contains(stderr, "✔ omp configured:") {
		t.Fatalf("stderr = %q, want a progress line on stderr", stderr)
	}

	mcpPath := filepath.Join(environment.home, ".omp", "agent", "mcp.json")
	var document map[string]any
	if err := json.Unmarshal(readFile(t, mcpPath), &document); err != nil {
		t.Fatalf("decode %s: %v", mcpPath, err)
	}
	servers, ok := document["mcpServers"].(map[string]any)
	if !ok {
		t.Fatalf("mcpServers = %T, want object", document["mcpServers"])
	}
	entry, ok := servers["dyad"].(map[string]any)
	if !ok {
		t.Fatalf("mcpServers.dyad = %T, want object", servers["dyad"])
	}
	args, ok := entry["args"].([]any)
	if !ok || len(args) != 1 || args[0] != "mcp" {
		t.Fatalf("args = %v, want [mcp]", entry["args"])
	}

	updated := string(readFile(t, instructions))
	if !strings.HasPrefix(updated, original) {
		t.Fatalf("AGENTS.md lost its original content:\n%s", updated)
	}
	if !strings.Contains(updated, "<!-- dyad:begin -->") || !strings.Contains(updated, "<!-- dyad:end -->") {
		t.Fatalf("AGENTS.md lacks the Dyad section:\n%s", updated)
	}

	firstMCP := readFile(t, mcpPath)
	firstInstructions := readFile(t, instructions)

	stdout, _ = run("setup", "--yes", "--json")
	again := decodeSetupReport(t, stdout)
	if again.Agents[0].Action != "already_configured" {
		t.Fatalf("second agents[0] = %+v, want already_configured", again.Agents[0])
	}
	if again.AgentsMD.Action != "already_configured" {
		t.Fatalf("second agents_md = %+v, want already_configured", again.AgentsMD)
	}
	if !bytes.Equal(firstMCP, readFile(t, mcpPath)) {
		t.Fatalf("second run rewrote %s", mcpPath)
	}
	if !bytes.Equal(firstInstructions, readFile(t, instructions)) {
		t.Fatalf("second run rewrote %s", instructions)
	}

	stdout, _ = run("setup", "--yes", "--json", "--scope", "project")
	projectScope := decodeSetupReport(t, stdout)
	if projectScope.Scope != "project" {
		t.Fatalf("scope = %q, want project", projectScope.Scope)
	}
	projectMCP := filepath.Join(environment.repo, ".omp", "mcp.json")
	if _, err := os.Stat(projectMCP); err != nil {
		t.Fatalf("project scope did not write %s: %v", projectMCP, err)
	}
	if projectScope.Agents[0].Target != projectMCP {
		t.Fatalf("target = %q, want %q", projectScope.Agents[0].Target, projectMCP)
	}
}

func TestSetupCommandSkipsSteps(t *testing.T) {
	environment := newSetupEnvironment(t, "omp")

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := application.Run(context.Background(), []string{"setup", "--yes", "--json", "--no-mcp", "--no-agents-md"}); err != nil {
		t.Fatalf("Run() error = %v, stderr = %q", err, errOut.String())
	}

	report := decodeSetupReport(t, out.String())
	if len(report.Agents) != 0 {
		t.Fatalf("agents = %+v, want none with --no-mcp", report.Agents)
	}
	if report.AgentsMD.Action != "skipped" {
		t.Fatalf("agents_md = %+v, want skipped", report.AgentsMD)
	}
	if len(report.Notes) != 1 || report.Notes[0] != "agent MCP configuration disabled" {
		t.Fatalf("notes = %v, want the disabled notice", report.Notes)
	}
	if _, err := os.Stat(filepath.Join(environment.repo, "AGENTS.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("AGENTS.md was written despite --no-agents-md: %v", err)
	}
}

func TestSetupCommandRequiresTerminal(t *testing.T) {
	newSetupEnvironment(t, "omp")

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	application.in = strings.NewReader("")

	err = application.Run(context.Background(), []string{"setup"})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Run() error = %v, want ErrInvalidInput", err)
	}
	if !strings.Contains(err.Error(), "requires a terminal") {
		t.Fatalf("error = %v, want a terminal hint", err)
	}
}

func TestEnsureRegisteredRunsWizardForUnregisteredRepo(t *testing.T) {
	newSetupEnvironment(t, "omp")

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	application.in = strings.NewReader("")

	if err := application.ensureRegistered(context.Background()); err != nil {
		t.Fatalf("ensureRegistered() error = %v", err)
	}
	if !strings.Contains(errOut.String(), "requires a terminal") {
		t.Fatalf("stderr = %q, want the wizard attempt to be reported", errOut.String())
	}
}

func TestEnsureRegisteredKeepsRegisteredRepoQuiet(t *testing.T) {
	newSetupEnvironment(t, "omp")

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if err := application.Run(context.Background(), []string{"register"}); err != nil {
		t.Fatalf("register error = %v, stderr = %q", err, errOut.String())
	}

	out.Reset()
	errOut.Reset()
	if err := application.ensureRegistered(context.Background()); err != nil {
		t.Fatalf("ensureRegistered() error = %v", err)
	}
	if errOut.Len() != 0 {
		t.Fatalf("stderr = %q, want no output for a registered repository", errOut.String())
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func TestToSetupConfig(t *testing.T) {
	enabled, disabled := true, false

	defaults, err := toSetupConfig(config.File{})
	if err != nil {
		t.Fatalf("toSetupConfig() error = %v", err)
	}
	if !defaults.AgentsMD || defaults.MCPScope != setup.ScopeUser {
		t.Fatalf("defaults = %+v, want AGENTS.md enabled and user scope", defaults)
	}
	if defaults.Agents == nil || len(defaults.Agents) != 0 {
		t.Fatalf("defaults.Agents = %v, want empty map", defaults.Agents)
	}

	settings, err := toSetupConfig(config.File{Setup: config.Setup{
		AgentsMD: &disabled,
		MCPScope: "project",
		Agents: map[string]config.Agent{
			"omp": {Enabled: &enabled, Command: "/opt/omp"},
			"zed": {Enabled: &disabled},
		},
	}})
	if err != nil {
		t.Fatalf("toSetupConfig() error = %v", err)
	}
	if settings.AgentsMD {
		t.Fatalf("AgentsMD = true, want false")
	}
	if settings.MCPScope != setup.ScopeProject {
		t.Fatalf("MCPScope = %q, want project", settings.MCPScope)
	}
	if got := settings.Agents[setup.AgentOMP]; got.Command != "/opt/omp" || got.Enabled == nil || !*got.Enabled {
		t.Fatalf("Agents[omp] = %+v", got)
	}
	if got := settings.Agents[setup.AgentZed]; got.Enabled == nil || *got.Enabled {
		t.Fatalf("Agents[zed] = %+v", got)
	}

	if _, err := toSetupConfig(config.File{Setup: config.Setup{MCPScope: "global"}}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("toSetupConfig() error = %v, want ErrInvalidInput", err)
	}
}
