package setup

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

	"github.com/pelletier/go-toml/v2"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
)

// fakeRegistry records registration calls and controls resolution.
type fakeRegistry struct {
	resolved   project.Project
	resolveErr error
	register   func(project.RegisterInput) (project.Project, error)
	registered []project.RegisterInput
}

func (f *fakeRegistry) Resolve(context.Context, string) (project.Project, error) {
	if f.resolveErr != nil {
		return project.Project{}, f.resolveErr
	}
	return f.resolved, nil
}

func (f *fakeRegistry) Register(_ context.Context, input project.RegisterInput) (project.Project, error) {
	f.registered = append(f.registered, input)
	if f.register != nil {
		return f.register(input)
	}
	return project.Project{ID: core.ProjectID(1), Name: "repo", RootPath: input.Path}, nil
}

// harness bundles a service with its temporary home and root directories.
type harness struct {
	service *Service
	root    string
	home    string
}

func newHarness(t *testing.T, config Config) *harness {
	t.Helper()

	root := t.TempDir()
	home := t.TempDir()
	h := &harness{
		root: root,
		home: home,
	}
	h.service = NewService(Options{
		ProjectRoot:   root,
		Projects:      &fakeRegistry{resolveErr: fmtNotFound()},
		Config:        config,
		ServerCommand: "/usr/local/bin/dyad",
		LookPath:      func(string) (string, error) { return "", errors.New("not found") },
		HomeDir:       func() (string, error) { return home, nil },
		Getenv: func(key string) string {
			if key == "XDG_CONFIG_HOME" {
				return filepath.Join(home, ".config")
			}
			return ""
		},
	})
	return h
}

// fmtNotFound is the sentinel the fake registry returns for an unregistered
// project.
func fmtNotFound() error {
	return errors.Join(core.ErrNotFound)
}

