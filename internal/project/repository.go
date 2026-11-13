package project

import (
	"context"

	"github.com/albetnov/dyad/internal/core"
)

// Repository persists projects.
type Repository interface {
	// Upsert inserts a project or updates the name of the existing project at
	// the same root path. It returns the canonical stored project.
	Upsert(ctx context.Context, project Project) (Project, error)

	// ByRootPath returns the project registered at an exact root path.
	ByRootPath(ctx context.Context, rootPath string) (Project, error)

	// ByID returns the project with the given identifier.
	ByID(ctx context.Context, id core.ProjectID) (Project, error)

	// List returns every registered project in deterministic display order.
	List(ctx context.Context) ([]Project, error)

	// UpdateDescription replaces the project's Markdown cover text and returns
	// the canonical stored project.
	UpdateDescription(ctx context.Context, id core.ProjectID, description string) (Project, error)
}
