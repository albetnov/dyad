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
	"strconv"
	"strings"
	"time"
	"unicode"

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
	git          Git
	now          func() time.Time
	newID        func() (string, error)
	archivePrefs ArchivePreferences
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
	Root            string                `json:"root"`
	WorkspaceID     string                `json:"workspace_id,omitempty"`
	Valid           bool                  `json:"valid"`
	Documents       int                   `json:"documents"`
	SealedDocuments int                   `json:"sealed_documents,omitempty"`
	Diagnostics     []document.Diagnostic `json:"diagnostics"`
	// IndexGeneration and IndexFresh are set by adapters that also read the
	// disposable index (the MCP validate_workspace tool), so clients can
	// detect index staleness in the same call. The plain CLI validate leaves
	// them zero and omitempty hides them.
	IndexGeneration int64 `json:"index_generation,omitempty"`
	IndexFresh      bool  `json:"index_fresh,omitempty"`
}

// Snapshot is the result of reading one current filesystem view. Documents
// contain their original frontmatter/body bytes and are never serialized back.
type Snapshot struct {
	Report           Report
	Documents        []document.Document
	SealedDocuments  []document.Document
	Sealed           []SealedRecord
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
	Sealed           bool   `json:"sealed,omitempty"`
	ArchivePack      string `json:"archive_pack,omitempty"`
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

// resolveRoot discovers the canonical repository root containing start.
func (s *Service) resolveRoot(ctx context.Context, start string) (string, error) {
	root, err := s.git.TopLevel(ctx, start)
	if err != nil {
		return "", fmt.Errorf("discover Git repository: %w", err)
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve repository root: %w", err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve repository root symlinks: %w", err)
	}
	return root, nil
}

// DiscoverRoot returns the canonical repository root containing start.
func (s *Service) DiscoverRoot(ctx context.Context, start string) (string, error) {
	return s.resolveRoot(ctx, start)
}

