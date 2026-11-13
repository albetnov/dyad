package project

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/albetnov/dyad/internal/core"
)

// RegisterInput describes a project registration request.
type RegisterInput struct {
	// Path is the directory to register. An empty path uses the current
	// working directory.
	Path string

	// Name overrides the derived directory name. An empty name preserves the
	// existing project name when the project is already registered.
	Name string
}

// Service implements project registration and resolution.
type Service struct {
	repo     Repository
	onChange core.ChangeHook
}

// NewService constructs a project service.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// SetChangeHook installs a callback invoked after successful ledger writes.
func (s *Service) SetChangeHook(hook core.ChangeHook) { s.onChange = hook }

// Register registers the repository containing input.Path. It is idempotent
// for the same root path.
func (s *Service) Register(ctx context.Context, input RegisterInput) (Project, error) {
	root, err := FindRoot(input.Path)
	if err != nil {
		return Project{}, err
	}

	name := strings.TrimSpace(input.Name)
	existing, err := s.repo.ByRootPath(ctx, root)
	switch {
	case err == nil:
		if name == "" || name == existing.Name {
			return existing, nil
		}
		existing.Name = name
		updated, err := s.repo.Upsert(ctx, existing)
		if err != nil {
			return Project{}, err
		}
		s.onChange.Notify(ctx, updated.ID)
		return updated, nil
	case !errors.Is(err, core.ErrNotFound):
		return Project{}, err
	}

	if name == "" {
		name = DefaultName(root)
	}
	created, err := s.repo.Upsert(ctx, Project{Name: name, RootPath: root})
	if err != nil {
		return Project{}, err
	}
	s.onChange.Notify(ctx, created.ID)
	return created, nil
}

// Get returns one project by identifier.
func (s *Service) Get(ctx context.Context, id core.ProjectID) (Project, error) {
	if !id.Valid() {
		return Project{}, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	found, err := s.repo.ByID(ctx, id)
	if err != nil {
		return Project{}, fmt.Errorf("get project %s: %w", id, err)
	}
	return found, nil
}

// List returns all registered projects in deterministic display order.
func (s *Service) List(ctx context.Context) ([]Project, error) {
	projects, err := s.repo.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}
	return projects, nil
}

// UpdateDescription replaces a project's Markdown cover text. An empty
// description clears the cover. The caller supplies the project identity; no
// root-path resolution is involved.
func (s *Service) UpdateDescription(ctx context.Context, id core.ProjectID, description string) (Project, error) {
	if !id.Valid() {
		return Project{}, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	updated, err := s.repo.UpdateDescription(ctx, id, description)
	if err != nil {
		return Project{}, fmt.Errorf("update project %s description: %w", id, err)
	}
	s.onChange.Notify(ctx, updated.ID)
	return updated, nil
}

// Resolve finds the registered project containing path. It walks up from the
// normalized path until it finds a registered root.
func (s *Service) Resolve(ctx context.Context, path string) (Project, error) {
	abs, err := NormalizePath(path)
	if err != nil {
		return Project{}, err
	}

	current := abs
	for {
		project, err := s.repo.ByRootPath(ctx, current)
		if err == nil {
			return project, nil
		}
		if !errors.Is(err, core.ErrNotFound) {
			return Project{}, err
		}

		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}

	return Project{}, fmt.Errorf("%w: no registered project contains %s", core.ErrNotFound, abs)
}
