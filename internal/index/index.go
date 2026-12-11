// Package index builds and queries reconstructable metadata for new Dyad.
package index

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/workspace"
)

const (
	defaultLimit = 20
	maxLimit     = 100
)

var ErrInvalidQuery = errors.New("search query must contain at least one term")

// FileRecord is a rebuildable record for a managed Markdown file or promoted
// text artifact. Invalid source is retained for diagnostics but is not searched.
type FileRecord struct {
	Key              string
	Path             string
	Digest           string
	Kind             string
	ID               string
	Title            string
	Text             string
	Size             int64
	ModifiedAt       time.Time
	Valid            bool
	Sealed           bool
	ParsedJSON       []byte
	ParseDiagnostics []document.Diagnostic
	Diagnostics      []document.Diagnostic
}

// Edge represents a typed relationship between stable document identities.
type Edge struct {
	SourceID string
	TargetID string
	Source   string
	Field    string
	Kind     string
}

// Snapshot is the complete current workspace view persisted in the index.
type Snapshot struct {
	Root             string
	WorkspaceID      string
	Documents        []FileRecord
	Artifacts        []FileRecord
	Edges            []Edge
	Valid            bool
	Diagnostics      []document.Diagnostic
	IndexDiagnostics []document.Diagnostic
}

// State describes the latest synchronized derived index.
type State struct {
	Root             string                `json:"root"`
	WorkspaceID      string                `json:"workspace_id,omitempty"`
	Generation       int64                 `json:"generation"`
	LastSync         time.Time             `json:"last_sync"`
	Documents        int                   `json:"documents"`
	SealedDocuments  int                   `json:"sealed_documents,omitempty"`
	Artifacts        int                   `json:"artifacts"`
	InvalidDocuments int                   `json:"invalid_documents"`
	Edges            int                   `json:"edges"`
	Valid            bool                  `json:"valid"`
	Fresh            bool                  `json:"fresh"`
	Stale            bool                  `json:"stale"`
	Rebuilt          bool                  `json:"rebuilt,omitempty"`
	Diagnostics      []document.Diagnostic `json:"diagnostics"`
	IndexDiagnostics []document.Diagnostic `json:"index_diagnostics"`
}

// Hit is one full-text search result.
type Hit struct {
	ID      string  `json:"id,omitempty"`
	Kind    string  `json:"kind"`
	Path    string  `json:"path"`
	Title   string  `json:"title"`
	Snippet string  `json:"snippet"`
	Rank    float64 `json:"rank"`
	Sealed  bool    `json:"sealed,omitempty"`
}

// SearchResult combines current workspace validity with ranked matches.
type SearchResult struct {
	Query   string `json:"query"`
	State   State  `json:"index"`
	Results []Hit  `json:"results"`
}

// Repository is the persistence boundary for derived metadata.
type Repository interface {
	LoadParsed(context.Context, string, string) (document.Document, []document.Diagnostic, bool, error)
	Synchronize(context.Context, Snapshot) (State, error)
	Search(context.Context, string, int, bool) ([]Hit, error)
	Status(context.Context) (State, error)
	Clear(context.Context) error
}

// StaleIndexError carries the last known state when synchronization or search
// fails, so callers can report that current filesystem data was not indexed.
type StaleIndexError struct {
	State State
	Cause error
}

func (e *StaleIndexError) Error() string { return fmt.Sprintf("workspace index is stale: %v", e.Cause) }
func (e *StaleIndexError) Unwrap() error { return e.Cause }

// Service synchronizes the current filesystem view before exposing indexed data.
type Service struct {
	workspace  *workspace.Service
	repository Repository
}

// NewService constructs an index service for one workspace scanner and store.
func NewService(scanner *workspace.Service, repository Repository) *Service {
	return &Service{workspace: scanner, repository: repository}
}

// SearchOptions controls search inclusion of sealed archive records.
type SearchOptions struct {
	// IncludeArchived includes sealed (cold-tier) records in results.
	// Sealed records are excluded by default (protocol v2, DEC-132).
	IncludeArchived bool
}

// Search validates the query, re-hashes current source files, synchronizes any
// changes, then queries only the current valid hot records.
func (s *Service) Search(ctx context.Context, start, query string, limit int) (SearchResult, error) {
	return s.SearchWithOptions(ctx, start, query, limit, SearchOptions{})
}