func (s *Service) read(ctx context.Context, start string, cache ParseCache) (Snapshot, error) {
	root, err := s.resolveRoot(ctx, start)
	if err != nil {
		return Snapshot{}, err
	}
	report := Report{Root: root, Diagnostics: make([]document.Diagnostic, 0)}
	checker := newIgnoreChecker(s.git, root)
	ignored, err := checker.IsIgnored(ctx, ".dyad/manifest.yaml")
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
		report.Diagnostics = append(report.Diagnostics, diag("workspace_missing", ".dyad/manifest.yaml", "error", "Dyad workspace is not initialized", "Run `dyad init` at the repository root."))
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
	_, configDiagnostics := loadWorkspaceConfig(root)
	report.Diagnostics = append(report.Diagnostics, configDiagnostics...)

	docs, files, sealedDocs, sealedRecords, packPaths, scanDiagnostics, err := scanDocuments(ctx, root, cache)
	if err != nil {
		return Snapshot{}, fmt.Errorf("scan workspace documents: %w", err)
	}
	report.Diagnostics = append(report.Diagnostics, scanDiagnostics...)
	report.Documents = len(docs)
	report.SealedDocuments = len(sealedDocs)
	report.Diagnostics = append(report.Diagnostics, s.validateDocumentTracking(ctx, root, docs, checker, packPaths)...)
	allDocs := make([]document.Document, 0, len(docs)+len(sealedDocs))
	allDocs = append(allDocs, docs...)
	allDocs = append(allDocs, sealedDocs...)
	report.Diagnostics = append(report.Diagnostics, validateRelations(allDocs)...)
	checker.Prefetch(ctx, artifactRefPaths(docs))
	report.Diagnostics = append(report.Diagnostics, s.validateArtifacts(ctx, root, docs, checker)...)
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
	artifacts, indexDiagnostics := s.indexableArtifacts(ctx, root, validDocs, checker)
	return Snapshot{Report: finish(report), Documents: docs, SealedDocuments: sealedDocs, Sealed: sealedRecords, Files: files, Artifacts: artifacts, IndexDiagnostics: indexDiagnostics}, nil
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

// --- Open-question tracking (raise, list, show, resolve, release gate) ---

var (
	// ErrDuplicateQuestion reports an exact duplicate of an open question.
	ErrDuplicateQuestion = errors.New("duplicate open question")
	// ErrQuestionNotFound reports a missing question document.
	ErrQuestionNotFound = errors.New("open question not found")
	// ErrQuestionResolved reports an attempt to resolve a resolved question.
	ErrQuestionResolved = errors.New("question already resolved")
	// ErrReleaseBlocked reports open critical questions blocking a release.
	ErrReleaseBlocked = errors.New("release blocked by open critical questions")
)

// DuplicateQuestionError carries the existing open question that a raise
// request duplicated, so callers can show its full text to the user.
type DuplicateQuestionError struct {
	Existing QuestionRecord
}

func (e *DuplicateQuestionError) Error() string {
	return fmt.Sprintf("%s: %s (%s) already asks: %s", ErrDuplicateQuestion, e.Existing.ID, e.Existing.Path, e.Existing.Question)
}

func (e *DuplicateQuestionError) Unwrap() error { return ErrDuplicateQuestion }

// QuestionInput describes a question to raise.
type QuestionInput struct {
	Question   string
	Context    string
	Priority   string
	TaskID     string
	ReleaseID  string
	PathScopes []string
}

// QuestionRecord is the resolved view of one question document.
type QuestionRecord struct {
	ID                   string   `json:"id"`
	Path                 string   `json:"path"`
	Question             string   `json:"question"`
	Context              string   `json:"context,omitempty"`
	Priority             string   `json:"priority"`
	Status               string   `json:"status"`
	TaskID               string   `json:"task_id,omitempty"`
	ReleaseID            string   `json:"release_id,omitempty"`
	PathScopes           []string `json:"path_scopes"`
	ResolutionDecisionID string   `json:"resolution_decision_id,omitempty"`
	ResolvedAt           string   `json:"resolved_at,omitempty"`
	CreatedAt            string   `json:"created_at"`
	UpdatedAt            string   `json:"updated_at"`
}

// RaiseResult is the outcome of raising a question.
type RaiseResult struct {
	Question QuestionRecord   `json:"question"`
	Similar  []QuestionRecord `json:"similar,omitempty"`
	Warnings []string         `json:"warnings,omitempty"`
}

// DecisionRecord is the resolved view of a decision created by resolving a
// question or by preparing one directly.
type DecisionRecord struct {
	ID                string   `json:"id"`
	Path              string   `json:"path"`
	Title             string   `json:"title"`
	Status            string   `json:"status"`
	Context           string   `json:"context,omitempty"`
	OptionsConsidered []string `json:"options_considered,omitempty"`
	Decision          string   `json:"decision"`
	Consequences      string   `json:"consequences,omitempty"`
	PathScopes        []string `json:"path_scopes,omitempty"`
	DecidedAt         string   `json:"decided_at,omitempty"`
	CreatedAt         string   `json:"created_at,omitempty"`
	UpdatedAt         string   `json:"updated_at,omitempty"`
}

// ResolveQuestionInput describes how a question is resolved. Accepted must
// only be set when a human has explicitly agreed to the decision.
type ResolveQuestionInput struct {
	Decision     string
	Consequences string
	Accepted     bool
}

// ResolveResult is the outcome of resolving a question.
type ResolveResult struct {
	Question QuestionRecord `json:"question"`
	Decision DecisionRecord `json:"decision"`
}

// ReleaseCheckResult reports open critical questions that block a release.
type ReleaseCheckResult struct {
	ReleaseID  string           `json:"release_id"`
	Blockers   []QuestionRecord `json:"blockers"`
	Forced     bool             `json:"forced"`
	Overridden bool             `json:"overridden,omitempty"`
}

var questionPriorities = map[string]int{
	"critical": 0,
	"high":     1,
	"medium":   2,
	"low":      3,
}

// RaiseQuestion records a new open question under .dyad/questions without
// hand-authored frontmatter. It validates anchors and priority, requires
// context explaining why the question blocks or matters, rejects exact
// duplicates of open questions, and reports similar open questions.
func (s *Service) RaiseQuestion(ctx context.Context, start string, input QuestionInput) (RaiseResult, error) {
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return RaiseResult{}, err
	}
	if err := requireValidSnapshot(snapshot); err != nil {
		return RaiseResult{}, err
	}
	questionText := strings.TrimSpace(input.Question)
	if questionText == "" {
		return RaiseResult{}, fmt.Errorf("question text is required")
	}
	contextText := strings.TrimSpace(input.Context)
	if contextText == "" {
		return RaiseResult{}, fmt.Errorf("question context is required: explain why it blocks or matters")
	}
	priority := strings.TrimSpace(input.Priority)
	if priority == "" {
		priority = "medium"
	}
	if _, ok := questionPriorities[priority]; !ok {
		return RaiseResult{}, fmt.Errorf("invalid question priority %q: use critical, high, medium, or low", priority)
	}
	if input.TaskID != "" {
		if err := requireAnchor(snapshot, document.KindTask, input.TaskID, "task_id"); err != nil {
			return RaiseResult{}, err
		}
	}
	if input.ReleaseID != "" {
		if err := requireAnchor(snapshot, document.KindRelease, input.ReleaseID, "release_id"); err != nil {
			return RaiseResult{}, err
		}
	}
	records := questionRecords(snapshot)
	normalized := normalizeQuestionText(questionText)
	tokens := questionTokens(normalized)
	var similar []QuestionRecord
	for _, record := range records {
		if record.Status != "open" {
			continue
		}
		existingNormalized := normalizeQuestionText(record.Question)
		if existingNormalized == normalized {
			return RaiseResult{}, &DuplicateQuestionError{Existing: record}
		}
		if jaccard(tokens, questionTokens(existingNormalized)) >= 0.75 {
			similar = append(similar, record)
		}
	}
	sortQuestions(similar)

	id, err := s.newID()
	if err != nil {
		return RaiseResult{}, fmt.Errorf("generate question identity: %w", err)
	}
	now := s.now().UTC().Format(time.RFC3339)
	contents := encodeQuestion(id, questionText, contextText, priority, input, now)
	if _, diagnostics := document.ParseMarkdown(".dyad/questions/"+slugify(questionText)+".md", contents); hasErrors(diagnostics) {
		return RaiseResult{}, fmt.Errorf("encoded question is invalid: %s", diagnostics[0].Message)
	}
	relativePath, err := s.writeNewManagedFile(ctx, snapshot.Report.Root, "questions", slugify(questionText), contents)
	if err != nil {
		return RaiseResult{}, err
	}
	record := QuestionRecord{
		ID: id, Path: relativePath, Question: questionText, Context: contextText,
		Priority: priority, Status: "open", TaskID: input.TaskID, ReleaseID: input.ReleaseID,
		PathScopes: append([]string(nil), input.PathScopes...), CreatedAt: now, UpdatedAt: now,
	}
	if record.PathScopes == nil {
		record.PathScopes = []string{}
	}
	result := RaiseResult{Question: record, Similar: similar}
	if len(similar) > 0 {
		result.Warnings = append(result.Warnings, fmt.Sprintf("%d similar open question(s) already exist; see similar list", len(similar)))
	}
	return result, nil
}

