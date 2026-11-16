package sqlite

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

type relationship struct {
	table, column, target string
	sameProject           bool
}

var ledgerRelationships = []relationship{
	{"tasks", "project_id", "projects", false}, {"tasks", "parent_id", "tasks", true}, {"tasks", "release_id", "releases", true}, {"tasks", "partial_reason_decision_id", "decisions", true},
	{"decisions", "project_id", "projects", false}, {"decisions", "supersedes_id", "decisions", true}, {"decisions", "superseded_by_id", "decisions", true},
	{"questions", "project_id", "projects", false}, {"questions", "task_id", "tasks", true}, {"questions", "release_id", "releases", true}, {"questions", "resolution_decision_id", "decisions", true},
	{"releases", "project_id", "projects", false},
	{"attachments", "project_id", "projects", false}, {"attachments", "task_id", "tasks", true}, {"attachments", "superseded_by_id", "attachments", true}, {"attachments", "delta_base_id", "attachments", true},
	{"task_path_scopes", "task_id", "tasks", false}, {"task_acceptance_criteria", "task_id", "tasks", false}, {"decision_path_scopes", "decision_id", "decisions", false}, {"question_path_scopes", "question_id", "questions", false},
	{"sync_settings", "project_id", "projects", false}, {"mcp_replays", "project_id", "projects", false},
}

// migrateRelationships checks all old references before atomically rebuilding
// tables. Deferred keys permit snapshot imports with forward references.
func migrateRelationships(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Connection(func(conn *gorm.DB) (result error) {
		var applied int64
		if err := conn.Raw("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'dyad_relationship_migration'").Scan(&applied).Error; err != nil {
			return err
		}
		if applied != 0 {
			return nil
		}
		if err := conn.Exec("PRAGMA foreign_keys = OFF").Error; err != nil {
			return err
		}
		defer func() {
			if err := conn.WithContext(context.WithoutCancel(ctx)).Exec("PRAGMA foreign_keys = ON").Error; result == nil && err != nil {
				result = err
			}
		}()
		return conn.Transaction(func(tx *gorm.DB) error {
			for _, rel := range ledgerRelationships {
				condition := fmt.Sprintf("p.id = c.%s", rel.column)
				if rel.sameProject {
					condition += " AND p.project_id = c.project_id"
				}
				var count int64
				query := fmt.Sprintf("SELECT count(*) FROM %s c WHERE c.%s IS NOT NULL AND NOT EXISTS (SELECT 1 FROM %s p WHERE %s)", rel.table, rel.column, rel.target, condition)
				if err := tx.Raw(query).Scan(&count).Error; err != nil {
					return fmt.Errorf("check %s.%s: %w", rel.table, rel.column, err)
				}
				if count > 0 {
					return fmt.Errorf("relationship migration: %s.%s has %d missing or cross-project references; repair the ledger before retrying", rel.table, rel.column, count)
				}
			}
			for _, table := range []string{"tasks", "decisions", "questions", "releases", "attachments"} {
				if err := tx.Exec(fmt.Sprintf("CREATE UNIQUE INDEX IF NOT EXISTS idx_%s_project_id ON %s(project_id,id)", table, table)).Error; err != nil {
					return err
				}
			}
			grouped := map[string][]relationship{}
			var tables []string
			for _, rel := range ledgerRelationships {
				if _, ok := grouped[rel.table]; !ok {
					tables = append(tables, rel.table)
				}
				grouped[rel.table] = append(grouped[rel.table], rel)
			}
			for _, table := range tables {
				var sequence int64
				if err := tx.Raw("SELECT COALESCE((SELECT seq FROM sqlite_sequence WHERE name = ?), 0)", table).Scan(&sequence).Error; err != nil {
					return err
				}
				var schema string
				if err := tx.Raw("SELECT sql FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&schema).Error; err != nil {
					return err
				}
				var objects []struct{ SQL string }
				if err := tx.Raw("SELECT sql FROM sqlite_master WHERE tbl_name=? AND type IN ('index','trigger') AND sql IS NOT NULL ORDER BY type,name", table).Scan(&objects).Error; err != nil {
					return err
				}
				begin, end := strings.Index(schema, "("), strings.LastIndex(schema, ")")
				if begin < 0 || end <= begin {
					return fmt.Errorf("invalid schema for %s", table)
				}
				var keys []string
				for _, rel := range grouped[table] {
					cols, refs := rel.column, "id"
					if rel.sameProject {
						cols = "project_id," + cols
						refs = "project_id,id"
					}
					keys = append(keys, fmt.Sprintf("FOREIGN KEY (%s) REFERENCES %s(%s) DEFERRABLE INITIALLY DEFERRED", cols, rel.target, refs))
				}
				temporary := "_dyad_new_" + table
				create := fmt.Sprintf("CREATE TABLE %s %s, %s%s", temporary, schema[begin:end], strings.Join(keys, ", "), schema[end:])
				for _, statement := range []string{create, fmt.Sprintf("INSERT INTO %s SELECT * FROM %s", temporary, table), "DROP TABLE " + table, fmt.Sprintf("ALTER TABLE %s RENAME TO %s", temporary, table)} {
					if err := tx.Exec(statement).Error; err != nil {
						return fmt.Errorf("rebuild %s: %w", table, err)
					}
				}
				if sequence > 0 {
					if err := tx.Exec("UPDATE sqlite_sequence SET seq = MAX(seq, ?) WHERE name = ?", sequence, table).Error; err != nil {
						return err
					}
					if err := tx.Exec("INSERT INTO sqlite_sequence(name, seq) SELECT ?, ? WHERE NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name = ?)", table, sequence, table).Error; err != nil {
						return err
					}
				}
				for _, object := range objects {
					if err := tx.Exec(object.SQL).Error; err != nil {
						return fmt.Errorf("restore %s indexes and triggers: %w", table, err)
					}
				}
			}
			var violations []struct {
				Table  string
				Rowid  int64
				Parent string
			}
			if err := tx.Raw("PRAGMA foreign_key_check").Scan(&violations).Error; err != nil {
				return err
			}
			if len(violations) > 0 {
				return fmt.Errorf("relationship migration: foreign key check failed for %s row %d", violations[0].Table, violations[0].Rowid)
			}
			if err := tx.Exec("CREATE TABLE dyad_relationship_migration (version INTEGER NOT NULL PRIMARY KEY)").Error; err != nil {
				return err
			}
			if err := tx.Exec("INSERT INTO dyad_relationship_migration(version) VALUES (1)").Error; err != nil {
				return err
			}
			return nil
		})
	})
}