// SearchWithOptions is Search with explicit inclusion options.
func (s *Service) SearchWithOptions(ctx context.Context, start, query string, limit int, opts SearchOptions) (SearchResult, error) {
	if strings.TrimSpace(query) == "" {
		return SearchResult{}, ErrInvalidQuery
	}
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	snapshot, err := s.workspace.ReadWithCache(ctx, start, s.repository)
	if err != nil {
		return SearchResult{}, fmt.Errorf("read workspace for search: %w", err)
	}
	state, err := s.repository.Synchronize(ctx, buildSnapshot(snapshot))
	if err != nil {
		stale := s.staleState(ctx, snapshot)
		return SearchResult{Query: query, State: stale}, &StaleIndexError{State: stale, Cause: fmt.Errorf("synchronize workspace index: %w", err)}
	}
	hits, err := s.repository.Search(ctx, query, limit, opts.IncludeArchived)
	if err != nil {
		stale := s.staleState(ctx, snapshot)
		return SearchResult{Query: query, State: stale}, &StaleIndexError{State: stale, Cause: fmt.Errorf("search workspace index: %w", err)}
	}
	return SearchResult{Query: query, State: state, Results: hits}, nil
}

// Status refreshes the derived index from the current checkout and returns its
// counts and diagnostics.
func (s *Service) Status(ctx context.Context, start string) (State, error) {
	snapshot, err := s.workspace.ReadWithCache(ctx, start, s.repository)
	if err != nil {
		return State{}, fmt.Errorf("read workspace for index status: %w", err)
	}
	state, err := s.repository.Synchronize(ctx, buildSnapshot(snapshot))
	if err != nil {
		stale := s.staleState(ctx, snapshot)
		return stale, &StaleIndexError{State: stale, Cause: fmt.Errorf("synchronize workspace index: %w", err)}
	}
	return state, nil
}

// Rebuild discards only derived index records and reconstructs them from source.
func (s *Service) Rebuild(ctx context.Context, start string) (State, error) {
	snapshot, err := s.workspace.Read(ctx, start)
	if err != nil {
		return State{}, fmt.Errorf("read workspace for index rebuild: %w", err)
	}
	if err := s.repository.Clear(ctx); err != nil {
		stale := s.staleState(ctx, snapshot)
		return stale, &StaleIndexError{State: stale, Cause: fmt.Errorf("clear workspace index: %w", err)}
	}
	state, err := s.repository.Synchronize(ctx, buildSnapshot(snapshot))
	if err != nil {
		stale := s.staleState(ctx, snapshot)
		return stale, &StaleIndexError{State: stale, Cause: fmt.Errorf("rebuild workspace index: %w", err)}
	}
	state.Rebuilt = true
	return state, nil
}

func (s *Service) staleState(ctx context.Context, snapshot workspace.Snapshot) State {
	state, err := s.repository.Status(ctx)
	if err != nil {
		state = State{Root: snapshot.Report.Root, WorkspaceID: snapshot.Report.WorkspaceID}
	}
	state.Root = snapshot.Report.Root
	state.WorkspaceID = snapshot.Report.WorkspaceID
	state.Valid = snapshot.Report.Valid
	state.Fresh = false
	state.Stale = true
	state.Diagnostics = append([]document.Diagnostic(nil), snapshot.Report.Diagnostics...)
	state.IndexDiagnostics = append([]document.Diagnostic(nil), snapshot.IndexDiagnostics...)
	state.IndexDiagnostics = append(state.IndexDiagnostics, document.Diagnostic{
		Code: "index_stale", Severity: document.SeverityError, Path: ".dyad",
		Message:     "the derived index could not be refreshed from the current workspace files",
		Remediation: "Run `dyad index rebuild`; workspace documents remain authoritative.",
	})
	return state
}

