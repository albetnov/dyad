package cli

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestTUICommandDispatches(t *testing.T) {
	called := false
	deps := Deps{
		TUI: func(_ context.Context) error {
			called = true
			return nil
		},
	}

	out, errOut, err := execute(t, deps, "tui")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if out != "" || errOut != "" {
		t.Fatalf("stdout = %q, stderr = %q, want both empty", out, errOut)
	}
	if !called {
		t.Fatal("TUI handler was not called")
	}
}

func TestTUICommandNotConfigured(t *testing.T) {
	_, _, err := execute(t, Deps{}, "tui")
	if err == nil {
		t.Fatal("Execute() error = nil, want error")
	}
	if !strings.Contains(err.Error(), "tui command is not configured") {
		t.Fatalf("Execute() error = %v, want unconfigured message", err)
	}
}

func TestTUICommandErrorPropagates(t *testing.T) {
	deps := Deps{
		TUI: func(_ context.Context) error {
			return errors.New("boom")
		},
	}

	_, _, err := execute(t, deps, "tui")
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Execute() error = %v, want boom", err)
	}
}

func TestRootCommandLaunchesTUI(t *testing.T) {
	called := false
	deps := Deps{
		TUI: func(_ context.Context) error {
			called = true
			return nil
		},
	}

	out, errOut, err := execute(t, deps)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if out != "" || errOut != "" {
		t.Fatalf("stdout = %q, stderr = %q, want both empty", out, errOut)
	}
	if !called {
		t.Fatal("TUI handler was not called for a bare dyad invocation")
	}
}

func TestRootCommandTUIErrorPropagates(t *testing.T) {
	deps := Deps{
		TUI: func(_ context.Context) error {
			return errors.New("boom")
		},
	}

	_, _, err := execute(t, deps)
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Execute() error = %v, want boom", err)
	}
}

func TestRootCommandHelpDoesNotLaunchTUI(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "long help flag", args: []string{"--help"}},
		{name: "short help flag", args: []string{"-h"}},
		{name: "help subcommand", args: []string{"help"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called := false
			deps := Deps{
				TUI: func(_ context.Context) error {
					called = true
					return nil
				},
			}

			out, errOut, err := execute(t, deps, tt.args...)
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if called {
				t.Fatal("TUI handler was called for a help invocation")
			}
			if !strings.Contains(out, "register") {
				t.Fatalf("stdout = %q, want command list", out)
			}
			if errOut != "" {
				t.Fatalf("stderr = %q, want empty", errOut)
			}
		})
	}
}

func TestRootCommandRequiresTUIConfiguration(t *testing.T) {
	_, _, err := execute(t, Deps{})
	if err == nil || !strings.Contains(err.Error(), "tui command is not configured") {
		t.Fatalf("Execute() error = %v, want unconfigured message", err)
	}
}
