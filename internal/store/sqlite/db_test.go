package sqlite

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/albetnov/dyad/internal/core"
)

var testNow = time.Date(2026, 10, 30, 12, 0, 0, 0, time.UTC)

func testClock() core.Clock {
	return core.ClockFunc(func() time.Time { return testNow })
}

func openTestDB(t *testing.T) *DB {
	t.Helper()

	db, err := Open(context.Background(), Options{
		Path:   filepath.Join(t.TempDir(), "dyad.db"),
		Clock:  testClock(),
		Logger: logger.Discard,
	})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})
	return db
}

func TestOpenMigrate(t *testing.T) {
	db := openTestDB(t)

	if !db.Gorm.Migrator().HasTable(&projectRow{}) {
		t.Fatal("projects table was not created")
	}
	if !db.Gorm.Migrator().HasTable(&taskRow{}) {
		t.Fatal("tasks table was not created")
	}
	if !db.Gorm.Migrator().HasTable(&taskPathScopeRow{}) {
		t.Fatal("task_path_scopes table was not created")
	}
	if !db.Gorm.Migrator().HasTable(&taskAcceptanceCriterionRow{}) {
		t.Fatal("task_acceptance_criteria table was not created")
	}
	if !db.Gorm.Migrator().HasTable(&decisionRow{}) {
		t.Fatal("decisions table was not created")
	}
	if !db.Gorm.Migrator().HasTable(&decisionPathScopeRow{}) {
		t.Fatal("decision_path_scopes table was not created")
	}
	if !db.Gorm.Migrator().HasTable(&questionRow{}) {
		t.Fatal("questions table was not created")
	}
	if !db.Gorm.Migrator().HasTable(&questionPathScopeRow{}) {
		t.Fatal("question_path_scopes table was not created")
	}
	if !db.Gorm.Migrator().HasTable(&attachmentRow{}) {
		t.Fatal("attachments table was not created")
	}
	if !db.Gorm.Migrator().HasIndex(&attachmentRow{}, "idx_attachments_project_task") {
		t.Fatal("attachments project/task index was not created")
	}
	if !db.Gorm.Migrator().HasColumn(&projectRow{}, "RootPath") {
		t.Fatal("projects.root_path column was not created")
	}
	if !db.Gorm.Migrator().HasIndex(&projectRow{}, "idx_projects_root_path") {
		t.Fatal("projects root path unique index was not created")
	}
	if !db.Gorm.Migrator().HasIndex(&taskRow{}, "idx_tasks_project_status") {
		t.Fatal("tasks project/status index was not created")
	}
	if !db.Gorm.Migrator().HasIndex(&taskPathScopeRow{}, "idx_task_path_scopes_task_position") {
		t.Fatal("task path scope index was not created")
	}
	if !db.Gorm.Migrator().HasIndex(&taskAcceptanceCriterionRow{}, "idx_task_acceptance_criteria_task_position") {
		t.Fatal("task acceptance criterion index was not created")
	}
	if !db.Gorm.Migrator().HasIndex(&decisionRow{}, "idx_decisions_project_status") {
		t.Fatal("decisions project/status index was not created")
	}
	if !db.Gorm.Migrator().HasIndex(&decisionPathScopeRow{}, "idx_decision_path_scopes_decision_position") {
		t.Fatal("decision path scope index was not created")
	}
	if !db.Gorm.Migrator().HasIndex(&questionRow{}, "idx_questions_project_status") {
		t.Fatal("questions project/status index was not created")
	}
	if !db.Gorm.Migrator().HasIndex(&questionPathScopeRow{}, "idx_question_path_scopes_question_position") {
		t.Fatal("question path scope index was not created")
	}

	var searchTable string
	if err := db.Gorm.Raw("SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'search_index'").Scan(&searchTable).Error; err != nil {
		t.Fatalf("read search_index table: %v", err)
	}
	if searchTable != "search_index" {
		t.Fatal("search_index FTS5 table was not created")
	}

	var triggerCount int64
	if err := db.Gorm.Raw("SELECT count(*) FROM sqlite_master WHERE type = 'trigger' AND name LIKE 'search_%'").Scan(&triggerCount).Error; err != nil {
		t.Fatalf("count search triggers: %v", err)
	}
	if triggerCount != 12 {
		t.Fatalf("search triggers = %d, want 12", triggerCount)
	}

	var journalMode string
	if err := db.Gorm.Raw("PRAGMA journal_mode").Scan(&journalMode).Error; err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if !strings.EqualFold(journalMode, "wal") {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}

	var foreignKeys int
	if err := db.Gorm.Raw("PRAGMA foreign_keys").Scan(&foreignKeys).Error; err != nil {
		t.Fatalf("read foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, want 1", foreignKeys)
	}
}

