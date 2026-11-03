package cli

import (
	"context"
	"errors"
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
