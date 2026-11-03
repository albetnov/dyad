package sqlite

import (
	"context"

	"gorm.io/gorm"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/ledgersync"
)

type syncSettingsRow struct {
	ProjectID  int64  `gorm:"primaryKey;autoIncrement:false"`
	MirrorPath string `gorm:"not null"`
}

func (syncSettingsRow) TableName() string { return "sync_settings" }

// SyncSettingsRepository is the GORM-backed ledger sync settings store.
type SyncSettingsRepository struct {
	db *gorm.DB
}

// NewSyncSettingsRepository constructs a sync settings repository.
func NewSyncSettingsRepository(db *gorm.DB) *SyncSettingsRepository {
	return &SyncSettingsRepository{db: db}
}

var _ ledgersync.SettingsRepository = (*SyncSettingsRepository)(nil)

// Get returns one project's synchronization settings.
func (r *SyncSettingsRepository) Get(ctx context.Context, projectID core.ProjectID) (ledgersync.Settings, error) {
	row, err := gorm.G[syncSettingsRow](r.db).
		Where("project_id = ?", int64(projectID)).
		First(ctx)
	if err != nil {
		return ledgersync.Settings{}, translateError(err)
	}
	return ledgersync.Settings{
		ProjectID:  core.ProjectID(row.ProjectID),
		MirrorPath: row.MirrorPath,
	}, nil
}

// Upsert inserts or replaces one project's synchronization settings.
func (r *SyncSettingsRepository) Upsert(ctx context.Context, settings ledgersync.Settings) error {
	row := syncSettingsRow{
		ProjectID:  int64(settings.ProjectID),
		MirrorPath: settings.MirrorPath,
	}
	if err := r.db.WithContext(ctx).Save(&row).Error; err != nil {
		return translateError(err)
	}
	return nil
}

// Delete removes one project's synchronization settings. A missing row is not
// an error.
func (r *SyncSettingsRepository) Delete(ctx context.Context, projectID core.ProjectID) error {
	if _, err := gorm.G[syncSettingsRow](r.db).
		Where("project_id = ?", int64(projectID)).
		Delete(ctx); err != nil {
		return translateError(err)
	}
	return nil
}
