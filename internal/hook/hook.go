package hook

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/workspace"
)

// Validator is the workspace surface the hook tiers need.
type Validator interface {
	DiscoverRoot(ctx context.Context, start string) (string, error)
	ValidateFile(ctx context.Context, start, rel string) (workspace.FileValidation, error)
	Validate(ctx context.Context, start string) (workspace.Report, error)
}

// GitStatus reports working-tree changes under .dyad/ for Stop-tier
// detection of shell-mediated edits.
type GitStatus interface {
	DyadChangedPaths(ctx context.Context, root string) ([]string, error)
}

// Result is the harness-facing outcome of handling one payload. At most one
// field is set; all empty means stay silent.
type Result struct {
	PostToolUseContext string
	BlockReason        string
	SystemMessage      string
}

// Silent reports whether the hook has nothing to tell the agent.
func (r Result) Silent() bool {
	return r.PostToolUseContext == "" && r.BlockReason == "" && r.SystemMessage == ""
}

// Service handles normalized hook payloads in two tiers: an advisory
// per-edit parse and a turn-end full validation.
type Service struct {
	validator Validator
	git       GitStatus
	store     StateStore
}

// NewService constructs a hook Service. A nil store disables session state
// (Stop then relies on git-status detection alone); a nil git disables the
// shell-edit fallback.
func NewService(validator Validator, git GitStatus, store StateStore) *Service {
	return &Service{validator: validator, git: git, store: store}
}

var editTools = map[string]bool{
	"Edit": true, "Write": true, "MultiEdit": true, "NotebookEdit": true,
}

// Handle processes one payload and fails open: any internal problem yields
// a silent Result so a broken hook never derails an agent session.
func (s *Service) Handle(ctx context.Context, payload Payload) Result {
	switch payload.Kind {
	case KindPostToolUse:
		return s.postToolUse(ctx, payload)
	case KindStop:
		return s.stop(ctx, payload)
	default:
		return Result{}
	}
}

func (s *Service) postToolUse(ctx context.Context, payload Payload) Result {
	if payload.ToolName != "" && !editTools[payload.ToolName] {
		return Result{}
	}
	start := startDir(payload)
	root, err := s.validator.DiscoverRoot(ctx, start)
	if err != nil {
		return Result{}
	}
	rel, absolute, ok := managedRel(root, payload.Cwd, payload.FilePath)
	if !ok {
		return Result{}
	}
	state := s.load(root, payload)
	digest := fileDigest(absolute)
	var diagnostics []document.Diagnostic
	if strings.EqualFold(filepath.Ext(rel), ".md") {
		validation, err := s.validator.ValidateFile(ctx, start, rel)
		if err == nil {
			digest = validation.Digest
			for _, diagnostic := range validation.Diagnostics {
				if diagnostic.Severity == document.SeverityError {
					diagnostics = append(diagnostics, diagnostic)
				}
			}
		}
	}
	state.Touched[rel] = digest
	s.save(state)
	if len(diagnostics) == 0 {
		return Result{}
	}
	return Result{PostToolUseContext: fmt.Sprintf(
		"Dyad: edited document %s is invalid:\n%s\nFix it now; a full validation runs when your turn ends.",
		rel, formatDiagnostics(diagnostics))}
}

