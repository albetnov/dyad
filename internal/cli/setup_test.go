package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/setup"
)

func TestSetupCommandFlags(t *testing.T) {
	out, _, err := execute(t, Deps{Setup: func(context.Context, SetupOptions) error { return nil }}, "setup", "--help")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	for _, flag := range []string{"--yes", "--json", "--no-mcp", "--no-agents-md", "--no-skills", "--skills", "--scope"} {
		if !strings.Contains(out, flag) {
			t.Fatalf("help output missing %s:\n%s", flag, out)
		}
	}
}

func TestSetupActionCommandsPassOptions(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want SetupOptions
	}{
		{
			name: "mcp",
			args: []string{"setup", "mcp", "--yes", "--json", "--scope", "project"},
			want: SetupOptions{Action: "mcp", Yes: true, JSON: true, Scope: "project"},
		},
		{
			name: "skills",
			args: []string{"setup", "skills", "--yes", "--skills", "dyad-migration", "--scope", "user"},
			want: SetupOptions{Action: "skills", Yes: true, Skills: []string{"dyad-migration"}, Scope: "user"},
		},
		{
			name: "agents-md",
			args: []string{"setup", "agents-md", "--yes", "--json"},
			want: SetupOptions{Action: "agents-md", Yes: true, JSON: true},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var got SetupOptions
			deps := Deps{Setup: func(_ context.Context, options SetupOptions) error {
				got = options
				return nil
			}}
			_, _, err := execute(t, deps, test.args...)
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("options = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestSetupActionCommandsRejectIrrelevantFlags(t *testing.T) {
	deps := Deps{Setup: func(context.Context, SetupOptions) error { return nil }}
	for _, args := range [][]string{
		{"setup", "mcp", "--skills", "dyad-planning"},
		{"setup", "skills", "--no-mcp"},
		{"setup", "agents-md", "--scope", "project"},
	} {
		_, _, err := execute(t, deps, args...)
		if err == nil {
			t.Fatalf("Execute(%v) error = nil, want unsupported flag", args)
		}
	}
}

func TestRunSetupFocusedActionsDoNotRunOtherSteps(t *testing.T) {
	tests := []struct {
		name      string
		action    string
		wantMCP   bool
		wantSkill bool
		wantMD    bool
	}{
		{name: "mcp", action: "mcp", wantMCP: true},
		{name: "skills", action: "skills", wantSkill: true},
		{name: "agents-md", action: "agents-md", wantMD: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			home := t.TempDir()
			service := setup.NewService(setup.Options{
				ProjectRoot:   root,
				Config:        setup.Config{AgentsMD: true, Skills: true, MCPScope: setup.ScopeUser},
				ServerCommand: "/usr/local/bin/dyad",
				LookPath: func(name string) (string, error) {
					if name == "omp" {
						return "/usr/bin/omp", nil
					}
					return "", errors.New("not found")
				},
				HomeDir: func() (string, error) { return home, nil },
			})
			var out, errOut strings.Builder
			err := RunSetup(context.Background(), SetupDeps{
				Service: service,
				In:      strings.NewReader(""),
				Out:     &out,
				Err:     &errOut,
			}, SetupOptions{Action: test.action, Yes: true, Scope: "user"})
			if err != nil {
				t.Fatalf("RunSetup() error = %v", err)
			}
			mcpPath := filepath.Join(home, ".omp", "agent", "mcp.json")
			skillPath := filepath.Join(home, ".agents", "skills", "dyad-planning", "SKILL.md")
			instructionsPath := filepath.Join(root, "AGENTS.md")
			assertExists(t, mcpPath, test.wantMCP)
			assertExists(t, skillPath, test.wantSkill)
			assertExists(t, instructionsPath, test.wantMD)
		})
	}
}

func assertExists(t *testing.T, path string, want bool) {
	t.Helper()
	_, err := os.Stat(path)
	if want && err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if !want && !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stat %s error = %v, want not exist", path, err)
	}
}

func TestSetupCommandRequiresHandler(t *testing.T) {
	_, _, err := execute(t, Deps{}, "setup", "--yes")
	if err == nil {
		t.Fatalf("Execute() error = nil, want a configuration failure")
	}
}

func TestSetupCommandRejectsUnknownScope(t *testing.T) {
	called := false
	deps := Deps{Setup: func(context.Context, SetupOptions) error {
		called = true
		return nil
	}}

	_, _, err := execute(t, deps, "setup", "--yes", "--scope", "bogus")
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Execute() error = %v, want ErrInvalidInput", err)
	}
	if called {
		t.Fatalf("Setup handler ran despite invalid input")
	}
}

func TestSetupCommandPassesOptions(t *testing.T) {
	var got SetupOptions
	deps := Deps{Setup: func(_ context.Context, options SetupOptions) error {
		got = options
		return nil
	}}

	_, _, err := execute(t, deps, "setup", "--yes", "--json", "--no-mcp", "--no-agents-md", "--skills", "dyad-migration,dyad-planning", "--scope", "project")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	want := SetupOptions{
		Yes:        true,
		JSON:       true,
		NoMCP:      true,
		NoAgentsMD: true,
		Skills:     []string{"dyad-planning", "dyad-migration"},
		Scope:      "project",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("options = %+v, want %+v", got, want)
	}
}

func TestSetupCommandRejectsUnknownSkill(t *testing.T) {
	called := false
	deps := Deps{Setup: func(context.Context, SetupOptions) error {
		called = true
		return nil
	}}

	for _, args := range [][]string{
		{"setup", "--yes", "--skills", "bogus"},
		{"setup", "--yes", "--skills", ""},
		{"setup", "--yes", "--no-skills", "--skills", "dyad-planning"},
	} {
		_, _, err := execute(t, deps, args...)
		if !errors.Is(err, core.ErrInvalidInput) && !strings.Contains(errText(err), "no-skills") {
			t.Fatalf("Execute(%v) error = %v, want invalid input", args, err)
		}
	}
	if called {
		t.Fatalf("Setup handler ran despite invalid input")
	}
}

func TestRunSetupRequiresTerminalWithoutYes(t *testing.T) {
	service := setup.NewService(setup.Options{})
	var out, errOut strings.Builder

	err := RunSetup(context.Background(), SetupDeps{
		Service: service,
		In:      strings.NewReader(""),
		Out:     &out,
		Err:     &errOut,
	}, SetupOptions{})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("RunSetup() error = %v, want ErrInvalidInput", err)
	}
	if !strings.Contains(err.Error(), "requires a terminal") {
		t.Fatalf("error = %q, want a terminal hint", err.Error())
	}
}
