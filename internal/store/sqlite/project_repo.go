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
// path, then returns the canonical stored project. The cover description is
// written only on insert; registration never clobbers authored context.
func (r *ProjectRepository) Upsert(ctx context.Context, p project.Project) (project.Project, error) {
	row := projectRow{
		Name:        p.Name,
		Description: p.Description,
		RootPath:    p.RootPath,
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

// ByID returns the project with the given identifier.
func (r *ProjectRepository) ByID(ctx context.Context, id core.ProjectID) (project.Project, error) {
	row, err := gorm.G[projectRow](r.db).
		Where("id = ?", int64(id)).
		First(ctx)
	if err != nil {
		return project.Project{}, translateError(err)
	}
	return projectFromRow(row), nil
}

// List returns every project ordered by case-insensitive name and root path.
func (r *ProjectRepository) List(ctx context.Context) ([]project.Project, error) {
	rows, err := gorm.G[projectRow](r.db).
		Order("name COLLATE NOCASE ASC, root_path ASC").
		Find(ctx)
	if err != nil {
		return nil, translateError(err)
	}
	projects := make([]project.Project, len(rows))
	for i, row := range rows {
		projects[i] = projectFromRow(row)
	}
	return projects, nil
}

// UpdateDescription replaces the project's Markdown cover text.
func (r *ProjectRepository) UpdateDescription(ctx context.Context, id core.ProjectID, description string) (project.Project, error) {
	if _, err := gorm.G[projectRow](r.db).
		Where("id = ?", int64(id)).
		Update(ctx, "description", description); err != nil {
		return project.Project{}, translateError(err)
	}
	return r.ByID(ctx, id)
}

func projectFromRow(row projectRow) project.Project {
	return project.Project{
		ID:          core.ProjectID(row.ID),
		Name:        row.Name,
		Description: row.Description,
		RootPath:    row.RootPath,
		CreatedAt:   row.CreatedAt,
	}
}