// ListQuestions returns question records sorted open first, then by priority
// (critical to low), newest first within a priority. An empty status returns
// all questions; "open" and "resolved" filter by lifecycle status.
func (s *Service) ListQuestions(ctx context.Context, start, status string) ([]QuestionRecord, error) {
	if status != "" && status != "open" && status != "resolved" {
		return nil, fmt.Errorf("invalid question status filter %q: use open or resolved", status)
	}
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return nil, err
	}
	records := questionRecords(snapshot)
	filtered := records[:0]
	for _, record := range records {
		if status == "" || record.Status == status {
			filtered = append(filtered, record)
		}
	}
	sortQuestions(filtered)
	if filtered == nil {
		filtered = []QuestionRecord{}
	}
	return filtered, nil
}

// GetQuestion returns one question by canonical UUIDv7 identity.
func (s *Service) GetQuestion(ctx context.Context, start, id string) (QuestionRecord, error) {
	if err := checkCanonicalID(id, "question_id"); err != nil {
		return QuestionRecord{}, err
	}
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return QuestionRecord{}, err
	}
	for _, record := range questionRecords(snapshot) {
		if record.ID == id {
			return record, nil
		}
	}
	return QuestionRecord{}, fmt.Errorf("%w: %s", ErrQuestionNotFound, id)
}

