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
	if err := db.WithContext(ctx).AutoMigrate(
		&projectRow{},
		&taskRow{},
		&taskPathScopeRow{},
		&taskAcceptanceCriterionRow{},
		&decisionRow{},
		&decisionPathScopeRow{},
		&questionRow{},
		&questionPathScopeRow{},
	); err != nil {
		return fmt.Errorf("auto migrate: %w", err)
	}
	return nil
}