func (s *Service) stop(ctx context.Context, payload Payload) Result {
	start := startDir(payload)
	root, err := s.validator.DiscoverRoot(ctx, start)
	if err != nil {
		return Result{}
	}
	state := s.load(root, payload)
	candidates := make(map[string]string, len(state.Touched))
	for rel, digest := range state.Touched {
		candidates[rel] = digest
	}
	changed := false
	for rel, digest := range candidates {
		if clean, known := state.CleanDigests[rel]; !known || clean != digest {
			changed = true
		}
	}
	if s.git != nil {
		if paths, err := s.git.DyadChangedPaths(ctx, root); err == nil {
			for _, rel := range paths {
				if !managedScope(rel) {
					continue
				}
				digest := fileDigest(filepath.Join(root, filepath.FromSlash(rel)))
				candidates[rel] = digest
				if clean, known := state.CleanDigests[rel]; !known || clean != digest {
					changed = true
				}
			}
		}
	}
	if !changed {
		return Result{}
	}
	report, err := s.validator.Validate(ctx, start)
	if err != nil {
		return Result{}
	}
	if report.Valid {
		state.CleanDigests = make(map[string]string, len(candidates))
		for rel, digest := range candidates {
			if digest != "" {
				state.CleanDigests[rel] = digest
			}
		}
		state.Touched = map[string]string{}
		state.BlockedFingerprint = ""
		s.save(state)
		return Result{}
	}
	message := fmt.Sprintf("Dyad validation failed with %d diagnostic(s):\n%s\nRun `dyad validate` for the full report.",
		len(report.Diagnostics), formatDiagnostics(report.Diagnostics))
	fingerprint := diagnosticsFingerprint(report.Diagnostics)
	alreadyBlocked := payload.StopHookActive || fingerprint == state.BlockedFingerprint
	state.BlockedFingerprint = fingerprint
	s.save(state)
	if alreadyBlocked {
		return Result{SystemMessage: message}
	}
	return Result{BlockReason: message}
}

func (s *Service) load(root string, payload Payload) SessionState {
	sessionID := payload.SessionID
	if sessionID == "" {
		sessionID = "no-session"
	}
	if s.store == nil {
		return emptyState(root, sessionID)
	}
	return s.store.Load(root, sessionID)
}

func (s *Service) save(state SessionState) {
	if s.store != nil {
		_ = s.store.Save(state)
	}
}

func startDir(payload Payload) string {
	if payload.Cwd != "" {
		return payload.Cwd
	}
	return "."
}

// managedRel resolves a harness file path to a repository-relative slash
// path and its absolute form, reporting whether it is a managed document.
func managedRel(root, cwd, filePath string) (string, string, bool) {
	if filePath == "" {
		return "", "", false
	}
	absolute := filePath
	if !filepath.IsAbs(absolute) {
		base := cwd
		if base == "" {
			base = "."
		}
		if !filepath.IsAbs(base) {
			joined, err := filepath.Abs(base)
			if err != nil {
				return "", "", false
			}
			base = joined
		}
		absolute = filepath.Join(base, filePath)
	}
	absolute = filepath.Clean(absolute)
	if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
		absolute = resolved
	}
	rel, err := filepath.Rel(root, absolute)
	if err != nil || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".." {
		return "", "", false
	}
	rel = filepath.ToSlash(rel)
	if !managedScope(rel) {
		return "", "", false
	}
	return rel, absolute, true
}

// managedScope reports whether rel is a managed document path: a Markdown
// file under .dyad/ or the workspace manifest.
func managedScope(rel string) bool {
	if rel == ".dyad/manifest.yaml" {
		return true
	}
	return strings.HasPrefix(rel, ".dyad/") && strings.EqualFold(filepath.Ext(rel), ".md")
}

func fileDigest(absolute string) string {
	raw, err := os.ReadFile(absolute)
	if err != nil {
		return ""
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func formatDiagnostics(diagnostics []document.Diagnostic) string {
	lines := make([]string, 0, min(len(diagnostics), 20))
	for _, diagnostic := range diagnostics[:min(len(diagnostics), 20)] {
		location := diagnostic.Path
		if diagnostic.Line > 0 {
			location = fmt.Sprintf("%s:%d", location, diagnostic.Line)
		}
		line := fmt.Sprintf("- %s: %s", location, diagnostic.Message)
		if diagnostic.Remediation != "" {
			line += fmt.Sprintf(" (fix: %s)", diagnostic.Remediation)
		}
		lines = append(lines, line)
	}
	if len(diagnostics) > 20 {
		lines = append(lines, fmt.Sprintf("- ... and %d more", len(diagnostics)-20))
	}
	return strings.Join(lines, "\n")
}

func diagnosticsFingerprint(diagnostics []document.Diagnostic) string {
	parts := make([]string, 0, len(diagnostics))
	for _, diagnostic := range diagnostics {
		parts = append(parts, fmt.Sprintf("%s|%s|%d|%s|%s",
			diagnostic.Code, diagnostic.Path, diagnostic.Line, diagnostic.Field, diagnostic.Message))
	}
	sort.Strings(parts)
	digest := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(digest[:])
}
