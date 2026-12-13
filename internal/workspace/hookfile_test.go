package workspace

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/albetnov/dyad/internal/document"
)

func TestValidateFileReportsPerDocumentDiagnosticsWithDigest(t *testing.T) {
	root := newTestRepo(t)
	service := testService(root)
	if _, err := service.Init(context.Background(), root, false); err != nil {
		t.Fatal(err)
	}

	valid, err := service.ValidateFile(context.Background(), root, ".dyad/CONTEXT.md")
	if err != nil {
		t.Fatal(err)
	}
	if valid.Root == "" || valid.Path != ".dyad/CONTEXT.md" || valid.Digest == "" {
		t.Fatalf("unexpected valid-file result: %#v", valid)
	}
	for _, diagnostic := range valid.Diagnostics {
		if diagnostic.Severity == document.SeverityError {
			t.Fatalf("valid CONTEXT.md produced error diagnostic: %#v", diagnostic)
		}
	}

	invalidPath := filepath.Join(root, ".dyad", "tasks", "bad.md")
	if err := os.MkdirAll(filepath.Dir(invalidPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(invalidPath, []byte("---\nschema: dyad/task@1\nid: not-a-uuid\n---\n\n# Bad\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	invalid, err := service.ValidateFile(context.Background(), root, ".dyad/tasks/bad.md")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, diagnostic := range invalid.Diagnostics {
		if diagnostic.Code == "id_invalid" && diagnostic.Severity == document.SeverityError {
			found = true
		}
	}
	if !found {
		t.Fatalf("invalid task diagnostics = %#v, want id_invalid error", invalid.Diagnostics)
	}
}

func TestValidateFileMissingFileErrors(t *testing.T) {
	root := newTestRepo(t)
	service := testService(root)
	if _, err := service.Init(context.Background(), root, false); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ValidateFile(context.Background(), root, ".dyad/tasks/missing.md"); err == nil {
		t.Fatal("missing file validated without error")
	}
}
