package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindRootGitDirectory(t *testing.T) {
	root := makeGitRepository(t)
	nested := filepath.Join(root, "internal", "task")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("create nested directory: %v", err)
	}

	got, err := FindRoot(nested)
	if err != nil {
		t.Fatalf("FindRoot() error = %v", err)
	}
	if got != root {
		t.Fatalf("FindRoot() = %q, want %q", got, root)
	}
}

func TestFindRootGitFile(t *testing.T) {
	root := t.TempDir()
	normalized, err := NormalizePath(root)
	if err != nil {
		t.Fatalf("NormalizePath() error = %v", err)
	}
	gitDir := filepath.Join(root, "git-dir")
	if err := os.Mkdir(gitDir, 0o755); err != nil {
		t.Fatalf("create git metadata directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0o600); err != nil {
		t.Fatalf("write git HEAD: %v", err)
	}
	if err := os.WriteFile(filepath.Join(normalized, ".git"), []byte("gitdir: git-dir\n"), 0o600); err != nil {
		t.Fatalf("write .git file: %v", err)
	}

	got, err := FindRoot(normalized)
	if err != nil {
		t.Fatalf("FindRoot() error = %v", err)
	}
	if got != normalized {
		t.Fatalf("FindRoot() = %q, want %q", got, normalized)
	}
}

func TestFindRootOutsideGit(t *testing.T) {
	root := t.TempDir()
	normalized, err := NormalizePath(root)
	if err != nil {
		t.Fatalf("NormalizePath() error = %v", err)
	}

	got, err := FindRoot(normalized)
	if err != nil {
		t.Fatalf("FindRoot() error = %v", err)
	}
	if got != normalized {
		t.Fatalf("FindRoot() = %q, want %q", got, normalized)
	}
}

func TestNormalizePathFileUsesDirectory(t *testing.T) {
	root := t.TempDir()
	normalized, err := NormalizePath(root)
	if err != nil {
		t.Fatalf("NormalizePath() error = %v", err)
	}
	path := filepath.Join(normalized, "file.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}

	got, err := NormalizePath(path)
	if err != nil {
		t.Fatalf("NormalizePath() error = %v", err)
	}
	if got != normalized {
		t.Fatalf("NormalizePath() = %q, want %q", got, normalized)
	}
}

func TestNormalizePathSymlink(t *testing.T) {
	root := t.TempDir()
	normalized, err := NormalizePath(root)
	if err != nil {
		t.Fatalf("NormalizePath() error = %v", err)
	}

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(normalized, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	got, err := NormalizePath(link)
	if err != nil {
		t.Fatalf("NormalizePath() error = %v", err)
	}
	if got != normalized {
		t.Fatalf("NormalizePath() = %q, want %q", got, normalized)
	}
}
