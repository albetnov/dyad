package sqlite

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/release"
)

// ReleaseRepository is the GORM-backed release repository.
type ReleaseRepository struct {
	db *gorm.DB
}

// NewReleaseRepository constructs a release repository.
func NewReleaseRepository(db *gorm.DB) *ReleaseRepository {
	return &ReleaseRepository{db: db}
}

var _ release.Repository = (*ReleaseRepository)(nil)

// Create inserts a planned release milestone.
func (r *ReleaseRepository) Create(ctx context.Context, item release.Release) (release.Release, error) {
	var createdID core.ReleaseID
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row := releaseRowFromRelease(item)
		number, err := nextProjectNumber(ctx, tx, "releases", int64(item.ProjectID))
		if err != nil {
			return err
		}
		row.Number = number
		if err := gorm.G[releaseRow](tx).Create(ctx, &row); err != nil {
			return err
		}
		createdID = core.ReleaseID(row.ID)
		return nil
	})
	if err != nil {
		return release.Release{}, translateError(err)
	}
	return r.Get(ctx, createdID)
}

// Get returns a release by ID.
func (r *ReleaseRepository) Get(ctx context.Context, id core.ReleaseID) (release.Release, error) {
	row, err := gorm.G[releaseRow](r.db).
		Where("id = ?", int64(id)).
		First(ctx)
	if err != nil {
		return release.Release{}, translateError(err)
	}
	return releaseFromRow(row), nil
}

// GetByNumber returns a project's release by its project-local number.
func (r *ReleaseRepository) GetByNumber(ctx context.Context, projectID core.ProjectID, number core.ReleaseNumber) (release.Release, error) {
	row, err := gorm.G[releaseRow](r.db).
		Where("project_id = ? AND number = ?", int64(projectID), int64(number)).
		First(ctx)
	if err != nil {
		return release.Release{}, translateError(err)
	}
	return releaseFromRow(row), nil
}

// List returns releases for a project, optionally filtered by status.
func (r *ReleaseRepository) List(ctx context.Context, projectID core.ProjectID, status *release.Status) ([]release.Release, error) {
	query := gorm.G[releaseRow](r.db).
		Where("project_id = ?", int64(projectID))
	if status != nil {
		query = query.Where("status = ?", string(*status))
	}

	rows, err := query.Order("id ASC").Find(ctx)
	if err != nil {
		return nil, translateError(err)
	}

	releases := make([]release.Release, 0, len(rows))
	for _, row := range rows {
		releases = append(releases, releaseFromRow(row))
	}
	return releases, nil
}

// Cut atomically applies a planned-to-cut transition and records the cut.
func (r *ReleaseRepository) Cut(ctx context.Context, id core.ReleaseID, from release.Status, update release.CutUpdate, at time.Time) (release.Release, error) {
	columns := map[string]any{
		"status":     string(release.StatusCut),
		"forced":     update.Forced,
		"cut_at":     at,
		"updated_at": at,
	}
	if update.GitCommit != nil {
		columns["git_commit"] = *update.GitCommit
	}
	if update.GitTag != nil {
		columns["git_tag"] = *update.GitTag
	}
	if update.GitRemoteURL != nil {
		columns["git_remote_url"] = *update.GitRemoteURL
	}

	result := r.db.WithContext(ctx).
		Model(&releaseRow{}).
		Where("id = ? AND status = ?", int64(id), string(from)).
		UpdateColumns(columns)
	if result.Error != nil {
		return release.Release{}, translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		if _, err := r.Get(ctx, id); err != nil {
			return release.Release{}, err
		}
		return release.Release{}, fmt.Errorf("%w: release %s status changed", core.ErrConflict, id)
	}
	return r.Get(ctx, id)
}

func releaseRowFromRelease(item release.Release) releaseRow {
	return releaseRow{
		ID:           int64(item.ID),
		ProjectID:    int64(item.ProjectID),
		Number:       int64(item.Number),
		Name:         item.Name,
		VersionTag:   item.VersionTag,
		GitCommit:    item.GitCommit,
		GitTag:       item.GitTag,
		GitRemoteURL: item.GitRemoteURL,
		Status:       string(item.Status),
		Forced:       item.Forced,
		CutAt:        cloneTime(item.CutAt),
		CreatedAt:    item.CreatedAt,
		UpdatedAt:    item.UpdatedAt,
	}
}

func releaseFromRow(row releaseRow) release.Release {
	return release.Release{
		ID:           core.ReleaseID(row.ID),
		ProjectID:    core.ProjectID(row.ProjectID),
		Number:       core.ReleaseNumber(row.Number),
		Name:         row.Name,
		VersionTag:   row.VersionTag,
		GitCommit:    row.GitCommit,
		GitTag:       row.GitTag,
		GitRemoteURL: row.GitRemoteURL,
		Status:       release.Status(row.Status),
		Forced:       row.Forced,
		CutAt:        cloneTime(row.CutAt),
		CreatedAt:    row.CreatedAt,
		UpdatedAt:    row.UpdatedAt,
	}
}
