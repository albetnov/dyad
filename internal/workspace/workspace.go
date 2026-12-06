// Package workspace implements Git-backed workspace discovery, initialization,
// and validation for the new Dyad preview.
package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/document"
	"github.com/google/uuid"
)

// Git exposes only repository operations required by workspace workflows.
type Git interface {
	TopLevel(context.Context, string) (string, error)
	IsIgnored(context.Context, string, string) (bool, error)
}

// Service owns safe workspace operations. Persistent project knowledge is
// read from or written to the filesystem; cached metadata never overrides it.
type Service struct {
	git   Git
	now   func() time.Time
	newID func() (string, error)
}

// NewService constructs a workspace service with production clock and UUIDv7.
func NewService(git Git) *Service {
	return &Service{git: git, now: func() time.Time { return time.Now().UTC() }, newID: func() (string, error) {
		id, err := uuid.NewV7()
		return id.String(), err
	}}
}

// InitResult describes the deterministic file plan and its outcome.
type InitResult struct {
	Root      string   `json:"root"`
	Workspace string   `json:"workspace_id,omitempty"`
	Files     []string `json:"files"`
	Created   bool     `json:"created"`
	Noop      bool     `json:"noop"`
}

// Report is the current-checkout validation result.
type Report struct {
	Root        string                `json:"root"`
	WorkspaceID string                `json:"workspace_id,omitempty"`
	Valid       bool                  `json:"valid"`
	Documents   int                   `json:"documents"`
	Diagnostics []document.Diagnostic `json:"diagnostics"`
}

// Snapshot is the result of reading one current filesystem view. Documents
// contain their original frontmatter/body bytes and are never serialized back.
type Snapshot struct {
	Report           Report
	Documents        []document.Document
	Files            []SourceFile
	Artifacts        []ArtifactFile
	IndexDiagnostics []document.Diagnostic
}

// SourceFile describes a current managed Markdown file, including invalid
// files that remain authoritative but cannot participate in search.
type SourceFile struct {
	Path             string
	Digest           string
	Size             int64
	ModifiedAt       time.Time
	Document         document.Document
	ParseDiagnostics []document.Diagnostic
	Diagnostics      []document.Diagnostic
	Valid            bool
}

// ParseCache can supply a previously parsed document only when the current
// source digest exactly matches the cached digest.
type ParseCache interface {
	LoadParsed(context.Context, string, string) (document.Document, []document.Diagnostic, bool, error)
}

var ErrInitConflict = errors.New("workspace initialization conflict")

// InitConflictError describes a safe refusal to overwrite or ignore workspace
// data, and carries the stable diagnostic emitted by the CLI.
type InitConflictError struct {
	Diagnostic document.Diagnostic
}

func (e *InitConflictError) Error() string { return e.Diagnostic.Message }
func (e *InitConflictError) Unwrap() error { return ErrInitConflict }

func initConflict(code, path, message, remediation string) error {
	return &InitConflictError{Diagnostic: document.Diagnostic{Code: code, Severity: document.SeverityError, Path: path, Message: message, Remediation: remediation}}
}

