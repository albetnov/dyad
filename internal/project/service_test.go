package project

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/albetnov/dyad/internal/core"
)

type fakeRepository struct {
	projects map[string]Project
	nextID   core.ProjectID
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{projects: make(map[string]Project)}
}

func (r *fakeRepository) ByRootPath(_ context.Context, rootPath string) (Project, error) {
	project, ok := r.projects[rootPath]
	if !ok {
		return Project{}, core.ErrNotFound
	}
	return project, nil
}

func (r *fakeRepository) ByID(_ context.Context, id core.ProjectID) (Project, error) {
	for _, project := range r.projects {
		if project.ID == id {
			return project, nil
		}
	}
	return Project{}, core.ErrNotFound
}

func (r *fakeRepository) List(_ context.Context) ([]Project, error) {
	projects := make([]Project, 0, len(r.projects))
	for _, item := range r.projects {
		projects = append(projects, item)
	}
	return projects, nil
}

func (r *fakeRepository) UpdateDescription(_ context.Context, id core.ProjectID, description string) (Project, error) {
	for root, project := range r.projects {
		if project.ID == id {
			project.Description = description
			r.projects[root] = project
			return project, nil
		}
	}
	return Project{}, core.ErrNotFound
}

func (r *fakeRepository) Upsert(_ context.Context, project Project) (Project, error) {
	if existing, ok := r.projects[project.RootPath]; ok {
		existing.Name = project.Name
		r.projects[project.RootPath] = existing
		return existing, nil
	}

	r.nextID++
	project.ID = r.nextID
	r.projects[project.RootPath] = project
	return project, nil
}

func makeGitRepository(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatalf("create .git directory: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o600); err != nil {
		t.Fatalf("write git HEAD: %v", err)
	}

	normalized, err := NormalizePath(root)
	if err != nil {
		t.Fatalf("NormalizePath() error = %v", err)
	}
	return normalized
}

func TestRegisterDefaultsName(t *testing.T) {
	repo := newFakeRepository()
	service := NewService(repo)
	root := makeGitRepository(t)

	got, err := service.Register(context.Background(), RegisterInput{Path: root})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if got.Name != filepath.Base(root) {
		t.Fatalf("Name = %q, want %q", got.Name, filepath.Base(root))
	}
	if got.RootPath != root {
		t.Fatalf("RootPath = %q, want %q", got.RootPath, root)
	}
	if got.ID == 0 {
		t.Fatal("ID = 0, want a non-zero project ID")
	}
}

func TestRegisterIdempotent(t *testing.T) {
	repo := newFakeRepository()
	service := NewService(repo)
	root := makeGitRepository(t)

	first, err := service.Register(context.Background(), RegisterInput{Path: root})
	if err != nil {
		t.Fatalf("first Register() error = %v", err)
	}
	second, err := service.Register(context.Background(), RegisterInput{Path: root})
	if err != nil {
		t.Fatalf("second Register() error = %v", err)
	}

	if first.ID != second.ID {
		t.Fatalf("IDs differ: first=%v second=%v", first.ID, second.ID)
	}
	if len(repo.projects) != 1 {
		t.Fatalf("stored projects = %d, want 1", len(repo.projects))
	}
}

func TestRegisterPreservesExistingName(t *testing.T) {
	repo := newFakeRepository()
	service := NewService(repo)
	root := makeGitRepository(t)

	if _, err := service.Register(context.Background(), RegisterInput{Path: root, Name: "Custom"}); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	got, err := service.Register(context.Background(), RegisterInput{Path: root})
	if err != nil {
		t.Fatalf("second Register() error = %v", err)
	}
	if got.Name != "Custom" {
		t.Fatalf("Name = %q, want Custom", got.Name)
	}
}

func TestRegisterUpdatesName(t *testing.T) {
	repo := newFakeRepository()
	service := NewService(repo)
	root := makeGitRepository(t)

	first, err := service.Register(context.Background(), RegisterInput{Path: root})
	if err != nil {
		t.Fatalf("first Register() error = %v", err)
	}
	second, err := service.Register(context.Background(), RegisterInput{Path: root, Name: "Renamed"})
	if err != nil {
		t.Fatalf("second Register() error = %v", err)
	}

	if first.ID != second.ID {
		t.Fatalf("IDs differ: first=%v second=%v", first.ID, second.ID)
	}
	if second.Name != "Renamed" {
		t.Fatalf("Name = %q, want Renamed", second.Name)
	}
}

func TestResolveFromNestedDirectory(t *testing.T) {
	repo := newFakeRepository()
	service := NewService(repo)
	root := makeGitRepository(t)

	registered, err := service.Register(context.Background(), RegisterInput{Path: root})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	nested := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("create nested directory: %v", err)
	}

	got, err := service.Resolve(context.Background(), nested)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if got.ID != registered.ID {
		t.Fatalf("Resolve() ID = %v, want %v", got.ID, registered.ID)
	}
}

func TestResolveNotFound(t *testing.T) {
	service := NewService(newFakeRepository())

	_, err := service.Resolve(context.Background(), t.TempDir())
	if err == nil {
		t.Fatal("Resolve() error = nil, want error")
	}
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Resolve() error = %v, want ErrNotFound", err)
	}
}

func TestUpdateDescription(t *testing.T) {
	repo := newFakeRepository()
	service := NewService(repo)
	root := makeGitRepository(t)
	registered, err := service.Register(context.Background(), RegisterInput{Path: root})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	updated, err := service.UpdateDescription(context.Background(), registered.ID, "## Context\n\nLocal-first ledger.")
	if err != nil {
		t.Fatalf("UpdateDescription() error = %v", err)
	}
	if updated.Description != "## Context\n\nLocal-first ledger." {
		t.Fatalf("Description = %q", updated.Description)
	}

	cleared, err := service.UpdateDescription(context.Background(), registered.ID, "")
	if err != nil {
		t.Fatalf("clear UpdateDescription() error = %v", err)
	}
	if cleared.Description != "" {
		t.Fatalf("cleared Description = %q, want empty", cleared.Description)
	}
}

func TestUpdateDescriptionRequiresProjectID(t *testing.T) {
	service := NewService(newFakeRepository())
	if _, err := service.UpdateDescription(context.Background(), 0, "text"); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("UpdateDescription() error = %v, want ErrInvalidInput", err)
	}
}