// ResolveQuestion records a decision for an open question and marks the
// question resolved with a reciprocal link. The decision is proposed by
// default; Accepted records explicit human agreement.
func (s *Service) ResolveQuestion(ctx context.Context, start, id string, input ResolveQuestionInput) (ResolveResult, error) {
	if err := checkCanonicalID(id, "question_id"); err != nil {
		return ResolveResult{}, err
	}
	decisionText := strings.TrimSpace(input.Decision)
	if decisionText == "" {
		return ResolveResult{}, fmt.Errorf("decision text is required")
	}
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return ResolveResult{}, err
	}
	if err := requireValidSnapshot(snapshot); err != nil {
		return ResolveResult{}, err
	}
	var questionDoc *document.Document
	for index := range snapshot.Documents {
		doc := &snapshot.Documents[index]
		if doc.Kind == document.KindQuestion && doc.ID == id {
			questionDoc = doc
			break
		}
	}
	if questionDoc == nil {
		return ResolveResult{}, fmt.Errorf("%w: %s", ErrQuestionNotFound, id)
	}
	record := recordFromDocument(*questionDoc)
	if record.Status != "open" {
		return ResolveResult{}, fmt.Errorf("%w: %s is %s", ErrQuestionResolved, id, record.Status)
	}
	root := snapshot.Report.Root
	now := s.now().UTC().Format(time.RFC3339)
	decisionID, err := s.newID()
	if err != nil {
		return ResolveResult{}, fmt.Errorf("generate decision identity: %w", err)
	}
	status := "proposed"
	decidedAt := ""
	if input.Accepted {
		status = "accepted"
		decidedAt = now
	}
	decisionContext := fmt.Sprintf("Resolves open question %s: %s", record.ID, record.Question)
	if record.Context != "" {
		decisionContext += "\n\n" + record.Context
	}
	decisionContents := encodeDecision(decisionID, record, decisionContext, decisionText, strings.TrimSpace(input.Consequences), status, decidedAt, now)
	if _, diagnostics := document.ParseMarkdown(".dyad/decisions/"+slugify(record.Question)+".md", decisionContents); hasErrors(diagnostics) {
		return ResolveResult{}, fmt.Errorf("encoded decision is invalid: %s", diagnostics[0].Message)
	}
	decisionPath, err := s.writeNewManagedFile(ctx, root, "decisions", slugify(record.Question), decisionContents)
	if err != nil {
		return ResolveResult{}, err
	}
	decision := DecisionRecord{ID: decisionID, Path: decisionPath, Title: record.Question, Status: status, Decision: decisionText}

	raw, digest, err := readManagedFile(ctx, root, record.Path, "questions")
	if err != nil {
		return ResolveResult{Decision: decision}, fmt.Errorf("decision %s was created at %s but the question could not be re-read: %w", decisionID, decisionPath, err)
	}
	updated := raw
	for _, update := range []struct{ field, value string }{
		{"status", strconv.Quote("resolved")},
		{"resolution_decision_id", strconv.Quote(decisionID)},
		{"resolved_at", strconv.Quote(now)},
		{"updated_at", strconv.Quote(now)},
	} {
		updated, err = setOrInsertScalar(updated, record.Path, update.field, update.value)
		if err != nil {
			return ResolveResult{Decision: decision}, fmt.Errorf("decision %s was created at %s but the question could not be updated: %w", decisionID, decisionPath, err)
		}
	}
	// Intermediate states are invalid by construction (resolved status with
	// no resolution yet, or a resolution on an open question), so validate
	// only the fully updated document.
	if _, diagnostics := document.ParseMarkdown(record.Path, updated); hasErrors(diagnostics) {
		return ResolveResult{Decision: decision}, fmt.Errorf("decision %s was created at %s but the updated question is invalid: %s", decisionID, decisionPath, diagnostics[0].Message)
	}
	if _, err := writeManagedFile(ctx, root, record.Path, digest, updated, "questions"); err != nil {
		return ResolveResult{Decision: decision}, fmt.Errorf("decision %s was created at %s but the question could not be updated: %w", decisionID, decisionPath, err)
	}
	record.Status = "resolved"
	record.ResolutionDecisionID = decisionID
	record.ResolvedAt = now
	record.UpdatedAt = now
	if report, validateErr := s.Validate(ctx, root); validateErr == nil && !report.Valid && len(report.Diagnostics) > 0 {
		return ResolveResult{Question: record, Decision: decision}, fmt.Errorf("resolved documents produced an invalid workspace: %s [%s]", report.Diagnostics[0].Message, report.Diagnostics[0].Code)
	}
	return ResolveResult{Question: record, Decision: decision}, nil
}

