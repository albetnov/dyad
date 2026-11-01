package sqlite

import (
	"context"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// searchIndexSQL creates the shared FTS5 table. kind, record_id, and project_id
// are metadata columns; title and body are the searchable text.
const searchIndexSQL = `CREATE VIRTUAL TABLE IF NOT EXISTS search_index USING fts5(
	kind UNINDEXED,
	record_id UNINDEXED,
	project_id UNINDEXED,
	title,
	body,
	tokenize = 'unicode61 remove_diacritics 2'
)`

// searchTriggers keep the index current for every write path, including writes
// made outside the feature services.
var searchTriggers = []string{
	`CREATE TRIGGER search_tasks_ai AFTER INSERT ON tasks BEGIN
		INSERT INTO search_index(kind, record_id, project_id, title, body)
		VALUES ('task', NEW.id, NEW.project_id, NEW.title, NEW.description);
	END`,
	`CREATE TRIGGER search_tasks_au AFTER UPDATE ON tasks BEGIN
		DELETE FROM search_index WHERE kind = 'task' AND record_id = OLD.id;
		INSERT INTO search_index(kind, record_id, project_id, title, body)
		VALUES ('task', NEW.id, NEW.project_id, NEW.title, NEW.description);
	END`,
	`CREATE TRIGGER search_tasks_ad AFTER DELETE ON tasks BEGIN
		DELETE FROM search_index WHERE kind = 'task' AND record_id = OLD.id;
	END`,
	`CREATE TRIGGER search_decisions_ai AFTER INSERT ON decisions BEGIN
		INSERT INTO search_index(kind, record_id, project_id, title, body)
		VALUES ('decision', NEW.id, NEW.project_id, NEW.title,
			NEW.context || ' ' || NEW.options_json || ' ' || NEW.decision || ' ' || NEW.consequences);
	END`,
	`CREATE TRIGGER search_decisions_au AFTER UPDATE ON decisions BEGIN
		DELETE FROM search_index WHERE kind = 'decision' AND record_id = OLD.id;
		INSERT INTO search_index(kind, record_id, project_id, title, body)
		VALUES ('decision', NEW.id, NEW.project_id, NEW.title,
			NEW.context || ' ' || NEW.options_json || ' ' || NEW.decision || ' ' || NEW.consequences);
	END`,
	`CREATE TRIGGER search_decisions_ad AFTER DELETE ON decisions BEGIN
		DELETE FROM search_index WHERE kind = 'decision' AND record_id = OLD.id;
	END`,
	`CREATE TRIGGER search_questions_ai AFTER INSERT ON questions BEGIN
		INSERT INTO search_index(kind, record_id, project_id, title, body)
		VALUES ('question', NEW.id, NEW.project_id, NEW.question, NEW.context);
	END`,
	`CREATE TRIGGER search_questions_au AFTER UPDATE ON questions BEGIN
		DELETE FROM search_index WHERE kind = 'question' AND record_id = OLD.id;
		INSERT INTO search_index(kind, record_id, project_id, title, body)
		VALUES ('question', NEW.id, NEW.project_id, NEW.question, NEW.context);
	END`,
	`CREATE TRIGGER search_questions_ad AFTER DELETE ON questions BEGIN
		DELETE FROM search_index WHERE kind = 'question' AND record_id = OLD.id;
	END`,
	`CREATE TRIGGER search_attachments_ai AFTER INSERT ON attachments BEGIN
		INSERT INTO search_index(kind, record_id, project_id, title, body)
		VALUES ('attachment', NEW.id, NEW.project_id, NEW.filename,
			NEW.caption || ' ' || NEW.content);
	END`,
	`CREATE TRIGGER search_attachments_au AFTER UPDATE ON attachments BEGIN
		DELETE FROM search_index WHERE kind = 'attachment' AND record_id = OLD.id;
		INSERT INTO search_index(kind, record_id, project_id, title, body)
		VALUES ('attachment', NEW.id, NEW.project_id, NEW.filename,
			NEW.caption || ' ' || NEW.content);
	END`,
	`CREATE TRIGGER search_attachments_ad AFTER DELETE ON attachments BEGIN
		DELETE FROM search_index WHERE kind = 'attachment' AND record_id = OLD.id;
	END`,
}

var searchPopulate = []string{
	`INSERT INTO search_index(kind, record_id, project_id, title, body)
	 SELECT 'task', id, project_id, title, description FROM tasks`,
	`INSERT INTO search_index(kind, record_id, project_id, title, body)
	 SELECT 'decision', id, project_id, title,
	 	context || ' ' || options_json || ' ' || decision || ' ' || consequences FROM decisions`,
	`INSERT INTO search_index(kind, record_id, project_id, title, body)
	 SELECT 'question', id, project_id, question, context FROM questions`,
	`INSERT INTO search_index(kind, record_id, project_id, title, body)
	 SELECT 'attachment', id, project_id, filename, caption || ' ' || content FROM attachments`,
}

// migrateSearch creates the FTS5 index and its triggers, then seeds the index
// once so ledgers written before search existed become searchable.
func migrateSearch(ctx context.Context, db *gorm.DB) error {
	if err := db.WithContext(ctx).Exec(searchIndexSQL).Error; err != nil {
		return fmt.Errorf("create search index: %w", err)
	}

	for i, statement := range searchTriggers {
		name := searchTriggerName(statement)
		if err := db.WithContext(ctx).Exec("DROP TRIGGER IF EXISTS " + name).Error; err != nil {
			return fmt.Errorf("drop search trigger %s: %w", name, err)
		}
		if err := db.WithContext(ctx).Exec(statement).Error; err != nil {
			return fmt.Errorf("create search trigger %d: %w", i, err)
		}
	}

	var count int64
	if err := db.WithContext(ctx).Raw("SELECT count(*) FROM search_index").Scan(&count).Error; err != nil {
		return fmt.Errorf("count search index: %w", err)
	}
	if count > 0 {
		return nil
	}

	for i, statement := range searchPopulate {
		if err := db.WithContext(ctx).Exec(statement).Error; err != nil {
			return fmt.Errorf("seed search index statement %d: %w", i, err)
		}
	}
	return nil
}

func searchTriggerName(statement string) string {
	const prefix = "CREATE TRIGGER "
	if !strings.HasPrefix(statement, prefix) {
		return ""
	}
	name := statement[len(prefix):]
	if end := strings.IndexByte(name, ' '); end >= 0 {
		return name[:end]
	}
	return name
}
