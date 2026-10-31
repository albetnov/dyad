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