// ReleaseBlockers returns the open critical questions anchored to a release,
// directly by release_id or through tasks listed on the release.
func (s *Service) ReleaseBlockers(ctx context.Context, start, releaseID string) (ReleaseCheckResult, error) {
	if err := checkCanonicalID(releaseID, "release_id"); err != nil {
		return ReleaseCheckResult{}, err
	}
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return ReleaseCheckResult{}, err
	}
	result, releaseDoc, err := releaseBlockers(snapshot, releaseID)
	if err != nil {
		return ReleaseCheckResult{}, err
	}
	_ = releaseDoc
	return result, nil
}

// CheckRelease reports the blockers for a release. With force, it records
// the override by setting the release document's forced field, mirroring
// the release-cut gate: an unforced check with blockers fails.
func (s *Service) CheckRelease(ctx context.Context, start, releaseID string, force bool) (ReleaseCheckResult, error) {
	if err := checkCanonicalID(releaseID, "release_id"); err != nil {
		return ReleaseCheckResult{}, err
	}
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return ReleaseCheckResult{}, err
	}
	if err := requireValidSnapshot(snapshot); err != nil {
		return ReleaseCheckResult{}, err
	}
	result, releaseDoc, err := releaseBlockers(snapshot, releaseID)
	if err != nil {
		return ReleaseCheckResult{}, err
	}
	if len(result.Blockers) == 0 || result.Forced {
		result.Overridden = result.Forced && len(result.Blockers) > 0
		return result, nil
	}
	if !force {
		return result, fmt.Errorf("%w: %d open critical question(s) anchor release %s", ErrReleaseBlocked, len(result.Blockers), releaseID)
	}
	root := snapshot.Report.Root
	raw, digest, err := readManagedFile(ctx, root, releaseDoc.Path, "releases")
	if err != nil {
		return result, fmt.Errorf("read release document: %w", err)
	}
	updated, err := setOrInsertScalar(raw, releaseDoc.Path, "forced", "true")
	if err != nil {
		return result, err
	}
	if _, diagnostics := document.ParseMarkdown(releaseDoc.Path, updated); hasErrors(diagnostics) {
		return result, fmt.Errorf("updated release document is invalid: %s", diagnostics[0].Message)
	}
	if _, err := writeManagedFile(ctx, root, releaseDoc.Path, digest, updated, "releases"); err != nil {
		return result, err
	}
	result.Forced = true
	result.Overridden = true
	return result, nil
}

func releaseBlockers(snapshot Snapshot, releaseID string) (ReleaseCheckResult, *document.Document, error) {
	var releaseDoc *document.Document
	taskIDs := map[string]bool{}
	for index := range snapshot.Documents {
		doc := &snapshot.Documents[index]
		if doc.Kind == document.KindRelease && doc.ID == releaseID {
			releaseDoc = doc
			for _, taskID := range fieldStringSlice(*doc, "task_ids") {
				taskIDs[taskID] = true
			}
			break
		}
	}
	if releaseDoc == nil {
		return ReleaseCheckResult{}, nil, fmt.Errorf("release %s not found", releaseID)
	}
	forced, _ := releaseDoc.Fields["forced"].(bool)
	result := ReleaseCheckResult{ReleaseID: releaseID, Blockers: []QuestionRecord{}, Forced: forced}
	for _, record := range questionRecords(snapshot) {
		if record.Status != "open" || record.Priority != "critical" {
			continue
		}
		if record.ReleaseID == releaseID || (record.TaskID != "" && taskIDs[record.TaskID]) {
			result.Blockers = append(result.Blockers, record)
		}
	}
	sortQuestions(result.Blockers)
	return result, releaseDoc, nil
}

