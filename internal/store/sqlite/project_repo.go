package sqlite

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
)

// ProjectRepository is the GORM-backed project repository.
type ProjectRepository struct {
	db *gorm.DB
}

// NewProjectRepository constructs a project repository.
func NewProjectRepository(db *gorm.DB) *ProjectRepository {
	return &ProjectRepository{db: db}
}

var _ project.Repository = (*ProjectRepository)(nil)

// Upsert inserts a project or updates the name of the project at the same root
// path, then returns the canonical stored project.
func (r *ProjectRepository) Upsert(ctx context.Context, p project.Project) (project.Project, error) {
	row := projectRow{
		Name:     p.Name,
		RootPath: p.RootPath,
	}

	err := gorm.G[projectRow](r.db, clause.OnConflict{
		Columns:   []clause.Column{{Name: "root_path"}},
		DoUpdates: clause.Assignments(map[string]any{"name": row.Name}),
	}).Create(ctx, &row)
	if err != nil {
		return project.Project{}, translateError(err)
	}

	return r.ByRootPath(ctx, p.RootPath)
}

// ByRootPath returns the project registered at an exact root path.
func (r *ProjectRepository) ByRootPath(ctx context.Context, rootPath string) (project.Project, error) {
	row, err := gorm.G[projectRow](r.db).
		Where("root_path = ?", rootPath).
		First(ctx)
	if err != nil {
		return project.Project{}, translateError(err)
	}
	return projectFromRow(row), nil
}

func projectFromRow(row projectRow) project.Project {
	return project.Project{
		ID:        core.ProjectID(row.ID),
		Name:      row.Name,
		RootPath:  row.RootPath,
		CreatedAt: row.CreatedAt,
	}
}