func (h *harness) read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func TestParseScope(t *testing.T) {
	tests := []struct {
		value   string
		want    Scope
		wantErr bool
	}{
		{value: "user", want: ScopeUser},
		{value: " project ", want: ScopeProject},
		{value: "", wantErr: true},
		{value: "global", wantErr: true},
	}
	for _, tt := range tests {
		scope, err := ParseScope(tt.value)
		if tt.wantErr {
			if !errors.Is(err, core.ErrInvalidInput) {
				t.Fatalf("ParseScope(%q) error = %v, want ErrInvalidInput", tt.value, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ParseScope(%q) error = %v", tt.value, err)
		}
		if scope != tt.want {
			t.Fatalf("ParseScope(%q) = %q, want %q", tt.value, scope, tt.want)
		}
	}
}

func TestCandidatesRespectConfigAndScope(t *testing.T) {
	disabled, forced := false, true
	h := newHarness(t, Config{
		AgentsMD: true,
		MCPScope: ScopeUser,
		Agents: map[AgentID]AgentConfig{
			AgentPi:     {Enabled: &disabled},
			AgentAgy:    {Enabled: &forced},
			AgentCursor: {Command: "cursor-bin"},
		},
	})
	h.service.opts.LookPath = func(name string) (string, error) {
		switch name {
		case "omp", "cursor-bin":
			return "/usr/bin/" + name, nil
		}
		return "", errors.New("not found")
	}

	user := h.service.Candidates(ScopeUser)
	byID := make(map[AgentID]Candidate, len(user))
	for _, candidate := range user {
		byID[candidate.ID] = candidate
	}
	if _, ok := byID[AgentPi]; ok {
		t.Fatalf("pi is disabled in config but still offered")
	}
	if !byID[AgentOMP].Detected || !byID[AgentOMP].Selected {
		t.Fatalf("omp = %+v, want detected and selected", byID[AgentOMP])
	}
	if !byID[AgentCursor].Detected || !byID[AgentCursor].Selected {
		t.Fatalf("cursor = %+v, want detected through the command override", byID[AgentCursor])
	}
	if !byID[AgentAgy].Forced || !byID[AgentAgy].Selected {
		t.Fatalf("agy = %+v, want forced and selected", byID[AgentAgy])
	}
	if byID[AgentClaude].Selected {
		t.Fatalf("claude = %+v, want unselected when its binary is missing", byID[AgentClaude])
	}
	if !byID[AgentZed].Supported {
		t.Fatalf("zed = %+v, want user scope support", byID[AgentZed])
	}

	wantOrder := []AgentID{AgentOMP, AgentOpenCode, AgentClaude, AgentCodex, AgentAgy, AgentCursor, AgentCopilot, AgentZed}
	gotOrder := make([]AgentID, 0, len(user))
	for _, candidate := range user {
		gotOrder = append(gotOrder, candidate.ID)
	}
	if !reflect.DeepEqual(gotOrder, wantOrder) {
		t.Fatalf("candidate order = %v, want %v", gotOrder, wantOrder)
	}

	wantDefaults := []AgentID{AgentOMP, AgentAgy, AgentCursor}
	if got := h.service.DefaultSelection(ScopeUser); !reflect.DeepEqual(got, wantDefaults) {
		t.Fatalf("DefaultSelection(user) = %v, want %v", got, wantDefaults)
	}

	project := h.service.Candidates(ScopeProject)
	for _, candidate := range project {
		switch candidate.ID {
		case AgentAgy, AgentZed:
			if candidate.Supported || candidate.Selected {
				t.Fatalf("%s = %+v, want no project-local support", candidate.ID, candidate)
			}
		case AgentOMP:
			if !candidate.Supported {
				t.Fatalf("omp = %+v, want project support", candidate)
			}
		}
	}
	for _, id := range h.service.DefaultSelection(ScopeProject) {
		if id == AgentAgy || id == AgentZed {
			t.Fatalf("DefaultSelection(project) includes %s, which has no project configuration", id)
		}
	}
}

func TestStatusRequiresExactRoot(t *testing.T) {
	tests := []struct {
		name       string
		resolved   project.Project
		resolveErr error
		want       bool
		wantErr    bool
	}{
		{name: "exact match", resolved: project.Project{RootPath: ""}, want: true},
		{
			name:     "ancestor project",
			resolved: project.Project{Name: "outer", RootPath: "/somewhere/else"},
		},
		{
			name:       "unregistered",
			resolveErr: fmtNotFound(),
		},
		{
			name:       "other failure",
			resolveErr: errors.New("database is locked"),
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			resolved := tt.resolved
			if tt.name == "exact match" {
				resolved.RootPath = root
			}
			service := NewService(Options{
				ProjectRoot: root,
				Projects:    &fakeRegistry{resolved: resolved, resolveErr: tt.resolveErr},
			})

			status, err := service.Status(context.Background())
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Status() error = nil, want failure")
				}
				return
			}
			if err != nil {
				t.Fatalf("Status() error = %v", err)
			}
			if status.Registered != tt.want {
				t.Fatalf("Status().Registered = %v, want %v (project %+v)", status.Registered, tt.want, status.Project)
			}
		})
	}
}

func TestRegisterIsIdempotent(t *testing.T) {
	root := t.TempDir()
	registry := &fakeRegistry{}
	registry.register = func(input project.RegisterInput) (project.Project, error) {
		return project.Project{ID: core.ProjectID(1), Name: filepath.Base(input.Path), RootPath: input.Path}, nil
	}
	service := NewService(Options{ProjectRoot: root, Projects: registry})

	for range 2 {
		if _, err := service.Register(context.Background()); err != nil {
			t.Fatalf("Register() error = %v", err)
		}
	}
	if len(registry.registered) != 2 {
		t.Fatalf("Register() calls = %d, want 2", len(registry.registered))
	}
	for _, input := range registry.registered {
		if input.Path != root {
			t.Fatalf("Register() path = %q, want %q", input.Path, root)
		}
	}
}

