package ledgersync

import (
	"context"

	"github.com/albetnov/dyad/internal/core"
)

// Settings records where one project's raw ledger mirror lives.
type Settings struct {
	ProjectID  core.ProjectID
	MirrorPath string
}

// SettingsRepository persists per-project synchronization settings.
type SettingsRepository interface {
	Get(ctx context.Context, projectID core.ProjectID) (Settings, error)
	Upsert(ctx context.Context, settings Settings) error
	Delete(ctx context.Context, projectID core.ProjectID) error
}