func TestOpenReadOnlyDoesNotMigrateOrWrite(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "classic.db")
	created, err := Open(ctx, Options{Path: path, Logger: logger.Discard})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	if err := created.Close(); err != nil {
		t.Fatalf("close created database: %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	readOnly, err := OpenReadOnly(ctx, Options{Path: path, Logger: logger.Discard})
	if err != nil {
		t.Fatalf("OpenReadOnly() error = %v", err)
	}
	if err := readOnly.Gorm.Exec("CREATE TABLE should_not_write (id INTEGER)").Error; err == nil {
		t.Fatal("read-only database accepted a write")
	}
	if err := readOnly.Close(); err != nil {
		t.Fatalf("close read-only database: %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("read-only open changed the SQLite database bytes")
	}
}

func TestOpenReadOnlyDoesNotCreateMissingDatabaseParent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "classic.db")
	if _, err := OpenReadOnly(context.Background(), Options{Path: path, Logger: logger.Discard}); err == nil {
		t.Fatal("OpenReadOnly() succeeded for a missing database")
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatalf("read-only open created its parent directory: %v", err)
	}
}

func TestMigrateIdempotent(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		if err := Migrate(ctx, db.Gorm); err != nil {
			t.Fatalf("Migrate() run %d error = %v", i+1, err)
		}
	}
}

func TestOpenUsesClock(t *testing.T) {
	db := openTestDB(t)

	row := projectRow{Name: "Dyad", RootPath: "/tmp/dyad"}
	if err := gorm.G[projectRow](db.Gorm).Create(context.Background(), &row); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if row.ID == 0 {
		t.Fatal("Create() did not assign an ID")
	}
	if !row.CreatedAt.Equal(testNow) {
		t.Fatalf("CreatedAt = %v, want %v", row.CreatedAt, testNow)
	}
}

func TestOpenEnforcesUniqueRootPath(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	first := projectRow{Name: "First", RootPath: "/tmp/dyad"}
	if err := gorm.G[projectRow](db.Gorm).Create(ctx, &first); err != nil {
		t.Fatalf("first Create() error = %v", err)
	}

	second := projectRow{Name: "Second", RootPath: "/tmp/dyad"}
	err := gorm.G[projectRow](db.Gorm).Create(ctx, &second)
	if err == nil {
		t.Fatal("second Create() error = nil, want duplicate key error")
	}
	if !errors.Is(err, gorm.ErrDuplicatedKey) {
		t.Fatalf("second Create() error = %v, want gorm.ErrDuplicatedKey", err)
	}
}

func TestOpenConfiguresConcurrencyPragmas(t *testing.T) {
	db := openTestDB(t)

	var journalMode string
	if err := db.Gorm.Raw("PRAGMA journal_mode").Scan(&journalMode).Error; err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if !strings.EqualFold(journalMode, "wal") {
		t.Fatalf("journal_mode = %q, want wal", journalMode)
	}

	var busyTimeout int
	if err := db.Gorm.Raw("PRAGMA busy_timeout").Scan(&busyTimeout).Error; err != nil {
		t.Fatalf("read busy_timeout: %v", err)
	}
	if busyTimeout <= 0 {
		t.Fatalf("busy_timeout = %d, want a positive timeout", busyTimeout)
	}

	var synchronous int
	if err := db.Gorm.Raw("PRAGMA synchronous").Scan(&synchronous).Error; err != nil {
		t.Fatalf("read synchronous: %v", err)
	}
	if synchronous != 1 {
		t.Fatalf("synchronous = %d, want 1 (NORMAL)", synchronous)
	}
}

func TestOpenCreatesParentDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "dyad.db")

	db, err := Open(context.Background(), Options{
		Path:   path,
		Clock:  testClock(),
		Logger: logger.Discard,
	})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("database file was not created: %v", err)
	}
}

func TestOpenRejectsEmptyPath(t *testing.T) {
	if _, err := Open(context.Background(), Options{}); err == nil {
		t.Fatal("Open() error = nil, want error")
	}
}

func ensureTestProject(t *testing.T, db *gorm.DB, id core.ProjectID) {
	t.Helper()
	var count int64
	if err := db.Model(&projectRow{}).Where("id = ?", int64(id)).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		row := projectRow{ID: int64(id), Name: fmt.Sprintf("Fixture %d", id), RootPath: fmt.Sprintf("/fixture/%d", id), CreatedAt: testNow}
		if err := db.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
}