func TestConfigureMCPWritesOMPJSONAndIsIdempotent(t *testing.T) {
	h := newHarness(t, Config{AgentsMD: true, MCPScope: ScopeUser})

	results := h.service.ConfigureMCP(context.Background(), ScopeUser, []AgentID{AgentOMP})
	want := filepath.Join(h.home, ".omp", "agent", "mcp.json")
	if results[0].Action != ActionConfigured {
		t.Fatalf("action = %q, want %q (err %v)", results[0].Action, ActionConfigured, results[0].Err)
	}
	if results[0].Target != want {
		t.Fatalf("target = %q, want %q", results[0].Target, want)
	}

	var document map[string]any
	if err := json.Unmarshal(h.read(t, want), &document); err != nil {
		t.Fatalf("decode %s: %v", want, err)
	}
	if document["$schema"] != ompSchemaURL {
		t.Fatalf("$schema = %v, want %q", document["$schema"], ompSchemaURL)
	}
	servers, ok := document["mcpServers"].(map[string]any)
	if !ok {
		t.Fatalf("mcpServers = %T, want object", document["mcpServers"])
	}
	entry, ok := servers[dyadKey].(map[string]any)
	if !ok {
		t.Fatalf("mcpServers.dyad = %T, want object", servers[dyadKey])
	}
	if entry["command"] != "/usr/local/bin/dyad" || entry["type"] != "stdio" {
		t.Fatalf("entry = %+v", entry)
	}
	args, ok := entry["args"].([]any)
	if !ok || len(args) != 2 || args[0] != "mcp" || args[1] != "--api-version=2" {
		t.Fatalf("args = %v, want [mcp --api-version=2]", entry["args"])
	}

	first := h.read(t, want)
	again := h.service.ConfigureMCP(context.Background(), ScopeUser, []AgentID{AgentOMP})
	if again[0].Action != ActionAlready {
		t.Fatalf("second action = %q, want %q", again[0].Action, ActionAlready)
	}
	if second := h.read(t, want); !bytes.Equal(first, second) {
		t.Fatalf("second run rewrote the file:\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}

func TestConfigureMCPPreservesJSONCComments(t *testing.T) {
	h := newHarness(t, Config{AgentsMD: true, MCPScope: ScopeProject})
	path := filepath.Join(h.root, ".cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create directory: %v", err)
	}
	original := "{\n  // keep me\n  \"theme\": \"dark\",\n  \"mcpServers\": {\n    \"other\": {\"command\": \"x\"}\n  }\n}\n"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	results := h.service.ConfigureMCP(context.Background(), ScopeProject, []AgentID{AgentCursor})
	if results[0].Action != ActionConfigured {
		t.Fatalf("action = %q, want %q (err %v)", results[0].Action, ActionConfigured, results[0].Err)
	}

	merged := string(h.read(t, path))
	if !strings.Contains(merged, "// keep me") {
		t.Fatalf("merged file lost the comment:\n%s", merged)
	}
	if !strings.Contains(merged, `"theme": "dark"`) {
		t.Fatalf("merged file lost an unrelated key:\n%s", merged)
	}
	if !strings.Contains(merged, `"other": {"command": "x"}`) {
		t.Fatalf("merged file lost an unrelated server:\n%s", merged)
	}
	if !strings.Contains(merged, `"dyad"`) {
		t.Fatalf("merged file lacks the dyad server:\n%s", merged)
	}
}

func TestConfigureMCPLeavesMalformedJSONUntouched(t *testing.T) {
	h := newHarness(t, Config{AgentsMD: true, MCPScope: ScopeProject})
	path := filepath.Join(h.root, ".cursor", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create directory: %v", err)
	}
	broken := "{ \"mcpServers\": \n"
	if err := os.WriteFile(path, []byte(broken), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	results := h.service.ConfigureMCP(context.Background(), ScopeProject, []AgentID{AgentCursor})
	if results[0].Action != ActionFailed {
		t.Fatalf("action = %q, want %q", results[0].Action, ActionFailed)
	}
	if results[0].Err == nil {
		t.Fatalf("failed result has no error")
	}
	if results[0].Target != path {
		t.Fatalf("target = %q, want %q", results[0].Target, path)
	}
	if got := string(h.read(t, path)); got != broken {
		t.Fatalf("file = %q, want unchanged %q", got, broken)
	}
}

func TestConfigureMCPAppendsCodexTOMLTable(t *testing.T) {
	h := newHarness(t, Config{AgentsMD: true, MCPScope: ScopeUser})
	path := filepath.Join(h.home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create directory: %v", err)
	}
	original := "# my codex settings\nmodel = \"gpt\"\n\n[mcp_servers.other]\ncommand = \"x\"\n"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	results := h.service.ConfigureMCP(context.Background(), ScopeUser, []AgentID{AgentCodex})
	if results[0].Action != ActionConfigured {
		t.Fatalf("action = %q, want %q (err %v)", results[0].Action, ActionConfigured, results[0].Err)
	}

	merged := h.read(t, path)
	if !strings.HasPrefix(string(merged), original) {
		t.Fatalf("existing bytes were rewritten:\n%s", merged)
	}

	var document map[string]any
	if err := toml.Unmarshal(merged, &document); err != nil {
		t.Fatalf("merged TOML does not parse: %v\n%s", err, merged)
	}
	servers, ok := document["mcp_servers"].(map[string]any)
	if !ok {
		t.Fatalf("mcp_servers = %T, want table", document["mcp_servers"])
	}
	entry, ok := servers[dyadKey].(map[string]any)
	if !ok {
		t.Fatalf("mcp_servers.dyad = %T, want table", servers[dyadKey])
	}
	if entry["command"] != "/usr/local/bin/dyad" {
		t.Fatalf("command = %v", entry["command"])
	}
	if _, ok := servers["other"]; !ok {
		t.Fatalf("existing table was dropped: %v", servers)
	}

	again := h.service.ConfigureMCP(context.Background(), ScopeUser, []AgentID{AgentCodex})
	if again[0].Action != ActionAlready {
		t.Fatalf("second action = %q, want %q", again[0].Action, ActionAlready)
	}
	if second := h.read(t, path); !bytes.Equal(merged, second) {
		t.Fatalf("second run rewrote the file:\n%s", second)
	}
}

func TestConfigureMCPRunsExactCLI(t *testing.T) {
	h := newHarness(t, Config{AgentsMD: true, MCPScope: ScopeProject})
	var calls []string
	h.service.opts.Run = func(_ context.Context, dir, name string, args ...string) (string, error) {
		calls = append(calls, name+" "+strings.Join(args, " ")+" [dir="+dir+"]")
		return "", nil
	}

	results := h.service.ConfigureMCP(context.Background(), ScopeProject, []AgentID{AgentClaude})
	if results[0].Action != ActionConfigured {
		t.Fatalf("action = %q, want %q (err %v)", results[0].Action, ActionConfigured, results[0].Err)
	}
	want := "claude mcp add --scope project --transport stdio dyad -- /usr/local/bin/dyad mcp --api-version=2 [dir=" + h.root + "]"
	if len(calls) != 1 || calls[0] != want {
		t.Fatalf("calls = %v, want [%q]", calls, want)
	}
}

func TestConfigureMCPProbeShortCircuitsCLI(t *testing.T) {
	h := newHarness(t, Config{AgentsMD: true, MCPScope: ScopeUser})
	var calls []string
	h.service.opts.Run = func(_ context.Context, _ string, name string, args ...string) (string, error) {
		calls = append(calls, name+" "+strings.Join(args, " "))
		return "", nil
	}

	results := h.service.ConfigureMCP(context.Background(), ScopeUser, []AgentID{AgentCopilot})
	if results[0].Action != ActionAlready {
		t.Fatalf("action = %q, want %q", results[0].Action, ActionAlready)
	}
	if len(calls) != 1 || calls[0] != "copilot mcp get dyad" {
		t.Fatalf("calls = %v, want only the probe", calls)
	}
	if results[0].Target != "~/.copilot/mcp-config.json" {
		t.Fatalf("target = %q", results[0].Target)
	}
}

func TestConfigureMCPReportsCommandFailure(t *testing.T) {
	h := newHarness(t, Config{AgentsMD: true, MCPScope: ScopeUser})
	h.service.opts.Run = func(context.Context, string, string, ...string) (string, error) {
		return "warn: nothing\nfatal: no such scope\n", errors.New("exit status 1")
	}

	results := h.service.ConfigureMCP(context.Background(), ScopeUser, []AgentID{AgentCopilot, AgentOpenCode})
	if results[0].Action != ActionFailed || results[1].Action != ActionFailed {
		t.Fatalf("actions = %q, %q, want both failed", results[0].Action, results[1].Action)
	}
	if !strings.Contains(results[0].Err.Error(), "fatal: no such scope") {
		t.Fatalf("error = %v, want the last output line", results[0].Err)
	}
}

func TestConfigureMCPSkipsUnsupportedProjectScope(t *testing.T) {
	h := newHarness(t, Config{AgentsMD: true, MCPScope: ScopeProject})

	results := h.service.ConfigureMCP(context.Background(), ScopeProject, []AgentID{AgentZed, AgentOMP})
	if results[0].Action != ActionSkipped {
		t.Fatalf("zed action = %q, want %q", results[0].Action, ActionSkipped)
	}
	if results[0].Note != noteUnsupportedProject {
		t.Fatalf("zed note = %q, want %q", results[0].Note, noteUnsupportedProject)
	}
	if results[1].Action != ActionConfigured {
		t.Fatalf("omp action = %q, want %q (a skip must not abort the rest)", results[1].Action, ActionConfigured)
	}
}

func TestConfigureMCPRejectsUnknownAgent(t *testing.T) {
	h := newHarness(t, Config{AgentsMD: true, MCPScope: ScopeUser})

	results := h.service.ConfigureMCP(context.Background(), ScopeUser, []AgentID{"nope"})
	if results[0].Action != ActionFailed {
		t.Fatalf("action = %q, want %q", results[0].Action, ActionFailed)
	}
	if !errors.Is(results[0].Err, core.ErrInvalidInput) {
		t.Fatalf("error = %v, want ErrInvalidInput", results[0].Err)
	}
}

// Catalog order: planning first, then migration.
var (
	planningSkillName  = Skills()[0].Name
	planningSkillBody  = Skills()[0].Content
	migrationSkillName = Skills()[1].Name
	migrationSkillBody = Skills()[1].Content
)

// expectedSkillPaths returns the skill targets setup writes under a root, in
// report order: both skills for the universal layout, then both for Claude.
func expectedSkillPaths(root string) []string {
	var paths []string
	for _, layout := range []string{".agents", ".claude"} {
		for _, skill := range Skills() {
			paths = append(paths, filepath.Join(root, layout, "skills", skill.Name, "SKILL.md"))
		}
	}
	return paths
}

func TestConfigureSkillsWritesBothSkillsAndIsIdempotent(t *testing.T) {
	h := newHarness(t, Config{AgentsMD: true, Skills: true, MCPScope: ScopeUser})

	results := h.service.ConfigureSkills(context.Background(), ScopeUser, []AgentID{AgentOMP, AgentClaude}, nil)
	paths := expectedSkillPaths(h.home)
	skills := Skills()
	if len(results) != len(paths) {
		t.Fatalf("results = %+v, want one per skill file", results)
	}
	for i, result := range results {
		skill := skills[i%len(skills)]
		if result.Kind != KindSkill {
			t.Fatalf("results[%d].Kind = %q, want %q", i, result.Kind, KindSkill)
		}
		if result.Name != skill.Name+" skill" {
			t.Fatalf("results[%d].Name = %q, want %q", i, result.Name, skill.Name+" skill")
		}
		if result.Action != ActionConfigured {
			t.Fatalf("results[%d] = %+v, want configured", i, result)
		}
		if result.Target != paths[i] {
			t.Fatalf("results[%d].Target = %q, want %q", i, result.Target, paths[i])
		}
		if content := string(h.read(t, paths[i])); content != skill.Content {
			t.Fatalf("%s differs from the %s skill", paths[i], skill.Name)
		}
	}
	if _, err := os.Stat(filepath.Join(h.home, ".omp", "agent", "skills")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("omp wrote a private skill directory: %v", err)
	}

	for _, required := range []string{
		"name: " + planningSkillName,
		"independent ownership, persistent visibility, or a separate completion contract",
		"parent relationships",
		"implementation steps",
	} {
		if !strings.Contains(planningSkillBody, required) {
			t.Fatalf("planningSkill lacks %q", required)
		}
	}
	for _, required := range []string{
		"name: " + migrationSkillName,
		"## 1. Inventory the sources",
		"## 5. Port tasks",
		"Legacy ID",
		"Leave the source files in place",
	} {
		if !strings.Contains(migrationSkillBody, required) {
			t.Fatalf("migrationSkill lacks %q", required)
		}
	}

	again := h.service.ConfigureSkills(context.Background(), ScopeUser, []AgentID{AgentOMP}, nil)
	if len(again) != len(skills) {
		t.Fatalf("second results = %+v, want one per skill file", again)
	}
	for i, result := range again {
		if result.Action != ActionAlready {
			t.Fatalf("second results[%d] = %+v, want already configured", i, result)
		}
		if content := string(h.read(t, paths[i])); content != skills[i].Content {
			t.Fatalf("second run changed %s", paths[i])
		}
	}
}

func TestConfigureSkillsDeduplicatesProjectLayouts(t *testing.T) {
	h := newHarness(t, Config{AgentsMD: true, Skills: true, MCPScope: ScopeProject})

	results := h.service.ConfigureSkills(context.Background(), ScopeProject, []AgentID{AgentOMP, AgentClaude, AgentCopilot}, nil)
	paths := expectedSkillPaths(h.root)
	if len(results) != len(paths) {
		t.Fatalf("results = %+v, want one per skill file", results)
	}
	for i, result := range results {
		if result.Action != ActionConfigured {
			t.Fatalf("results[%d] = %+v, want configured", i, result)
		}
		if result.Target != paths[i] {
			t.Fatalf("results[%d].Target = %q, want %q", i, result.Target, paths[i])
		}
		if _, err := os.Stat(paths[i]); err != nil {
			t.Fatalf("stat %s: %v", paths[i], err)
		}
	}
	for _, private := range []string{
		filepath.Join(h.root, ".omp", "skills"),
		filepath.Join(h.root, ".github", "skills"),
	} {
		if _, err := os.Stat(private); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("wrote private skill directory %s: %v", private, err)
		}
	}
}

func TestConfigureSkillsRefreshesOwnedFileAndRejectsUnknownAgent(t *testing.T) {
	h := newHarness(t, Config{AgentsMD: true, Skills: true, MCPScope: ScopeProject})

	path := filepath.Join(h.root, ".agents", "skills", planningSkillName, "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create skill dir: %v", err)
	}
	if err := os.WriteFile(path, []byte("stale content"), 0o644); err != nil {
		t.Fatalf("write stale skill: %v", err)
	}

	result := h.service.ConfigureSkills(context.Background(), ScopeProject, []AgentID{AgentOMP}, nil)
	if len(result) != len(Skills()) {
		t.Fatalf("results = %+v, want one per skill file", result)
	}
	if result[0].Name != planningSkillName+" skill" || result[0].Action != ActionConfigured {
		t.Fatalf("results[0] = %+v, want the planning skill configured on stale content", result[0])
	}
	if content := string(h.read(t, path)); content != planningSkillBody {
		t.Fatalf("stale content was not replaced")
	}
	if result[1].Name != migrationSkillName+" skill" || result[1].Action != ActionConfigured {
		t.Fatalf("results[1] = %+v, want the migration skill configured", result[1])
	}

	failed := h.service.ConfigureSkills(context.Background(), ScopeUser, []AgentID{"nope"}, nil)
	if failed[0].Action != ActionFailed || !errors.Is(failed[0].Err, core.ErrInvalidInput) {
		t.Fatalf("unknown agent = %+v, want ErrInvalidInput", failed[0])
	}
}

func TestConfigureSkillsInstallsOnlySelectedSkills(t *testing.T) {
	h := newHarness(t, Config{AgentsMD: true, Skills: true, MCPScope: ScopeUser})

	results := h.service.ConfigureSkills(context.Background(), ScopeUser, []AgentID{AgentOMP, AgentClaude}, []string{migrationSkillName})
	if len(results) != 2 {
		t.Fatalf("results = %+v, want the migration skill once per layout", results)
	}
	all := expectedSkillPaths(h.home)
	for i, result := range results {
		if result.Name != migrationSkillName+" skill" || result.Action != ActionConfigured {
			t.Fatalf("results[%d] = %+v, want the migration skill configured", i, result)
		}
		if want := all[i*len(Skills())+1]; result.Target != want {
			t.Fatalf("results[%d].Target = %q, want %q", i, result.Target, want)
		}
	}
	for _, layout := range []string{".agents", ".claude"} {
		unselected := filepath.Join(h.home, layout, "skills", planningSkillName, "SKILL.md")
		if _, err := os.Stat(unselected); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unselected skill was written at %s: %v", unselected, err)
		}
	}
}

