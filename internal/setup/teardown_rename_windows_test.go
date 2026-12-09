//go:build windows

package setup

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsQuarantineRenameIsHandleRelativeAndNoReplace(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "source")
	if err := os.Mkdir(source, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "reviewed"), []byte("reviewed"), 0o600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(root, "occupied")
	if err := os.Mkdir(destination, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destination, "keep"), []byte("collision"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := renameTeardownNoReplace(root, "source", "occupied", rootInfo); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("existing destination was replaced or returned an unexpected error: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(destination, "keep")); err != nil || string(data) != "collision" {
		t.Fatalf("collision destination changed: %q err=%v", data, err)
	}
	if err := renameTeardownNoReplace(root, "source", "moved", rootInfo); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(source); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("source remains after successful rename: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "moved", "reviewed")); err != nil || string(data) != "reviewed" {
		t.Fatalf("reviewed directory not moved intact: %q err=%v", data, err)
	}
}

func TestWindowsQuarantineRenameRejectsReparseParent(t *testing.T) {
	root := t.TempDir()
	rootInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.Mkdir(filepath.Join(outside, "source"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "source", "sentinel"), []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "redirect")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("directory symlink creation is unavailable: %v", err)
	}
	err = renameTeardownNoReplace(root, filepath.Join("redirect", "source"), filepath.Join("redirect", "moved"), rootInfo)
	if err == nil {
		t.Fatal("accepted a reparse-point parent component")
	}
	if data, err := os.ReadFile(filepath.Join(outside, "source", "sentinel")); err != nil || string(data) != "outside" {
		t.Fatalf("reparse target changed: %q err=%v", data, err)
	}
}
