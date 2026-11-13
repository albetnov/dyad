package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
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
	Skills []struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Action string `json:"action"`
		Target string `json:"target"`
		Note   string `json:"note"`
		Error  string `json:"error"`
	} `json:"skills"`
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
	planningPath := filepath.Join(environment.home, ".agents", "skills", "dyad-planning", "SKILL.md")
	migrationPath := filepath.Join(environment.home, ".agents", "skills", "dyad-migration", "SKILL.md")
	if len(report.Skills) != 2 {
		t.Fatalf("skills = %+v, want both universal skills", report.Skills)
	}
	targets := map[string]string{}
	for _, skill := range report.Skills {
		if skill.Action != "configured" {
			t.Fatalf("skill %q = %+v, want configured", skill.Name, skill)
		}
		targets[skill.Name] = skill.Target
	}
	wantTargets := map[string]string{
		"dyad-planning skill":  planningPath,
		"dyad-migration skill": migrationPath,
	}
	if !reflect.DeepEqual(targets, wantTargets) {
		t.Fatalf("skill targets = %v, want %v", targets, wantTargets)
	}
	if !strings.Contains(string(readFile(t, planningPath)), "dyad-planning") {
		t.Fatalf("%s lacks the planning skill", planningPath)
	}
	if !strings.Contains(string(readFile(t, migrationPath)), "dyad-migration") {
		t.Fatalf("%s lacks the migration skill", migrationPath)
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
	if !ok || len(args) != 2 || args[0] != "mcp" || args[1] != "--api-version=2" {
		t.Fatalf("args = %v, want [mcp --api-version=2]", entry["args"])
	}

	updated := string(readFile(t, instructions))
	if !strings.HasPrefix(updated, original) {
		t.Fatalf("AGENTS.md lost its original content:\n%s", updated)
	}
	if !strings.Contains(updated, "<!-- dyad:begin -->") || !strings.Contains(updated, "<!-- dyad:end -->") {
		t.Fatalf("AGENTS.md lacks the Dyad section:\n%s", updated)
	}
	if !strings.Contains(updated, "`dyad-planning`") {
		t.Fatalf("AGENTS.md does not instruct agents to use the planning skill:\n%s", updated)
	}
	if !strings.Contains(updated, "`dyad-migration`") {
		t.Fatalf("AGENTS.md does not instruct agents to use the migration skill:\n%s", updated)
	}

	firstMCP := readFile(t, mcpPath)
	firstInstructions := readFile(t, instructions)
	firstSkills := map[string][]byte{
		planningPath:  readFile(t, planningPath),
		migrationPath: readFile(t, migrationPath),
	}

	stdout, _ = run("setup", "--yes", "--json")
	again := decodeSetupReport(t, stdout)
	if again.Agents[0].Action != "already_configured" {
		t.Fatalf("second agents[0] = %+v, want already_configured", again.Agents[0])
	}
	if len(again.Skills) != 2 {
		t.Fatalf("second skills = %+v, want both universal skills", again.Skills)
	}
	for _, skill := range again.Skills {
		if skill.Action != "already_configured" {
			t.Fatalf("second skill %q = %+v, want already_configured", skill.Name, skill)
		}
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
	for path, first := range firstSkills {
		if !bytes.Equal(first, readFile(t, path)) {
			t.Fatalf("second run rewrote %s", path)
		}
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
	if len(projectScope.Skills) != 2 {
		t.Fatalf("project skills = %+v, want both universal skills", projectScope.Skills)
	}
	for _, skill := range projectScope.Skills {
		path := filepath.Join(environment.repo, ".agents", "skills", strings.TrimSuffix(skill.Name, " skill"), "SKILL.md")
		if skill.Target != path {
			t.Fatalf("skill target = %q, want %q", skill.Target, path)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("project scope did not write %s: %v", path, err)
		}
	}
}

func TestSetupCommandSelectsSkills(t *testing.T) {
	environment := newSetupEnvironment(t, "omp")

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	run := func(args ...string) setupReport {
		t.Helper()
		out.Reset()
		errOut.Reset()
		if err := application.Run(context.Background(), args); err != nil {
			t.Fatalf("Run(%v) error = %v, stderr = %q", args, err, errOut.String())
		}
		return decodeSetupReport(t, out.String())
	}

	migrationPath := filepath.Join(environment.home, ".agents", "skills", "dyad-migration", "SKILL.md")
	planningPath := filepath.Join(environment.home, ".agents", "skills", "dyad-planning", "SKILL.md")

	report := run("setup", "--yes", "--json", "--skills", "dyad-migration")
	if len(report.Skills) != 1 {
		t.Fatalf("skills = %+v, want only the migration skill", report.Skills)
	}
	if report.Skills[0].Name != "dyad-migration skill" || report.Skills[0].Target != migrationPath || report.Skills[0].Action != "configured" {
		t.Fatalf("skills[0] = %+v, want the migration skill configured at %q", report.Skills[0], migrationPath)
	}
	if _, err := os.Stat(planningPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("excluded skill was written at %s: %v", planningPath, err)
	}

	again := run("setup", "--yes", "--json", "--skills", "dyad-migration")
	if len(again.Skills) != 1 || again.Skills[0].Action != "already_configured" {
		t.Fatalf("second skills = %+v, want one already-configured migration skill", again.Skills)
	}

	all := run("setup", "--yes", "--json")
	if len(all.Skills) != 2 {
		t.Fatalf("skills = %+v, want both default skills", all.Skills)
	}
	actions := map[string]string{}
	for _, skill := range all.Skills {
		actions[skill.Name] = skill.Action
	}
	wantActions := map[string]string{
		"dyad-planning skill":  "configured",
		"dyad-migration skill": "already_configured",
	}
	if !reflect.DeepEqual(actions, wantActions) {
		t.Fatalf("actions = %v, want %v", actions, wantActions)
	}

	out.Reset()
	errOut.Reset()
	if err := application.Run(context.Background(), []string{"setup", "--yes", "--json", "--skills", "bogus"}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Run(bogus skill) error = %v, want ErrInvalidInput", err)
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
	if len(report.Skills) != 0 {
		t.Fatalf("skills = %+v, want none with --no-mcp", report.Skills)
	}
	wantNotes := []string{"agent MCP configuration disabled", "agent skill installation skipped with --no-mcp"}
	if !reflect.DeepEqual(report.Notes, wantNotes) {
		t.Fatalf("notes = %v, want %v", report.Notes, wantNotes)
	}
	if _, err := os.Stat(filepath.Join(environment.repo, "AGENTS.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("AGENTS.md was written despite --no-agents-md: %v", err)
	}
	if _, err := os.Stat(filepath.Join(environment.home, ".agents", "skills")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a skill was written despite --no-mcp: %v", err)
	}
}

func TestSetupCommandSkipSkills(t *testing.T) {
	t.Run("flag", func(t *testing.T) {
		environment := newSetupEnvironment(t, "omp")

		var out, errOut bytes.Buffer
		application, err := New(&out, &errOut)
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		if err := application.Run(context.Background(), []string{"setup", "--yes", "--json", "--no-skills"}); err != nil {
			t.Fatalf("Run() error = %v, stderr = %q", err, errOut.String())
		}

		report := decodeSetupReport(t, out.String())
		if len(report.Skills) != 0 {
			t.Fatalf("skills = %+v, want none with --no-skills", report.Skills)
		}
		if !containsString(report.Notes, "agent skill installation disabled") {
			t.Fatalf("notes = %v, want the disabled skill notice", report.Notes)
		}
		if _, err := os.Stat(filepath.Join(environment.home, ".agents", "skills")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("a skill was written despite --no-skills: %v", err)
		}
	})

	t.Run("config", func(t *testing.T) {
		environment := newSetupEnvironment(t, "omp")
		configDir := filepath.Join(environment.configDir, "dyad")
		if err := os.MkdirAll(configDir, 0o755); err != nil {
			t.Fatalf("create config dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(configDir, "config.toml"), []byte("[setup]\nskills = false\n"), 0o644); err != nil {
			t.Fatalf("write config.toml: %v", err)
		}

		var out, errOut bytes.Buffer
		application, err := New(&out, &errOut)
		if err != nil {
			t.Fatalf("New() error = %v", err)
		}
		if err := application.Run(context.Background(), []string{"setup", "--yes", "--json"}); err != nil {
			t.Fatalf("Run() error = %v, stderr = %q", err, errOut.String())
		}

		report := decodeSetupReport(t, out.String())
		if len(report.Skills) != 0 {
			t.Fatalf("skills = %+v, want none with skills = false", report.Skills)
		}
		if !containsString(report.Notes, "agent skill installation disabled") {
			t.Fatalf("notes = %v, want the disabled skill notice", report.Notes)
		}
		if _, err := os.Stat(filepath.Join(environment.home, ".agents", "skills")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("a skill was written despite skills = false: %v", err)
		}
	})
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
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
	if !defaults.AgentsMD || !defaults.Skills || defaults.MCPScope != setup.ScopeUser {
		t.Fatalf("defaults = %+v, want AGENTS.md and skills enabled with user scope", defaults)
	}
	if defaults.Agents == nil || len(defaults.Agents) != 0 {
		t.Fatalf("defaults.Agents = %v, want empty map", defaults.Agents)
	}

	settings, err := toSetupConfig(config.File{Setup: config.Setup{
		AgentsMD: &disabled,
		Skills:   &disabled,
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
	if settings.Skills {
		t.Fatalf("Skills = true, want false")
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