func requireValidSnapshot(snapshot Snapshot) error {
	if snapshot.Report.Valid {
		return nil
	}
	if len(snapshot.Report.Diagnostics) > 0 {
		diagnostic := snapshot.Report.Diagnostics[0]
		return fmt.Errorf("workspace is invalid: %s: %s [%s]", diagnostic.Path, diagnostic.Message, diagnostic.Code)
	}
	return fmt.Errorf("workspace is invalid")
}

func requireAnchor(snapshot Snapshot, kind document.Kind, id, field string) error {
	if err := checkCanonicalID(id, field); err != nil {
		return err
	}
	for _, doc := range snapshot.Documents {
		if doc.Kind == kind && doc.ID == id {
			return nil
		}
	}
	return fmt.Errorf("%s %s does not exist in this workspace", field, id)
}

func checkCanonicalID(value, field string) error {
	parsed, err := uuid.Parse(value)
	if err != nil || parsed.Version() != 7 || parsed.String() != value {
		return fmt.Errorf("%s must be a canonical UUIDv7", field)
	}
	return nil
}

func questionRecords(snapshot Snapshot) []QuestionRecord {
	records := make([]QuestionRecord, 0)
	for _, doc := range snapshot.Documents {
		if doc.Kind == document.KindQuestion {
			records = append(records, recordFromDocument(doc))
		}
	}
	return records
}

func recordFromDocument(doc document.Document) QuestionRecord {
	record := QuestionRecord{
		ID:                   doc.ID,
		Path:                 doc.Path,
		Question:             fieldString(doc, "question"),
		Context:              contextFromBody(doc.Body),
		Priority:             fieldString(doc, "priority"),
		Status:               fieldString(doc, "status"),
		TaskID:               fieldString(doc, "task_id"),
		ReleaseID:            fieldString(doc, "release_id"),
		PathScopes:           fieldStringSlice(doc, "path_scopes"),
		ResolutionDecisionID: fieldString(doc, "resolution_decision_id"),
		ResolvedAt:           fieldString(doc, "resolved_at"),
		CreatedAt:            fieldString(doc, "created_at"),
		UpdatedAt:            fieldString(doc, "updated_at"),
	}
	if record.PathScopes == nil {
		record.PathScopes = []string{}
	}
	return record
}

func fieldString(doc document.Document, name string) string {
	value, _ := doc.Fields[name].(string)
	return value
}

func fieldStringSlice(doc document.Document, name string) []string {
	items, ok := doc.Fields[name].([]any)
	if !ok {
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			result = append(result, text)
		}
	}
	return result
}

func contextFromBody(body []byte) string {
	var builder strings.Builder
	capturing := false
	for _, line := range strings.Split(string(body), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "## Context" {
			capturing = true
			continue
		}
		if capturing && strings.HasPrefix(trimmed, "## ") {
			break
		}
		if capturing {
			builder.WriteString(line)
			builder.WriteString("\n")
		}
	}
	return strings.TrimSpace(builder.String())
}

func sortQuestions(records []QuestionRecord) {
	sort.SliceStable(records, func(i, j int) bool {
		a, b := records[i], records[j]
		if a.Status != b.Status {
			return a.Status == "open"
		}
		if questionPriorities[a.Priority] != questionPriorities[b.Priority] {
			return questionPriorities[a.Priority] < questionPriorities[b.Priority]
		}
		if a.CreatedAt != b.CreatedAt {
			return a.CreatedAt > b.CreatedAt
		}
		return a.ID < b.ID
	})
}

func normalizeQuestionText(text string) string {
	var builder strings.Builder
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
		} else {
			builder.WriteRune(' ')
		}
	}
	return strings.Join(strings.Fields(builder.String()), " ")
}

func questionTokens(normalized string) map[string]bool {
	tokens := map[string]bool{}
	for _, token := range strings.Fields(normalized) {
		tokens[token] = true
	}
	return tokens
}

