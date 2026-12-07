package workspace

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteTaskFileChecksDigestAndReplacesAtomically(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".dyad", "tasks", "task.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	original := []byte("---\nschema: dyad/task@1\nid: 0190a219-7c00-7000-8000-000000000001\ntitle: Example\nstatus: unassigned\n---\n\nBody stays intact.\n")
	if err := os.WriteFile(path, original, 0o640); err != nil {
		t.Fatal(err)
	}
	_, digest, err := ReadTaskFile(context.Background(), root, ".dyad/tasks/task.md")
	if err != nil {
		t.Fatal(err)
	}
	updated := []byte("---\nschema: dyad/task@1\nid: 0190a219-7c00-7000-8000-000000000001\ntitle: Example\nstatus: in_progress\n---\n\nBody stays intact.\n")
	newDigest, err := WriteTaskFile(context.Background(), root, ".dyad/tasks/task.md", digest, updated)
	if err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(written) != string(updated) || newDigest == digest {
		t.Fatalf("guarded replacement mismatch: digest=%s contents=%q", newDigest, written)
	}
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("permissions = %o, want 640", info.Mode().Perm())
	}
	if _, err := WriteTaskFile(context.Background(), root, ".dyad/tasks/task.md", digest, original); !errors.Is(err, ErrDocumentConflict) {
		t.Fatalf("stale digest error = %v, want ErrDocumentConflict", err)
	}
}

func TestWriteTaskFileRejectsSymlinkComponents(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, ".dyad")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := WriteTaskFile(context.Background(), root, ".dyad/tasks/task.md", "digest", []byte("data")); !errors.Is(err, ErrManagedPath) {
		t.Fatalf("symlink path error = %v, want ErrManagedPath", err)
	}
}
