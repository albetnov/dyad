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

	if deps.Resolve.Task == nil {
		deps.Resolve.Task = func(_ context.Context, number core.TaskNumber) (core.TaskID, error) {
			return core.TaskID(number), nil
		}
	}
	if deps.Resolve.Decision == nil {
		deps.Resolve.Decision = func(_ context.Context, number core.DecisionNumber) (core.DecisionID, error) {
			return core.DecisionID(number), nil
		}
	}
	if deps.Resolve.Question == nil {
		deps.Resolve.Question = func(_ context.Context, number core.QuestionNumber) (core.QuestionID, error) {
			return core.QuestionID(number), nil
		}
	}
	if deps.Resolve.Release == nil {
		deps.Resolve.Release = func(_ context.Context, number core.ReleaseNumber) (core.ReleaseID, error) {
			return core.ReleaseID(number), nil
		}
	}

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

func TestServeCommandIsOptInAndPassesListenAddress(t *testing.T) {
	if _, _, err := execute(t, Deps{}, "serve"); err == nil {
		t.Fatal("default command tree unexpectedly includes serve")
	}
	var address string
	_, _, err := execute(t, Deps{WebServe: func(_ context.Context, listen string) error { address = listen; return nil }}, "serve", "--listen", "127.0.0.1:9000")
	if err != nil {
		t.Fatalf("serve: %v", err)
	}
	if address != "127.0.0.1:9000" {
		t.Fatalf("listen = %q", address)
	}
}

func TestServePortOverridesDefaultAndListenPorts(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{name: "default host", args: []string{"serve", "--port", "9000"}, want: "0.0.0.0:9000"},
		{name: "custom listen host", args: []string{"serve", "--listen", "127.0.0.1:8000", "--port", "9000"}, want: "127.0.0.1:9000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var address string
			_, _, err := execute(t, Deps{WebServe: func(_ context.Context, listen string) error { address = listen; return nil }}, tc.args...)
			if err != nil {
				t.Fatalf("serve: %v", err)
			}
			if address != tc.want {
				t.Fatalf("listen = %q, want %q", address, tc.want)
			}
		})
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

func TestMCPUsesDefaultContractAndIgnoresVersionFlag(t *testing.T) {
	started := false
	deps := Deps{MCP: func(context.Context) error { started = true; return nil }}
	if _, _, err := execute(t, deps, "mcp"); err != nil {
		t.Fatal(err)
	}
	if !started {
		t.Fatal("MCP server did not start")
	}
	started = false
	if _, _, err := execute(t, deps, "mcp", "--api-version=1"); err != nil {
		t.Fatal(err)
	}
	if !started {
		t.Fatal("MCP server did not start with ignored version flag")
	}
}

func TestUninstallCommand(t *testing.T) {
	tests := []struct {
		name             string
		args             []string
		input            string
		wantCalled       bool
		wantOptions      UninstallOptions
		wantBinaryPrompt bool
		wantConfigPrompt bool
		wantOut          string
		wantErrOut       string
	}{
		{
			name:             "binary and config confirmed",
			args:             []string{"--uninstall"},
			input:            "y\ny\n",
			wantCalled:       true,
			wantOptions:      UninstallOptions{RemoveBinary: true, ClearConfig: true},
			wantBinaryPrompt: true,
			wantConfigPrompt: true,
			wantOut:          "Dyad uninstalled.\n",
		},
		{
			name:             "binary confirmed config declined",
			args:             []string{"--uninstall"},
			input:            "y\nn\n",
			wantCalled:       true,
			wantOptions:      UninstallOptions{RemoveBinary: true, ClearConfig: false},
			wantBinaryPrompt: true,
			wantConfigPrompt: true,
			wantOut:          "Dyad binary removed; config retained.\n",
		},
		{
			name:             "binary cancelled",
			args:             []string{"--uninstall"},
			input:            "n\n",
			wantBinaryPrompt: true,
			wantErrOut:       "Uninstall cancelled.",
		},
		{
			name:             "clear skips config prompt",
			args:             []string{"--uninstall", "--clear"},
			input:            "y\n",
			wantCalled:       true,
			wantOptions:      UninstallOptions{RemoveBinary: true, ClearConfig: true},
			wantBinaryPrompt: true,
			wantOut:          "Dyad uninstalled.\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			var gotOptions UninstallOptions
			deps := Deps{
				In: strings.NewReader(tt.input),
				Uninstall: func(_ context.Context, options UninstallOptions) error {
					called = true
					gotOptions = options
					return nil
				},
			}

			out, errOut, err := execute(t, deps, tt.args...)
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if called != tt.wantCalled {
				t.Fatalf("Uninstall called = %v, want %v", called, tt.wantCalled)
			}
			if gotOptions != tt.wantOptions {
				t.Fatalf("Uninstall options = %+v, want %+v", gotOptions, tt.wantOptions)
			}
			if out != tt.wantOut {
				t.Fatalf("stdout = %q, want %q", out, tt.wantOut)
			}
			if strings.Contains(errOut, "Remove the Dyad binary?") != tt.wantBinaryPrompt {
				t.Fatalf("stderr = %q, want binary prompt = %v", errOut, tt.wantBinaryPrompt)
			}
			if strings.Contains(errOut, "Delete all local Dyad config") != tt.wantConfigPrompt {
				t.Fatalf("stderr = %q, want config prompt = %v", errOut, tt.wantConfigPrompt)
			}
			if tt.wantErrOut != "" && !strings.Contains(errOut, tt.wantErrOut) {
				t.Fatalf("stderr = %q, want %q", errOut, tt.wantErrOut)
			}
		})
	}
}

func TestUninstallClearRequiresUninstall(t *testing.T) {
	_, _, err := execute(t, Deps{In: strings.NewReader("")}, "--clear")
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Execute() error = %v, want ErrInvalidInput", err)
	}
}

func TestUninstallRejectsSubcommand(t *testing.T) {
	called := false
	deps := Deps{
		In: strings.NewReader("y\n"),
		Uninstall: func(_ context.Context, _ UninstallOptions) error {
			called = true
			return nil
		},
	}

	_, _, err := execute(t, deps, "--uninstall", "task", "list")
	if err == nil {
		t.Fatal("Execute() error = nil, want error")
	}
	if called {
		t.Fatal("Uninstall was called with a subcommand")
	}
}

func TestUninstallErrorPropagates(t *testing.T) {
	deps := Deps{
		In: strings.NewReader("y\n"),
		Uninstall: func(_ context.Context, _ UninstallOptions) error {
			return errors.New("uninstall failed")
		},
	}

	_, _, err := execute(t, deps, "--uninstall", "--clear")
	if err == nil || !strings.Contains(err.Error(), "uninstall failed") {
		t.Fatalf("Execute() error = %v, want uninstall failed", err)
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