func TestConfigureSkillsReportsUnknownSkill(t *testing.T) {
	h := newHarness(t, Config{AgentsMD: true, Skills: true, MCPScope: ScopeUser})

	results := h.service.ConfigureSkills(context.Background(), ScopeUser, []AgentID{AgentOMP}, []string{"bogus"})
	if len(results) != 1 {
		t.Fatalf("results = %+v, want one failure", results)
	}
	if results[0].Action != ActionFailed || !errors.Is(results[0].Err, core.ErrInvalidInput) {
		t.Fatalf("results[0] = %+v, want ErrInvalidInput", results[0])
	}
	if _, err := os.Stat(filepath.Join(h.home, ".agents", "skills")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unknown selection wrote a skill directory: %v", err)
	}
}

func TestParseSkillNames(t *testing.T) {
	tests := []struct {
		name    string
		values  []string
		want    []string
		wantErr bool
	}{
		{
			name:   "every skill",
			values: []string{planningSkillName, migrationSkillName},
			want:   []string{planningSkillName, migrationSkillName},
		},
		{
			name:   "catalog order",
			values: []string{migrationSkillName, planningSkillName},
			want:   []string{planningSkillName, migrationSkillName},
		},
		{
			name:   "duplicates collapse",
			values: []string{migrationSkillName, " " + migrationSkillName + " ", migrationSkillName},
			want:   []string{migrationSkillName},
		},
		{name: "unknown name", values: []string{"bogus"}, wantErr: true},
		{name: "known and unknown", values: []string{planningSkillName, "bogus"}, wantErr: true},
		{name: "no values", values: nil, wantErr: true},
		{name: "blank value", values: []string{"  "}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseSkillNames(tt.values)
			if tt.wantErr {
				if !errors.Is(err, core.ErrInvalidInput) {
					t.Fatalf("ParseSkillNames(%v) error = %v, want ErrInvalidInput", tt.values, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseSkillNames(%v) error = %v", tt.values, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseSkillNames(%v) = %v, want %v", tt.values, got, tt.want)
			}
		})
	}
}

