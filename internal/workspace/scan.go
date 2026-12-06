package workspace

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/document"
	"github.com/google/uuid"
)

func parseManifest(raw []byte) (manifest, []document.Diagnostic) {
	fields, lines, diagnostics := document.ParseYAMLMapping(".dyad/manifest.yaml", raw)
	if hasErrors(diagnostics) {
		return manifest{}, diagnostics
	}
	for field := range fields {
		if field != "schema" && field != "id" && field != "created_at" {
			diagnostics = append(diagnostics, document.Diagnostic{Code: "manifest_field_invalid", Severity: document.SeverityError, Path: ".dyad/manifest.yaml", Line: lines[field], Field: field, Message: fmt.Sprintf("unsupported workspace manifest field %q", field), Remediation: "Remove the field or use a schema version that defines it."})
		}
	}
	if fields["schema"] != "dyad/workspace@1" {
		diagnostics = append(diagnostics, document.Diagnostic{Code: "schema_unsupported", Severity: document.SeverityError, Path: ".dyad/manifest.yaml", Line: lines["schema"], Field: "schema", Message: fmt.Sprintf("unsupported workspace schema %q", fields["schema"]), Remediation: "Use schema dyad/workspace@1."})
	}
	id, _ := fields["id"].(string)
	parsedID, idErr := uuid.Parse(id)
	if idErr != nil || parsedID.Version() != 7 || parsedID.String() != id {
		diagnostics = append(diagnostics, document.Diagnostic{Code: "id_invalid", Severity: document.SeverityError, Path: ".dyad/manifest.yaml", Line: lines["id"], Field: "id", Message: "workspace id must be a canonical lowercase UUIDv7", Remediation: "Create a new workspace UUIDv7; do not use a path or host identity."})
	}
	created, ok := fields["created_at"].(string)
	if !ok || !strings.HasSuffix(created, "Z") {
		diagnostics = append(diagnostics, document.Diagnostic{Code: "field_type", Severity: document.SeverityError, Path: ".dyad/manifest.yaml", Line: lines["created_at"], Field: "created_at", Message: "created_at must be a quoted RFC 3339 UTC string ending in Z", Remediation: "Use a quoted timestamp such as `2026-12-06T00:00:00Z`."})
	} else if _, err := time.Parse(time.RFC3339, created); err != nil {
		diagnostics = append(diagnostics, document.Diagnostic{Code: "field_type", Severity: document.SeverityError, Path: ".dyad/manifest.yaml", Line: lines["created_at"], Field: "created_at", Message: "created_at is not a valid RFC 3339 timestamp", Remediation: "Use a valid quoted RFC 3339 UTC timestamp ending in Z."})
	}
	for _, field := range []string{"schema", "id", "created_at"} {
		if _, exists := fields[field]; !exists {
			diagnostics = append(diagnostics, document.Diagnostic{Code: "field_required", Severity: document.SeverityError, Path: ".dyad/manifest.yaml", Line: lines[field], Field: field, Message: fmt.Sprintf("required field %q is missing", field), Remediation: "Add the field using the dyad/workspace@1 schema."})
		}
	}
	return manifest{ID: id}, diagnostics
}

type manifest struct {
	ID string
}

func readRegular(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	current, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if current.Mode()&os.ModeSymlink != 0 || !current.Mode().IsRegular() || !os.SameFile(opened, current) {
		return nil, fmt.Errorf("%s changed while opening; refusing to follow it", path)
	}
	return io.ReadAll(file)
}

func scanDocuments(root string) ([]document.Document, []document.Diagnostic) {
	base := filepath.Join(root, ".dyad")
	paths := make([]string, 0)
	var diagnostics []document.Diagnostic
	for _, path := range []string{".dyad/PROJECT.md", ".dyad/CONTEXT.md"} {
		abs := filepath.Join(root, filepath.FromSlash(path))
		if _, err := os.Lstat(abs); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				diagnostics = append(diagnostics, document.Diagnostic{Code: "workspace_missing", Severity: document.SeverityError, Path: path, Message: "required workspace document is missing", Remediation: "Restore the document from Git or create it with the dyad/project@1 or dyad/context@1 schema."})
			} else {
				diagnostics = append(diagnostics, diagForRead(path, err))
			}
			continue
		}
		paths = append(paths, path)
	}

	for _, relDir := range []string{"tasks", "decisions", "questions", "releases", "contexts"} {
		dir := filepath.Join(base, relDir)
		if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			diagnostics = append(diagnostics, diagForRead(".dyad/"+relDir, err))
			continue
		}
		walkErr := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				diagnostics = append(diagnostics, diagForRead(cleanRelativePath(mustRel(root, path)), err))
				return nil
			}
			if entry.Type()&os.ModeSymlink != 0 {
				diagnostics = append(diagnostics, document.Diagnostic{Code: "filesystem_unavailable", Severity: document.SeverityError, Path: cleanRelativePath(mustRel(root, path)), Message: "managed document trees cannot contain symlinks", Remediation: "Replace the symlink with a regular file or directory."})
				if entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
				return nil
			}
			paths = append(paths, cleanRelativePath(mustRel(root, path)))
			return nil
		})
		if walkErr != nil {
			diagnostics = append(diagnostics, diagForRead(".dyad/"+relDir, walkErr))
		}
	}
	sort.Strings(paths)
	docs := make([]document.Document, 0, len(paths))
	for _, rel := range paths {
		raw, err := readRegular(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			diagnostics = append(diagnostics, diagForRead(rel, err))
			continue
		}
		doc, docDiagnostics := document.ParseMarkdown(rel, raw)
		diagnostics = append(diagnostics, docDiagnostics...)
		if hasErrors(docDiagnostics) {
			continue
		}
		if !pathKindAllowed(rel, doc.Kind) {
			diagnostics = append(diagnostics, document.Diagnostic{Code: "document_location_invalid", Severity: document.SeverityError, Path: rel, Message: fmt.Sprintf("%s documents are not allowed at this location", doc.Kind), Remediation: "Move the document to its schema-defined directory without changing its UUIDv7 identity."})
			continue
		}
		docs = append(docs, doc)
	}
	return docs, diagnostics
}

func pathKindAllowed(rel string, kind document.Kind) bool {
	switch {
	case rel == ".dyad/PROJECT.md":
		return kind == document.KindProject
	case rel == ".dyad/CONTEXT.md":
		return kind == document.KindContext
	case strings.HasPrefix(rel, ".dyad/contexts/"):
		return kind == document.KindContext
	case strings.HasPrefix(rel, ".dyad/tasks/"):
		return kind == document.KindTask
	case strings.HasPrefix(rel, ".dyad/decisions/"):
		return kind == document.KindDecision
	case strings.HasPrefix(rel, ".dyad/questions/"):
		return kind == document.KindQuestion
	case strings.HasPrefix(rel, ".dyad/releases/"):
		return kind == document.KindRelease
	default:
		return false
	}
}

func mustRel(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return rel
}