func buildSnapshot(snapshot workspace.Snapshot) Snapshot {
	result := Snapshot{
		Root:             snapshot.Report.Root,
		WorkspaceID:      snapshot.Report.WorkspaceID,
		Valid:            snapshot.Report.Valid,
		Diagnostics:      append([]document.Diagnostic(nil), snapshot.Report.Diagnostics...),
		IndexDiagnostics: append([]document.Diagnostic(nil), snapshot.IndexDiagnostics...),
	}
	for _, source := range snapshot.Files {
		doc := source.Document
		parsed, _ := json.Marshal(doc)
		fields, _ := json.Marshal(doc.Fields)
		kind := string(doc.Kind)
		if kind == "" {
			kind = "invalid"
		}
		result.Documents = append(result.Documents, FileRecord{
			Key:              "document:" + source.Path,
			Path:             source.Path,
			Digest:           source.Digest,
			Kind:             kind,
			ID:               doc.ID,
			Title:            documentTitle(doc, source.Path),
			Text:             documentText(doc, fields),
			Size:             source.Size,
			ModifiedAt:       source.ModifiedAt,
			Valid:            source.Valid,
			Sealed:           source.Sealed,
			ParsedJSON:       parsed,
			ParseDiagnostics: append([]document.Diagnostic(nil), source.ParseDiagnostics...),
			Diagnostics:      append([]document.Diagnostic(nil), source.Diagnostics...),
		})
	}
	for _, artifact := range snapshot.Artifacts {
		result.Artifacts = append(result.Artifacts, FileRecord{
			Key:        "artifact:" + artifact.Path,
			Path:       artifact.Path,
			Digest:     artifact.Digest,
			Kind:       "artifact",
			ID:         artifact.Path,
			Title:      filepath.Base(artifact.Path),
			Text:       artifact.Text,
			Size:       artifact.Size,
			ModifiedAt: artifact.ModifiedAt,
			Valid:      true,
		})
	}
	allDocs := make([]document.Document, 0, len(snapshot.Documents)+len(snapshot.SealedDocuments))
	allDocs = append(allDocs, snapshot.Documents...)
	allDocs = append(allDocs, snapshot.SealedDocuments...)
	result.Edges = documentEdges(allDocs)
	return result
}

func documentTitle(doc document.Document, path string) string {
	for _, field := range []string{"title", "name", "question", "decision"} {
		if value, ok := doc.Fields[field].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return filepath.Base(path)
}

func documentText(doc document.Document, fields []byte) string {
	parts := make([]string, 0, 3)
	if title := documentTitle(doc, doc.Path); title != "" {
		parts = append(parts, title)
	}
	if len(fields) > 0 && string(fields) != "null" {
		parts = append(parts, string(fields))
	}
	if len(doc.Body) > 0 {
		parts = append(parts, string(doc.Body))
	}
	return strings.Join(parts, "\n")
}

func documentEdges(docs []document.Document) []Edge {
	var edges []Edge
	appendID := func(source document.Document, field, kind, target string) {
		if target == "" {
			return
		}
		edges = append(edges, Edge{SourceID: source.ID, TargetID: target, Source: source.Path, Field: field, Kind: kind})
	}
	appendMany := func(source document.Document, field, kind string, values []string) {
		for _, target := range values {
			appendID(source, field, kind, target)
		}
	}
	for _, doc := range docs {
		fields := doc.Fields
		switch doc.Kind {
		case document.KindContext:
			value, _ := fields["parent_id"].(string)
			appendID(doc, "parent_id", "context_parent", value)
		case document.KindTask:
			value, _ := fields["parent_id"].(string)
			appendID(doc, "parent_id", "task_parent", value)
			appendMany(doc, "depends_on", "dependency", stringValues(fields["depends_on"]))
			appendMany(doc, "decision_refs", "decision_reference", stringValues(fields["decision_refs"]))
			value, _ = fields["release_id"].(string)
			appendID(doc, "release_id", "release_reference", value)
		case document.KindDecision:
			for _, field := range []string{"supersedes_id", "superseded_by_id"} {
				value, _ := fields[field].(string)
				appendID(doc, field, "decision_supersession", value)
			}
		case document.KindQuestion:
			for _, field := range []string{"task_id", "release_id", "resolution_decision_id"} {
				value, _ := fields[field].(string)
				appendID(doc, field, "question_reference", value)
			}
		case document.KindRelease:
			appendMany(doc, "task_ids", "release_task", stringValues(fields["task_ids"]))
			appendMany(doc, "question_ids", "release_question", stringValues(fields["question_ids"]))
		}
		if refs, ok := fields["artifact_refs"].([]any); ok {
			for _, raw := range refs {
				ref, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				path, _ := ref["path"].(string)
				visibility, _ := ref["visibility"].(string)
				if visibility == "durable" && path != "" {
					appendID(doc, "artifact_refs", "artifact_reference", "artifact:"+path)
				}
			}
		}
	}
	return edges
}

func stringValues(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	values := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok && text != "" {
			values = append(values, text)
		}
	}
	return values
}