func TestCatalogUsesUniversalSkillLayoutExceptClaude(t *testing.T) {
	for _, spec := range catalog {
		want := skillUniversal
		if spec.id == AgentClaude {
			want = skillClaude
		}
		if spec.skills != want {
			t.Fatalf("%s skill layout = %q, want %q", spec.id, spec.skills, want)
		}
	}
}

func TestAddInstructions(t *testing.T) {
	tests := []struct {
		name     string
		existing string
		want     string
	}{
		{
			name: "missing file",
			want: instructionsSection,
		},
		{
			name:     "empty file",
			existing: "",
			want:     instructionsSection,
		},
		{
			name:     "trailing newline",
			existing: "# Repo\n",
			want:     "# Repo\n\n" + instructionsSection,
		},
		{
			name:     "trailing blank line",
			existing: "# Repo\n\n",
			want:     "# Repo\n\n" + instructionsSection,
		},
		{
			name:     "no trailing newline",
			existing: "# Repo",
			want:     "# Repo\n\n" + instructionsSection,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, Config{AgentsMD: true, MCPScope: ScopeUser})
			path := filepath.Join(h.root, instructionsName)
			if tt.existing != "" || tt.name == "empty file" {
				if err := os.WriteFile(path, []byte(tt.existing), 0o644); err != nil {
					t.Fatalf("write %s: %v", path, err)
				}
			}

			result, err := h.service.AddInstructions(context.Background())
			if err != nil {
				t.Fatalf("AddInstructions() error = %v", err)
			}
			if result.Action != ActionConfigured {
				t.Fatalf("action = %q, want %q", result.Action, ActionConfigured)
			}
			if result.Target != path {
				t.Fatalf("target = %q, want %q", result.Target, path)
			}
			if got := string(h.read(t, path)); got != tt.want {
				t.Fatalf("file = %q, want %q", got, tt.want)
			}

			again, err := h.service.AddInstructions(context.Background())
			if err != nil {
				t.Fatalf("second AddInstructions() error = %v", err)
			}
			if again.Action != ActionAlready {
				t.Fatalf("second action = %q, want %q", again.Action, ActionAlready)
			}
			if got := string(h.read(t, path)); got != tt.want {
				t.Fatalf("second run changed the file to %q", got)
			}
		})
	}
}

