package project

import "context"

// Repository persists projects.
type Repository interface {
	// Upsert inserts a project or updates the name of the existing project at
	// the same root path. It returns the canonical stored project.
	Upsert(ctx context.Context, project Project) (Project, error)

	// ByRootPath returns the project registered at an exact root path.
	ByRootPath(ctx context.Context, rootPath string) (Project, error)
}
