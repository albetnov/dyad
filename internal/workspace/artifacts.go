package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/albetnov/dyad/internal/document"
)

const maxIndexedArtifactBytes = 16 << 20

// MaxDurableArtifactBytes is the DEC-133 ceiling for durable, Git-tracked
// artifacts in the first preview: 1 MiB. Larger files stay local-only under
// .dyad/local/; a durable reference over the limit validates with a warning.
const MaxDurableArtifactBytes = 1 << 20

// ArtifactFile is an explicitly promoted durable text artifact suitable for
// the disposable full-text index. Local and binary artifacts are excluded.
type ArtifactFile struct {
	Path       string
	Digest     string
	Size       int64
	ModifiedAt time.Time
	Text       string
}

// artifactRefPaths collects cleaned artifact reference paths from docs for
// ignore-check prefetching; over-approximation is fine because verdicts are
// re-derived per reference from the cache.
func artifactRefPaths(docs []document.Document) []string {
	var paths []string
	for _, doc := range docs {
		refs, ok := doc.Fields["artifact_refs"].([]any)
		if !ok {
			continue
		}
		for _, rawRef := range refs {
			ref, ok := rawRef.(map[string]any)
			if !ok {
				continue
			}
			if name, _ := ref["path"].(string); name != "" {
				paths = append(paths, path.Clean(name))
			}
		}
	}
	return paths
}

func (s *Service) validateArtifacts(ctx context.Context, root string, docs []document.Document, checker *ignoreChecker) []document.Diagnostic {
	var diagnostics []document.Diagnostic
	regularCache := map[string]error{}
	hashCache := map[string]error{}
	regular := func(absolute string) error {
		if err, seen := regularCache[absolute]; seen {
			return err
		}
		err := regularWorkspaceFile(root, absolute)
		regularCache[absolute] = err
		return err
	}
	verifyHash := func(absolute, expected string) error {
		key := absolute + "\x00" + expected
		if err, seen := hashCache[key]; seen {
			return err
		}
		err := verifyArtifactHash(absolute, expected)
		hashCache[key] = err
		return err
	}
	for _, doc := range docs {
		refs, ok := doc.Fields["artifact_refs"].([]any)
		if !ok {
			continue
		}
		for _, rawRef := range refs {
			ref, ok := rawRef.(map[string]any)
			if !ok {
				continue
			}
			name, _ := ref["path"].(string)
			visibility, _ := ref["visibility"].(string)
			clean := path.Clean(name)
			if name == "" || path.IsAbs(name) || workspaceWindowsDrivePath(name) || workspaceContainsParentSegment(name) || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(name, "\\") {
				continue // The document parser already reports the unsafe path.
			}
			local := visibility == "local"
			if local && clean != ".dyad/local" && !strings.HasPrefix(clean, ".dyad/local/") {
				continue // The document parser already reports the location error.
			}
			if !local && (clean == ".dyad/local" || strings.HasPrefix(clean, ".dyad/local/")) {
				diagnostics = append(diagnostics, artifactDiag(doc, "path_scope_invalid", fmt.Sprintf("local artifact %q is marked durable", name), "Mark it local or promote it into a durable project path."))
				continue
			}
			absolute := filepath.Join(root, filepath.FromSlash(clean))
			if err := regular(absolute); err != nil {
				code := "artifact_missing"
				message := fmt.Sprintf("artifact %q is missing or is not a regular file", name)
				if !os.IsNotExist(err) {
					code = "filesystem_unavailable"
					message = fmt.Sprintf("artifact %q cannot be safely read: %v", name, err)
				}
				diagnostics = append(diagnostics, artifactDiag(doc, code, message, "Restore the file or remove the stale artifact reference."))
				continue
			}
			if local {
				ignored, err := checker.IsIgnored(ctx, clean)
				if err != nil {
					diagnostics = append(diagnostics, artifactDiag(doc, "filesystem_unavailable", fmt.Sprintf("could not verify local artifact privacy for %q: %v", name, err), "Restore Git access and retry validation."))
				} else if !ignored {
					diagnostics = append(diagnostics, artifactDiag(doc, "artifact_private_not_ignored", fmt.Sprintf("local artifact %q is not ignored by Git", name), "Restore the .dyad/local ignore rule or move the file to a durable project path."))
				}
				if expected, ok := ref["sha256"].(string); ok {
					if err := verifyHash(absolute, expected); err != nil {
						diagnostics = append(diagnostics, artifactDiag(doc, "artifact_hash_mismatch", fmt.Sprintf("artifact %q does not match its sha256", name), "Update the hash to the content's SHA-256 or restore the expected file."))
					}
				}
				continue
			}
			ignored, err := checker.IsIgnored(ctx, clean)
			if err != nil {
				diagnostics = append(diagnostics, artifactDiag(doc, "filesystem_unavailable", fmt.Sprintf("could not verify Git visibility for artifact %q: %v", name, err), "Restore Git access and retry validation."))
			} else if ignored {
				diagnostics = append(diagnostics, artifactDiag(doc, "artifact_ignored", fmt.Sprintf("durable artifact %q is ignored by Git", name), "Remove the applicable ignore rule or mark the artifact local."))
			}
			if info, err := os.Lstat(absolute); err == nil && info.Size() > MaxDurableArtifactBytes {
				diagnostics = append(diagnostics, artifactWarningDiag(doc, "artifact_too_large", fmt.Sprintf("durable artifact %q is %d bytes, larger than the %d MiB tracked-artifact limit", name, info.Size(), MaxDurableArtifactBytes>>20), "Shrink, compress, or split the artifact under the limit, or move it under .dyad/local/ and mark the reference visibility: local."))
			}
			if expected, ok := ref["sha256"].(string); ok {
				if err := verifyHash(absolute, expected); err != nil {
					diagnostics = append(diagnostics, artifactDiag(doc, "artifact_hash_mismatch", fmt.Sprintf("artifact %q does not match its sha256", name), "Update the hash to the content's SHA-256 or restore the expected file."))
				}
			}
		}
	}
	return diagnostics
}