func TestInstructionsStatusDetectsHandWrittenSection(t *testing.T) {
	tests := []struct {
		name     string
		existing string
		present  bool
	}{
		{name: "hand written heading", existing: "# Repo\n\n## Dyad\n\nCustom notes.\n", present: true},
		{name: "marker", existing: instructionsBegin + "\nwhatever\n", present: true},
		{name: "unrelated", existing: "# Repo\n\n## Other\n", present: false},
		{name: "missing"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, Config{AgentsMD: true, MCPScope: ScopeUser})
			path := filepath.Join(h.root, instructionsName)
			if tt.name != "missing" {
				if err := os.WriteFile(path, []byte(tt.existing), 0o644); err != nil {
					t.Fatalf("write %s: %v", path, err)
				}
			}

			status, err := h.service.InstructionsStatus(context.Background())
			if err != nil {
				t.Fatalf("InstructionsStatus() error = %v", err)
			}
			if status.Path != path {
				t.Fatalf("path = %q, want %q", status.Path, path)
			}
			if status.Present != tt.present {
				t.Fatalf("present = %v, want %v", status.Present, tt.present)
			}

			result, err := h.service.AddInstructions(context.Background())
			if err != nil {
				t.Fatalf("AddInstructions() error = %v", err)
			}
			if tt.present {
				if result.Action != ActionAlready {
					t.Fatalf("action = %q, want %q", result.Action, ActionAlready)
				}
				if got := string(h.read(t, path)); got != tt.existing {
					t.Fatalf("file changed to %q", got)
				}
				return
			}
			if result.Action != ActionConfigured {
				t.Fatalf("action = %q, want %q", result.Action, ActionConfigured)
			}
		})
	}
}

func TestConfigDefaults(t *testing.T) {
	service := NewService(Options{})

	config := service.Config()
	if config.MCPScope != ScopeUser {
		t.Fatalf("MCPScope = %q, want %q", config.MCPScope, ScopeUser)
	}
	if config.Agents == nil {
		t.Fatalf("Agents = nil, want an empty map")
	}
	if len(config.Agents) != 0 {
		t.Fatalf("Agents = %v, want empty", config.Agents)
	}
}