// Init creates a workspace without overwriting any existing file. Dry-run
// returns the exact planned paths and does not create directories or files.
func (s *Service) Init(ctx context.Context, start string, dryRun bool) (InitResult, error) {
	root, err := s.git.TopLevel(ctx, start)
	if err != nil {
		return InitResult{}, fmt.Errorf("discover Git repository: %w", err)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return InitResult{}, fmt.Errorf("resolve repository root: %w", err)
	}
	result := InitResult{Root: root, Files: initialPaths()}
	for _, path := range initialPaths() {
		ignored, err := s.git.IsIgnored(ctx, root, path)
		if err != nil {
			return result, fmt.Errorf("check initialization path %s: %w", path, err)
		}
		if ignored {
			return result, initConflict("workspace_ignored", path, "initialization path is ignored by Git", "Review repository and global ignore rules before creating durable workspace documents.")
		}
	}

	dir := filepath.Join(root, ".dyad")
	info, statErr := os.Lstat(dir)
	if statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return result, initConflict("init_conflict", ".dyad", ".dyad must be a real directory, not a symlink", "Preserve existing data, then replace .dyad with a normal directory.")
		}
		manifest := filepath.Join(dir, "manifest.yaml")
		if _, err := os.Lstat(manifest); err == nil {
			report, validateErr := s.Validate(ctx, root)
			if validateErr != nil {
				return result, validateErr
			}
			if report.Valid {
				result.Noop = true
				result.Workspace = report.WorkspaceID
				result.Files = []string{}
				return result, nil
			}
			return result, initConflict("init_conflict", ".dyad", "existing .dyad workspace is invalid", "Review validation diagnostics and preserve existing files before repair.")
		} else if !errors.Is(err, os.ErrNotExist) {
			return result, fmt.Errorf("inspect workspace manifest: %w", err)
		}
		entries, readErr := os.ReadDir(dir)
		if readErr != nil {
			return result, fmt.Errorf("inspect .dyad directory: %w", readErr)
		}
		if len(entries) != 0 {
			return result, initConflict("init_conflict", ".dyad", ".dyad exists and is not empty", "Review and preserve existing contents; init never overwrites them.")
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return result, fmt.Errorf("inspect .dyad directory: %w", statErr)
	}

	if dryRun {
		return result, nil
	}
	workspaceID, err := s.newID()
	if err != nil {
		return result, fmt.Errorf("generate workspace identity: %w", err)
	}
	projectID, err := s.newID()
	if err != nil {
		return result, fmt.Errorf("generate project document identity: %w", err)
	}
	contextID, err := s.newID()
	if err != nil {
		return result, fmt.Errorf("generate context document identity: %w", err)
	}
	result.Workspace = workspaceID
	files := initialFiles(filepath.Base(root), workspaceID, projectID, contextID, s.now())
	if err := s.installInitialFiles(root, files); err != nil {
		return result, err
	}
	result.Created = true
	return result, nil
}

// Validate reads and validates the workspace represented by the current
// checkout. It never consults cached metadata and never writes source files.
func (s *Service) Validate(ctx context.Context, start string) (Report, error) {
	snapshot, err := s.Read(ctx, start)
	return snapshot.Report, err
}

// Read discovers and parses the managed documents from the current checkout.
// Invalid documents are omitted from Documents and remain visible in Report.
func (s *Service) Read(ctx context.Context, start string) (Snapshot, error) {
	return s.read(ctx, start, nil)
}

// ReadWithCache reads current source bytes, but reuses parsed representations
// whose exact digest is unchanged. All relationship and workspace validation
// still runs against the current file set.
func (s *Service) ReadWithCache(ctx context.Context, start string, cache ParseCache) (Snapshot, error) {
	return s.read(ctx, start, cache)
}