func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	intersection := 0
	for token := range a {
		if b[token] {
			intersection++
		}
	}
	union := len(a) + len(b) - intersection
	if union == 0 {
		return 0
	}
	return float64(intersection) / float64(union)
}

// slugify converts text to a short lowercase hyphenated file slug.
func slugify(text string) string {
	return slugifyFallback(text, "question")
}

// slugifyFallback is slugify with a caller-chosen fallback for text with no
// slug characters.
func slugifyFallback(text, fallback string) string {
	normalized := normalizeQuestionText(text)
	slug := strings.ReplaceAll(normalized, " ", "-")
	if len(slug) > 56 {
		cut := strings.LastIndex(slug[:56], "-")
		if cut > 12 {
			slug = slug[:cut]
		} else {
			slug = slug[:56]
		}
	}
	slug = strings.Trim(slug, "-")
	if slug == "" {
		return fallback
	}
	return slug
}

func encodeQuestion(id, question, contextText, priority string, input QuestionInput, now string) []byte {
	var builder strings.Builder
	builder.WriteString("---\n")
	builder.WriteString("schema: dyad/question@1\n")
	fmt.Fprintf(&builder, "id: %s\n", strconv.Quote(id))
	fmt.Fprintf(&builder, "question: %s\n", strconv.Quote(question))
	fmt.Fprintf(&builder, "priority: %s\n", strconv.Quote(priority))
	builder.WriteString("status: open\n")
	writeNullableID(&builder, "task_id", input.TaskID)
	writeNullableID(&builder, "release_id", input.ReleaseID)
	writeStringList(&builder, "path_scopes", input.PathScopes)
	builder.WriteString("resolution_decision_id: null\n")
	builder.WriteString("resolved_at: null\n")
	fmt.Fprintf(&builder, "created_at: %s\n", strconv.Quote(now))
	fmt.Fprintf(&builder, "updated_at: %s\n", strconv.Quote(now))
	builder.WriteString("---\n\n## Context\n\n")
	builder.WriteString(contextText)
	builder.WriteString("\n\n## Unresolved\n\nNo decision has been recorded for this question. Resolve it by recording a decision (for example `dyad question resolve " +
		id + "`), which links the decision back to this question.\n")
	return []byte(builder.String())
}

func encodeDecision(id string, record QuestionRecord, contextText, decision, consequences, status, decidedAt, now string) []byte {
	var builder strings.Builder
	builder.WriteString("---\n")
	builder.WriteString("schema: dyad/decision@1\n")
	fmt.Fprintf(&builder, "id: %s\n", strconv.Quote(id))
	fmt.Fprintf(&builder, "title: %s\n", strconv.Quote(record.Question))
	fmt.Fprintf(&builder, "status: %s\n", strconv.Quote(status))
	fmt.Fprintf(&builder, "context: %s\n", strconv.Quote(contextText))
	builder.WriteString("options_considered: []\n")
	fmt.Fprintf(&builder, "decision: %s\n", strconv.Quote(decision))
	fmt.Fprintf(&builder, "consequences: %s\n", strconv.Quote(consequences))
	if decidedAt == "" {
		builder.WriteString("decided_at: null\n")
	} else {
		fmt.Fprintf(&builder, "decided_at: %s\n", strconv.Quote(decidedAt))
	}
	builder.WriteString("superseded_at: null\n")
	builder.WriteString("superseded_by_id: null\n")
	builder.WriteString("supersedes_id: null\n")
	writeStringList(&builder, "path_scopes", record.PathScopes)
	fmt.Fprintf(&builder, "created_at: %s\n", strconv.Quote(now))
	fmt.Fprintf(&builder, "updated_at: %s\n", strconv.Quote(now))
	builder.WriteString("---\n\n## Decision\n\n")
	builder.WriteString(decision)
	builder.WriteString("\n\n## Consequences\n\n")
	if consequences == "" {
		builder.WriteString("No consequences were recorded.\n")
	} else {
		builder.WriteString(consequences)
		builder.WriteString("\n")
	}
	return []byte(builder.String())
}

