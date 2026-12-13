package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/albetnov/dyad/internal/document"
)

// FileValidation is the result of parsing one managed document file. It is
// the per-file counterpart of Validate, used by agent hooks for immediate
// feedback on a single edit; it never substitutes for full validation.
type FileValidation struct {
	Root        string
	Path        string
	Digest      string
	Diagnostics []document.Diagnostic
}

// ValidateFile parses and validates the single managed document at rel, a
// repository-relative slash path under .dyad/. It applies the same
// per-document checks as a full scan (encoding, frontmatter, schema, ID,
// fields, and location) but no cross-document checks.
func (s *Service) ValidateFile(ctx context.Context, start, rel string) (FileValidation, error) {
	root, err := s.resolveRoot(ctx, start)
	if err != nil {
		return FileValidation{}, err
	}
	rel = filepath.ToSlash(filepath.Clean("/" + filepath.FromSlash(rel)))[1:]
	result := FileValidation{Root: root, Path: rel}
	absolute := filepath.Join(root, filepath.FromSlash(rel))
	raw, err := readRegular(absolute)
	if err != nil {
		return FileValidation{}, fmt.Errorf("read managed file %s: %w", rel, err)
	}
	digest := sha256.Sum256(raw)
	result.Digest = hex.EncodeToString(digest[:])
	doc, diagnostics := document.ParseMarkdown(rel, raw)
	result.Diagnostics = diagnostics
	if !strings.HasPrefix(rel, ".dyad/") {
		result.Diagnostics = append(result.Diagnostics, document.Diagnostic{Code: "document_location_invalid", Severity: document.SeverityError, Path: rel, Message: "document is not under .dyad/", Remediation: "Managed documents live under .dyad/."})
	} else if !hasErrors(diagnostics) && !pathKindAllowed(rel, doc.Kind) {
		result.Diagnostics = append(result.Diagnostics, document.Diagnostic{Code: "document_location_invalid", Severity: document.SeverityError, Path: rel, Message: fmt.Sprintf("%s documents are not allowed at this location", doc.Kind), Remediation: "Move the document to its schema-defined directory without changing its UUIDv7 identity."})
	}
	return result, nil
}
