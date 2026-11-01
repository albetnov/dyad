package cli

import (
	"context"
	"errors"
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
	for _, flag := range []string{"--yes", "--json", "--no-mcp", "--no-agents-md", "--no-skills", "--scope"} {
		if !strings.Contains(out, flag) {
			t.Fatalf("help output missing %s:\n%s", flag, out)
		}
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

	_, _, err := execute(t, deps, "setup", "--yes", "--json", "--no-mcp", "--no-agents-md", "--no-skills", "--scope", "project")
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	want := SetupOptions{Yes: true, JSON: true, NoMCP: true, NoAgentsMD: true, NoSkills: true, Scope: "project"}
	if got != want {
		t.Fatalf("options = %+v, want %+v", got, want)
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
