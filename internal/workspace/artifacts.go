package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/albetnov/dyad/internal/document"
)

func (s *Service) validateArtifacts(ctx context.Context, root string, docs []document.Document) []document.Diagnostic {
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
			if err := regularWorkspaceFile(root, absolute); err != nil {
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
				ignored, err := s.git.IsIgnored(ctx, root, clean)
				if err != nil {
					diagnostics = append(diagnostics, artifactDiag(doc, "filesystem_unavailable", fmt.Sprintf("could not verify local artifact privacy for %q: %v", name, err), "Restore Git access and retry validation."))
				} else if !ignored {
					diagnostics = append(diagnostics, artifactDiag(doc, "artifact_private_not_ignored", fmt.Sprintf("local artifact %q is not ignored by Git", name), "Restore the .dyad/local ignore rule or move the file to a durable project path."))
				}
				if expected, ok := ref["sha256"].(string); ok {
					if err := verifyArtifactHash(absolute, expected); err != nil {
						diagnostics = append(diagnostics, artifactDiag(doc, "artifact_hash_mismatch", fmt.Sprintf("artifact %q does not match its sha256", name), "Update the hash to the content's SHA-256 or restore the expected file."))
					}
				}
				continue
			}
			ignored, err := s.git.IsIgnored(ctx, root, clean)
			if err != nil {
				diagnostics = append(diagnostics, artifactDiag(doc, "filesystem_unavailable", fmt.Sprintf("could not verify Git visibility for artifact %q: %v", name, err), "Restore Git access and retry validation."))
			} else if ignored {
				diagnostics = append(diagnostics, artifactDiag(doc, "artifact_ignored", fmt.Sprintf("durable artifact %q is ignored by Git", name), "Remove the applicable ignore rule or mark the artifact local."))
			}
			if expected, ok := ref["sha256"].(string); ok {
				if err := verifyArtifactHash(absolute, expected); err != nil {
					diagnostics = append(diagnostics, artifactDiag(doc, "artifact_hash_mismatch", fmt.Sprintf("artifact %q does not match its sha256", name), "Update the hash to the content's SHA-256 or restore the expected file."))
				}
			}
		}
	}
	return diagnostics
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
