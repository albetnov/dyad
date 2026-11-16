// Package search exposes Dyad's cross-project full-text search.
package search

import (
	"context"
	"fmt"
	"strings"

	"github.com/albetnov/dyad/internal/core"
)

// Kind identifies the record family a search result belongs to.
type Kind string

const (
	// KindTask matches task titles and descriptions.
	KindTask Kind = "task"
	// KindDecision matches architectural decision records.
	KindDecision Kind = "decision"
	// KindQuestion matches open and resolved questions.
	KindQuestion Kind = "question"
	// KindAttachment matches attachment filenames, captions, and text specs.
	KindAttachment Kind = "attachment"
)

// Valid reports whether the kind is a known record family.
func (k Kind) Valid() bool {
	switch k {
	case KindTask, KindDecision, KindQuestion, KindAttachment:
		return true
	default:
		return false
	}
}

// ParseKind parses a record family name.
func ParseKind(value string) (Kind, error) {
	kind := Kind(strings.ToLower(strings.TrimSpace(value)))
	if !kind.Valid() {
		return "", fmt.Errorf("%w: invalid search kind %q", core.ErrInvalidInput, value)
	}
	return kind, nil
}

// Result is one cross-project match.
type Result struct {
	Kind        Kind
	ID          string
	ProjectID   core.ProjectID
	ProjectName string
	Title       string
	Snippet     string
	Status      string
}

// Query filters a search.
type Query struct {
	Text      string
	Kind      *Kind
	ProjectID *core.ProjectID
	Limit     int
	Offset    int
}

// Service implements search use cases.
type Service struct {
	repo Repository
}

// NewService constructs a search service.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// Input describes one search request.
type Input struct {
	Text      string
	Kind      string
	ProjectID *core.ProjectID
	Limit     int
	Offset    int
}

// Search validates the request and returns ranked matches.
func (s *Service) Search(ctx context.Context, input Input) ([]Result, error) {
	text := strings.TrimSpace(input.Text)
	if text == "" {
		return nil, fmt.Errorf("%w: search query is required", core.ErrInvalidInput)
	}

	var kind *Kind
	if strings.TrimSpace(input.Kind) != "" {
		parsed, err := ParseKind(input.Kind)
		if err != nil {
			return nil, err
		}
		kind = &parsed
	}

	limit := input.Limit
	if limit == 0 {
		limit = 20
	}
	if limit < 0 || limit > 100 {
		return nil, fmt.Errorf("%w: search limit must be between 1 and 100", core.ErrInvalidInput)
	}
	if input.Offset < 0 {
		return nil, fmt.Errorf("%w: search offset cannot be negative", core.ErrInvalidInput)
	}

	if input.ProjectID != nil && !input.ProjectID.Valid() {
		return nil, fmt.Errorf("%w: project id is invalid", core.ErrInvalidInput)
	}

	results, err := s.repo.Search(ctx, Query{
		Text:      text,
		Kind:      kind,
		ProjectID: input.ProjectID,
		Limit:     limit,
		Offset:    input.Offset,
	})
	if err != nil {
		return nil, fmt.Errorf("search records: %w", err)
	}
	return results, nil
}