func (s *Service) indexableArtifacts(ctx context.Context, root string, docs []document.Document, checker *ignoreChecker) ([]ArtifactFile, []document.Diagnostic) {
	artifacts := make(map[string]ArtifactFile)
	var diagnostics []document.Diagnostic
	for _, doc := range docs {
		refs, ok := doc.Fields["artifact_refs"].([]any)
		if !ok {
			continue
		}
		for _, rawRef := range refs {
			ref, ok := rawRef.(map[string]any)
			if !ok {
				continue
			}
			name, _ := ref["path"].(string)
			visibility, _ := ref["visibility"].(string)
			if name == "" || visibility != "durable" {
				continue
			}
			clean := path.Clean(name)
			if path.IsAbs(name) || workspaceWindowsDrivePath(name) || workspaceContainsParentSegment(name) || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(name, "\\") {
				continue
			}
			if _, exists := artifacts[clean]; exists {
				continue
			}
			ignored, err := checker.IsIgnored(ctx, clean)
			if err != nil || ignored {
				continue
			}
			target := filepath.Join(root, filepath.FromSlash(clean))
			if err := regularWorkspaceFile(root, target); err != nil {
				continue
			}
			file, err := os.Open(target)
			if err != nil {
				continue
			}
			info, statErr := file.Stat()
			current, lstatErr := os.Lstat(target)
			if statErr != nil || lstatErr != nil || current.Mode()&os.ModeSymlink != 0 || !current.Mode().IsRegular() || !os.SameFile(info, current) {
				_ = file.Close()
				continue
			}
			if info.Size() > maxIndexedArtifactBytes {
				_ = file.Close()
				diagnostics = append(diagnostics, document.Diagnostic{Code: "artifact_index_skipped", Severity: document.SeverityWarning, Path: clean, Message: fmt.Sprintf("text artifact is larger than the %d MiB search-index limit", maxIndexedArtifactBytes>>20), Remediation: "Keep searchable text artifacts below the per-file index limit or search the file with a local text tool."})
				continue
			}
			data, readErr := io.ReadAll(io.LimitReader(file, maxIndexedArtifactBytes+1))
			closeErr := file.Close()
			if int64(len(data)) > maxIndexedArtifactBytes {
				diagnostics = append(diagnostics, document.Diagnostic{Code: "artifact_index_skipped", Severity: document.SeverityWarning, Path: clean, Message: fmt.Sprintf("text artifact is larger than the %d MiB search-index limit", maxIndexedArtifactBytes>>20), Remediation: "Keep searchable text artifacts below the per-file index limit or search the file with a local text tool."})
				continue
			}
			if readErr != nil || closeErr != nil || !isTextArtifact(clean, data) {
				continue
			}
			digest := sha256.Sum256(data)
			artifacts[clean] = ArtifactFile{Path: clean, Digest: hex.EncodeToString(digest[:]), Size: int64(len(data)), ModifiedAt: info.ModTime(), Text: string(data)}
		}
	}
	result := make([]ArtifactFile, 0, len(artifacts))
	for _, artifact := range artifacts {
		result = append(result, artifact)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	return result, diagnostics
}

func isTextArtifact(name string, data []byte) bool {
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return false
	}
	mediaType := ""
	if value := mime.TypeByExtension(filepath.Ext(name)); value != "" {
		mediaType, _, _ = mime.ParseMediaType(value)
	}
	if strings.HasPrefix(mediaType, "text/") || mediaType == "application/json" || mediaType == "application/xml" || mediaType == "application/yaml" || mediaType == "application/toml" {
		return true
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".csv", ".go", ".js", ".json", ".md", ".markdown", ".py", ".rst", ".sh", ".toml", ".ts", ".txt", ".xml", ".yaml", ".yml":
		return true
	}
	if mediaType != "" {
		return false
	}
	return strings.HasPrefix(http.DetectContentType(data), "text/")
}