func writeNullableID(builder *strings.Builder, field, id string) {
	if id == "" {
		fmt.Fprintf(builder, "%s: null\n", field)
	} else {
		fmt.Fprintf(builder, "%s: %s\n", field, strconv.Quote(id))
	}
}

func writeStringList(builder *strings.Builder, field string, items []string) {
	if len(items) == 0 {
		fmt.Fprintf(builder, "%s: []\n", field)
		return
	}
	fmt.Fprintf(builder, "%s:\n", field)
	for _, item := range items {
		fmt.Fprintf(builder, "  - %s\n", strconv.Quote(item))
	}
}

// ensureManagedDir returns the absolute path of .dyad/<dir>, creating it
// when missing, and refusing symlinks or non-directories.
func (s *Service) ensureManagedDir(root, dir string) (string, error) {
	current := root
	for _, part := range []string{".dyad", dir} {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return "", fmt.Errorf("inspect managed directory %s: %w", current, err)
			}
			if err := os.Mkdir(current, 0o755); err != nil {
				return "", fmt.Errorf("create managed directory %s: %w", current, err)
			}
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return "", fmt.Errorf("%w: %s must be a real directory", ErrManagedPath, current)
		}
	}
	return current, nil
}

// writeNewManagedFile creates a new document file under .dyad/<dir> without
// clobbering an existing file, suffixing the slug on collisions.
func (s *Service) writeNewManagedFile(ctx context.Context, root, dir, slug string, contents []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	dirPath, err := s.ensureManagedDir(root, dir)
	if err != nil {
		return "", err
	}
	for attempt := 0; attempt < 100; attempt++ {
		name := slug + ".md"
		if attempt > 0 {
			name = fmt.Sprintf("%s-%d.md", slug, attempt+1)
		}
		absolute := filepath.Join(dirPath, name)
		file, err := os.OpenFile(absolute, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			return "", fmt.Errorf("create %s document %s: %w", dirLabel(dir), name, err)
		}
		if _, err := file.Write(contents); err != nil {
			file.Close()
			return "", fmt.Errorf("write %s document %s: %w", dirLabel(dir), name, err)
		}
		if err := file.Sync(); err != nil {
			file.Close()
			return "", fmt.Errorf("sync %s document %s: %w", dirLabel(dir), name, err)
		}
		if err := file.Close(); err != nil {
			return "", fmt.Errorf("close %s document %s: %w", dirLabel(dir), name, err)
		}
		if err := syncDirectory(dirPath); err != nil {
			return "", fmt.Errorf("sync %s document directory: %w", dirLabel(dir), err)
		}
		return ".dyad/" + dir + "/" + name, nil
	}
	return "", fmt.Errorf("could not allocate a free %s document filename for slug %q", dirLabel(dir), slug)
}

// setOrInsertScalar sets a top-level frontmatter field to rawValue (already
// rendered, e.g. a quoted string or a bare boolean), inserting the field
// before the closing delimiter when absent. All other bytes are preserved.
// It deliberately does not validate the result: multi-field updates can pass
// through transiently invalid states, so callers validate the final bytes.
func setOrInsertScalar(raw []byte, path, field, rawValue string) ([]byte, error) {
	lines := strings.SplitAfter(string(raw), "\n")
	frontmatter := false
	closing := -1
	for index, line := range lines {
		content := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if !frontmatter {
			if content == "---" {
				frontmatter = true
			}
			continue
		}
		if content == "---" {
			closing = index
			break
		}
		name, _, found := strings.Cut(content, ":")
		if !found || strings.TrimSpace(name) != field || strings.TrimSpace(name) != name {
			continue
		}
		ending := ""
		if strings.HasSuffix(line, "\n") {
			ending = "\n"
			if strings.HasSuffix(line, "\r\n") {
				ending = "\r\n"
			}
		}
		lines[index] = field + ": " + rawValue + ending
		return []byte(strings.Join(lines, "")), nil
	}
	if closing < 0 {
		return nil, fmt.Errorf("cannot locate frontmatter closing delimiter in %s", path)
	}
	inserted := field + ": " + rawValue + "\n"
	lines = append(lines, "")
	copy(lines[closing+1:], lines[closing:])
	lines[closing] = inserted
	return []byte(strings.Join(lines, "")), nil
}
