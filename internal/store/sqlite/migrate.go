package sqlite

import (
	"context"
	"fmt"

	"gorm.io/gorm"
)

// Migrate applies additive schema changes. GORM's AutoMigrate does not drop or
// rename columns; those changes require explicit SQL when they become necessary.
func Migrate(ctx context.Context, db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("migrate: nil database")
	}
	// The task owner became optional after attachments shipped. SQLite cannot
	// relax a NOT NULL constraint in place, so rebuild the table before
	// AutoMigrate creates the current indexes and search triggers.
	if err := migrateAttachmentOwner(ctx, db); err != nil {
		return err
	}
	if err := db.WithContext(ctx).AutoMigrate(
		&projectRow{},
		&taskRow{},
		&taskPathScopeRow{},
		&taskAcceptanceCriterionRow{},
		&decisionRow{},
		&decisionPathScopeRow{},
		&questionRow{},
		&questionPathScopeRow{},
		&releaseRow{},
		&attachmentRow{},
		&syncSettingsRow{},
		&mcpReplayRow{},
	); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}
	if err := migrateNumbers(ctx, db); err != nil {
		return err
	}
	if err := migrateRelationships(ctx, db); err != nil {
		return err
	}
	if err := db.WithContext(ctx).Exec(`CREATE TABLE IF NOT EXISTS task_decision_refs (
		project_id INTEGER NOT NULL, task_id INTEGER NOT NULL, decision_id INTEGER NOT NULL, position INTEGER NOT NULL,
		PRIMARY KEY (task_id, decision_id), UNIQUE (task_id, position),
		FOREIGN KEY (project_id, task_id) REFERENCES tasks(project_id, id) DEFERRABLE INITIALLY DEFERRED,
		FOREIGN KEY (project_id, decision_id) REFERENCES decisions(project_id, id) DEFERRABLE INITIALLY DEFERRED
	)`).Error; err != nil {
		return fmt.Errorf("create task decision references: %w", err)
	}
	if err := migrateSearch(ctx, db); err != nil {
		return err
	}
	return nil
}