func verifyArtifactHash(path, expected string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return err
	}
	current, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if current.Mode()&os.ModeSymlink != 0 || !current.Mode().IsRegular() || !os.SameFile(opened, current) {
		return fmt.Errorf("artifact changed during validation")
	}
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return err
	}
	actual := hex.EncodeToString(hasher.Sum(nil))
	if actual != expected {
		return fmt.Errorf("sha256 mismatch")
	}
	return nil
}

func workspaceContainsParentSegment(value string) bool {
	for _, segment := range strings.Split(value, "/") {
		if segment == ".." {
			return true
		}
	}
	return false
}

func workspaceWindowsDrivePath(value string) bool {
	return len(value) >= 2 && ((value[0] >= 'a' && value[0] <= 'z') || (value[0] >= 'A' && value[0] <= 'Z')) && value[1] == ':'
}

func regularWorkspaceFile(root, target string) error {
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("path escapes workspace")
	}
	current := root
	parts := strings.Split(rel, string(filepath.Separator))
	for index, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("path contains a symlink")
		}
		if index < len(parts)-1 && !info.IsDir() {
			return fmt.Errorf("parent path is not a directory")
		}
		if index == len(parts)-1 && !info.Mode().IsRegular() {
			return fmt.Errorf("artifact is not a regular file")
		}
	}
	return nil
}

func artifactDiag(doc document.Document, code, message, remediation string) document.Diagnostic {
	return document.Diagnostic{Code: code, Severity: document.SeverityError, Path: doc.Path, Field: "artifact_refs", Line: doc.FieldLines["artifact_refs"], Message: message, Remediation: remediation}
}

func artifactWarningDiag(doc document.Document, code, message, remediation string) document.Diagnostic {
	return document.Diagnostic{Code: code, Severity: document.SeverityWarning, Path: doc.Path, Field: "artifact_refs", Line: doc.FieldLines["artifact_refs"], Message: message, Remediation: remediation}
}
