package sqlite

import (
	"context"
	"fmt"

	"gorm.io/gorm"
)

// migrateAttachmentOwner relaxes attachments.task_id to nullable for databases
// created before project-owned files existed. SQLite cannot alter a column's
// nullability, so the table is rebuilt and its rows copied verbatim. Indexes
// and search triggers are recreated by AutoMigrate and migrateSearch after this
// runs; dropping the table drops its indexes and triggers.
func migrateAttachmentOwner(ctx context.Context, db *gorm.DB) error {
	if !db.Migrator().HasTable(&attachmentRow{}) {
		return nil
	}

	type columnInfo struct {
		Name    string
		NotNull int `gorm:"column:notnull"`
	}
	var columns []columnInfo
	if err := db.WithContext(ctx).Raw("PRAGMA table_info(attachments)").Scan(&columns).Error; err != nil {
		return fmt.Errorf("inspect attachments columns: %w", err)
	}

	found := false
	for _, column := range columns {
		if column.Name != "task_id" {
			continue
		}
		found = true
		if column.NotNull == 0 {
			return nil
		}
		break
	}
	if !found {
		return nil
	}

	statements := []string{
		`CREATE TABLE attachments_new (
			id integer PRIMARY KEY AUTOINCREMENT,
			project_id integer NOT NULL,
			task_id integer,
			filename text NOT NULL,
			path text NOT NULL,
			media_type text NOT NULL,
			size integer NOT NULL,
			caption text NOT NULL DEFAULT '',
			content text NOT NULL DEFAULT '',
			created_at datetime NOT NULL
		)`,
		`INSERT INTO attachments_new (id, project_id, task_id, filename, path, media_type, size, caption, content, created_at)
		 SELECT id, project_id, task_id, filename, path, media_type, size, caption, content, created_at FROM attachments`,
		`DROP TABLE attachments`,
		`ALTER TABLE attachments_new RENAME TO attachments`,
	}
	if err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for index, statement := range statements {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("attachments owner migration statement %d: %w", index, err)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	return nil
}
