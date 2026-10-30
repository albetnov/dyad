package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
)

func execute(t *testing.T, deps Deps, args ...string) (string, string, error) {
	t.Helper()

	var out, errOut bytes.Buffer
	deps.Out = &out
	deps.Err = &errOut

	root := NewRootCommand(deps)
	root.SetArgs(args)
	err := root.ExecuteContext(context.Background())
	return out.String(), errOut.String(), err
}

func TestRegisterCommandJSON(t *testing.T) {
	var got project.RegisterInput
	deps := Deps{
		Register: func(_ context.Context, input project.RegisterInput) (project.Project, error) {
			got = input
			return project.Project{
				ID:       core.ProjectID(1),
				Name:     "Dyad",
				RootPath: "/tmp/dyad",
			}, nil
		},
	}

	out, errOut, err := execute(t, deps, "register", "--name", "Dyad", "--json")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if errOut != "" {
		t.Fatalf("stderr = %q, want empty", errOut)
	}
	if got.Name != "Dyad" {
		t.Fatalf("Register name = %q, want Dyad", got.Name)
	}

	var output projectOutput
	if err := json.Unmarshal([]byte(out), &output); err != nil {
		t.Fatalf("decode JSON output %q: %v", out, err)
	}
	if output.ID != "PROJ-1" || output.Name != "Dyad" || output.RootPath != "/tmp/dyad" {
		t.Fatalf("JSON output = %+v", output)
	}
}

func TestRegisterCommandText(t *testing.T) {
	deps := Deps{
		Register: func(_ context.Context, _ project.RegisterInput) (project.Project, error) {
			return project.Project{
				ID:       core.ProjectID(2),
				Name:     "Dyad",
				RootPath: "/tmp/dyad",
			}, nil
		},
	}

	out, errOut, err := execute(t, deps, "register")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if errOut != "" {
		t.Fatalf("stderr = %q, want empty", errOut)
	}
	if !strings.Contains(out, "Registered Dyad (PROJ-2) at /tmp/dyad") {
		t.Fatalf("stdout = %q", out)
	}
}

func TestHelpDoesNotRegister(t *testing.T) {
	called := false
	deps := Deps{
		Register: func(_ context.Context, _ project.RegisterInput) (project.Project, error) {
			called = true
			return project.Project{}, nil
		},
	}

	out, _, err := execute(t, deps, "--help")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if called {
		t.Fatal("register was called for --help")
	}
	if !strings.Contains(out, "register") {
		t.Fatalf("help output = %q, want register command", out)
	}
}

func TestMCPCommandDispatches(t *testing.T) {
	called := false
	deps := Deps{
		MCP: func(_ context.Context) error {
			called = true
			return nil
		},
	}

	out, errOut, err := execute(t, deps, "mcp")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !called {
		t.Fatal("MCP handler was not called")
	}
	if out != "" {
		t.Fatalf("stdout = %q, want empty", out)
	}
	if errOut != "" {
		t.Fatalf("stderr = %q, want empty", errOut)
	}
}

func TestMCPCommandErrorPropagates(t *testing.T) {
	deps := Deps{
		MCP: func(_ context.Context) error {
			return errors.New("mcp failed")
		},
	}

	_, _, err := execute(t, deps, "mcp")
	if err == nil {
		t.Fatal("Execute() error = nil, want error")
	}
	if !strings.Contains(err.Error(), "mcp failed") {
		t.Fatalf("Execute() error = %v", err)
	}
}

func TestRegisterErrorPropagates(t *testing.T) {
	deps := Deps{
		Register: func(_ context.Context, _ project.RegisterInput) (project.Project, error) {
			return project.Project{}, errors.New("boom")
		},
	}

	_, _, err := execute(t, deps, "register")
	if err == nil {
		t.Fatal("Execute() error = nil, want error")
	}
	if !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Execute() error = %v, want boom", err)
	}
}
