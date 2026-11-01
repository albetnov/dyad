package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePaths(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)

	paths, err := ResolvePaths()
	if err != nil {
		t.Fatalf("ResolvePaths() error = %v", err)
	}

	wantConfigDir := filepath.Join(root, "dyad")
	if paths.ConfigDir != wantConfigDir {
		t.Fatalf("ConfigDir = %q, want %q", paths.ConfigDir, wantConfigDir)
	}
	if paths.DBPath != filepath.Join(wantConfigDir, "dyad.db") {
		t.Fatalf("DBPath = %q, want %q", paths.DBPath, filepath.Join(wantConfigDir, "dyad.db"))
	}
	if paths.AttachmentsDir != filepath.Join(wantConfigDir, "attachments") {
		t.Fatalf("AttachmentsDir = %q, want %q", paths.AttachmentsDir, filepath.Join(wantConfigDir, "attachments"))
	}
	if paths.ExportsDir != filepath.Join(wantConfigDir, "exports") {
		t.Fatalf("ExportsDir = %q, want %q", paths.ExportsDir, filepath.Join(wantConfigDir, "exports"))
	}
}

func TestPathsEnsure(t *testing.T) {
	root := t.TempDir()
	paths := Paths{ConfigDir: filepath.Join(root, "dyad")}

	if err := paths.Ensure(); err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}

	info, err := os.Stat(paths.ConfigDir)
	if err != nil {
		t.Fatalf("stat config dir: %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("config path is not a directory")
	}
}