func (s *Service) read(ctx context.Context, start string, cache ParseCache) (Snapshot, error) {
	root, err := s.git.TopLevel(ctx, start)
	if err != nil {
		return Snapshot{}, fmt.Errorf("discover Git repository: %w", err)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return Snapshot{}, fmt.Errorf("resolve repository root: %w", err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return Snapshot{}, fmt.Errorf("resolve repository root symlinks: %w", err)
	}
	report := Report{Root: root, Diagnostics: make([]document.Diagnostic, 0)}
	ignored, err := s.git.IsIgnored(ctx, root, ".dyad/manifest.yaml")
	if err != nil {
		return Snapshot{}, fmt.Errorf("check workspace ignore policy: %w", err)
	}
	if ignored {
		report.Diagnostics = append(report.Diagnostics, diag("workspace_ignored", ".dyad/manifest.yaml", "error", "workspace manifest is ignored by Git", "Review ignore rules before initializing a shared workspace."))
		return Snapshot{Report: finish(report)}, nil
	}

	dir := filepath.Join(root, ".dyad")
	info, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		report.Diagnostics = append(report.Diagnostics, diag("workspace_missing", ".dyad/manifest.yaml", "error", "Dyad workspace is not initialized", "Run `dyad-preview init` at the repository root."))
		return Snapshot{Report: finish(report)}, nil
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("inspect workspace directory: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		report.Diagnostics = append(report.Diagnostics, diag("filesystem_unavailable", ".dyad", "error", ".dyad must be a real directory, not a symlink", "Replace it with a normal directory after preserving any needed data."))
		return Snapshot{Report: finish(report)}, nil
	}

	manifestRaw, readErr := readRegular(filepath.Join(dir, "manifest.yaml"))
	if readErr != nil {
		if errors.Is(readErr, os.ErrNotExist) {
			report.Diagnostics = append(report.Diagnostics, diag("workspace_missing", ".dyad/manifest.yaml", "error", "workspace manifest is missing", "Restore it from Git or run initialization after preserving existing data."))
		} else {
			report.Diagnostics = append(report.Diagnostics, diagForRead(".dyad/manifest.yaml", readErr))
		}
		return Snapshot{Report: finish(report)}, nil
	}
	manifest, manifestDiagnostics := parseManifest(manifestRaw)
	report.Diagnostics = append(report.Diagnostics, manifestDiagnostics...)
	if manifest.ID != "" {
		report.WorkspaceID = manifest.ID
	}
	if hasErrors(manifestDiagnostics) {
		return Snapshot{Report: finish(report)}, nil
	}
	report.Diagnostics = append(report.Diagnostics, validateIgnorePolicy(root)...)

	docs, files, scanDiagnostics, err := scanDocuments(ctx, root, cache)
	if err != nil {
		return Snapshot{}, fmt.Errorf("scan workspace documents: %w", err)
	}
	report.Diagnostics = append(report.Diagnostics, scanDiagnostics...)
	report.Documents = len(docs)
	report.Diagnostics = append(report.Diagnostics, s.validateDocumentTracking(ctx, root, docs)...)
	report.Diagnostics = append(report.Diagnostics, validateRelations(docs)...)
	report.Diagnostics = append(report.Diagnostics, s.validateArtifacts(ctx, root, docs)...)
	for index := range files {
		for _, diagnostic := range report.Diagnostics {
			if diagnostic.Path != files[index].Path {
				continue
			}
			files[index].Diagnostics = append(files[index].Diagnostics, diagnostic)
			if diagnostic.Severity == document.SeverityError {
				files[index].Valid = false
			}
		}
	}
	validDocs := make([]document.Document, 0, len(docs))
	validByPath := make(map[string]bool, len(files))
	for _, file := range files {
		validByPath[file.Path] = file.Valid
	}
	for _, doc := range docs {
		if validByPath[doc.Path] {
			validDocs = append(validDocs, doc)
		}
	}
	artifacts, indexDiagnostics := s.indexableArtifacts(ctx, root, validDocs)
	return Snapshot{Report: finish(report), Documents: docs, Files: files, Artifacts: artifacts, IndexDiagnostics: indexDiagnostics}, nil
}

func finish(report Report) Report {
	sort.SliceStable(report.Diagnostics, func(i, j int) bool {
		a, b := report.Diagnostics[i], report.Diagnostics[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return a.Field < b.Field
	})
	report.Valid = true
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Severity == document.SeverityError {
			report.Valid = false
			break
		}
	}
	return report
}

func initialPaths() []string {
	return []string{".dyad/manifest.yaml", ".dyad/PROJECT.md", ".dyad/CONTEXT.md", ".dyad/.gitignore"}
}

func diag(code, path, severity, message, remediation string) document.Diagnostic {
	return document.Diagnostic{Code: code, Severity: document.Severity(severity), Path: path, Message: message, Remediation: remediation}
}

func diagForRead(path string, err error) document.Diagnostic {
	return document.Diagnostic{Code: "filesystem_unavailable", Severity: document.SeverityError, Path: path, Message: err.Error(), Remediation: "Make the workspace file readable and ensure it is not a symlink."}
}

func hasErrors(diagnostics []document.Diagnostic) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Severity == document.SeverityError {
			return true
		}
	}
	return false
}

func cleanRelativePath(path string) string {
	return strings.TrimPrefix(filepath.ToSlash(path), "./")
}
