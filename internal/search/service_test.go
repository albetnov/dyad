package search

import (
	"context"
	"errors"
	"testing"

	"github.com/albetnov/dyad/internal/core"
)

type fakeRepository struct {
	results []Result
	err     error
	got     Query
}

func (f *fakeRepository) Search(_ context.Context, query Query) ([]Result, error) {
	f.got = query
	return f.results, f.err
}

func TestSearchValidatesAndNormalizes(t *testing.T) {
	repo := &fakeRepository{results: []Result{{Kind: KindTask, ID: "TSK-1"}}}
	service := NewService(repo)

	results, err := service.Search(context.Background(), Input{Text: "  oauth  "})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("results = %+v", results)
	}
	if repo.got.Text != "oauth" || repo.got.Limit != 20 || repo.got.Kind != nil || repo.got.ProjectID != nil {
		t.Fatalf("query = %+v", repo.got)
	}
}

func TestSearchFilters(t *testing.T) {
	repo := &fakeRepository{}
	service := NewService(repo)
	projectID := core.ProjectID(3)

	_, err := service.Search(context.Background(), Input{
		Text:      "auth",
		Kind:      "decision",
		ProjectID: &projectID,
		Limit:     5,
	})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if repo.got.Kind == nil || *repo.got.Kind != KindDecision {
		t.Fatalf("kind = %v", repo.got.Kind)
	}
	if repo.got.ProjectID == nil || *repo.got.ProjectID != projectID {
		t.Fatalf("project = %v", repo.got.ProjectID)
	}
	if repo.got.Limit != 5 {
		t.Fatalf("limit = %d", repo.got.Limit)
	}
}

func TestSearchErrors(t *testing.T) {
	tests := []struct {
		name    string
		input   Input
		repoErr error
		wantErr error
		want    string
	}{
		{name: "empty query", input: Input{Text: "  "}, wantErr: core.ErrInvalidInput},
		{name: "invalid kind", input: Input{Text: "auth", Kind: "release"}, wantErr: core.ErrInvalidInput},
		{name: "negative limit", input: Input{Text: "auth", Limit: -1}, wantErr: core.ErrInvalidInput},
		{name: "limit too high", input: Input{Text: "auth", Limit: 101}, wantErr: core.ErrInvalidInput},
		{name: "repository failure", input: Input{Text: "auth"}, repoErr: errors.New("boom"), want: "search records: boom"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := NewService(&fakeRepository{err: tt.repoErr})
			_, err := service.Search(context.Background(), tt.input)
			if err == nil {
				t.Fatal("Search() error = nil, want error")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if tt.want != "" && err.Error() != tt.want {
				t.Fatalf("error = %q, want %q", err, tt.want)
			}
		})
	}
}
