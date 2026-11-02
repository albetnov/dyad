package sqlite

import (
	"context"
	"fmt"

	"gorm.io/gorm"
)

// nextProjectNumber allocates the next number for a project-scoped record. It
// must run inside the write transaction that inserts the row, so allocation
// and insert are serialized by SQLite's single writer.
func nextProjectNumber(ctx context.Context, tx *gorm.DB, table string, projectID int64) (int64, error) {
	var next int64
	statement := fmt.Sprintf("SELECT COALESCE(MAX(number), 0) + 1 FROM %s WHERE project_id = ?", table)
	if err := tx.WithContext(ctx).Raw(statement, projectID).Scan(&next).Error; err != nil {
		return 0, fmt.Errorf("allocate %s number: %w", table, err)
	}
	return next, nil
}

// migrateNumbers backfills per-project numbers from existing identifiers and
// then installs the uniqueness guard. Existing records keep the identifier they
// were published under, because ADRs, bundles, and transcripts cite it; only
// records created after the migration draw new numbers from the project's
// counter. AutoMigrate adds the column with a zero default, so the index must
// be created after the backfill.
func migrateNumbers(ctx context.Context, db *gorm.DB) error {
	backfills := []string{
		`UPDATE tasks SET number = id WHERE number = 0`,
		`UPDATE decisions SET number = id WHERE number = 0`,
		`UPDATE questions SET number = id WHERE number = 0`,
		`UPDATE releases SET number = id WHERE number = 0`,
	}
	indexes := []string{
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_tasks_project_number ON tasks(project_id, number)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_decisions_project_number ON decisions(project_id, number)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_questions_project_number ON questions(project_id, number)`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_releases_project_number ON releases(project_id, number)`,
	}

	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, statement := range backfills {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("backfill project numbers: %w", err)
			}
		}
		for _, statement := range indexes {
			if err := tx.Exec(statement).Error; err != nil {
				return fmt.Errorf("create project number index: %w", err)
			}
		}
		return nil
	})
}
