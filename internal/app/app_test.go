package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/project"
)

func TestRunRegisterEndToEnd(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)

	repoRoot := t.TempDir()
	if err := os.Mkdir(filepath.Join(repoRoot, ".git"), 0o755); err != nil {
		t.Fatalf("create .git directory: %v", err)
	}
	t.Chdir(repoRoot)

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if err := application.Run(context.Background(), []string{"register"}); err != nil {
		t.Fatalf("Run() error = %v, stderr = %q", err, errOut.String())
	}

	normalized, err := project.NormalizePath(repoRoot)
	if err != nil {
		t.Fatalf("NormalizePath() error = %v", err)
	}
	if !strings.Contains(out.String(), normalized) {
		t.Fatalf("stdout = %q, want root path %q", out.String(), normalized)
	}

	dbPath := filepath.Join(configRoot, "dyad", "dyad.db")
	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("database file not created: %v", err)
	}

	out.Reset()
	if err := application.Run(context.Background(), []string{"register", "--json"}); err != nil {
		t.Fatalf("second Run() error = %v", err)
	}
	if !strings.Contains(out.String(), `"id":"PROJ-1"`) {
		t.Fatalf("second stdout = %q, want PROJ-1", out.String())
	}
}

func TestHelpDoesNotCreateDatabase(t *testing.T) {
	configRoot := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configRoot)

	var out, errOut bytes.Buffer
	application, err := New(&out, &errOut)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if err := application.Run(context.Background(), []string{"--help"}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	dbPath := filepath.Join(configRoot, "dyad", "dyad.db")
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("database file exists after --help: %v", err)
	}
}
