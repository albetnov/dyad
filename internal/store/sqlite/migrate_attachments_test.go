package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/libtnb/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/albetnov/dyad/internal/attachment"
)

// openLegacyDatabase creates a database with the attachment schema that
// shipped before project-owned files: task_id is NOT NULL.
func openLegacyDatabase(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open legacy database: %v", err)
	}

	if err := db.AutoMigrate(&projectRow{}, &taskRow{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&projectRow{ID: 1, Name: "legacy", RootPath: "/legacy", CreatedAt: testNow}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&taskRow{ID: 7, ProjectID: 1, Title: "legacy", Status: "unassigned", CreatedAt: testNow, UpdatedAt: testNow}).Error; err != nil {
		t.Fatal(err)
	}
	statements := []string{
		`CREATE TABLE attachments (
			id integer PRIMARY KEY AUTOINCREMENT,
			project_id integer NOT NULL,
			task_id integer NOT NULL,
			filename text NOT NULL,
			path text NOT NULL,
			media_type text NOT NULL,
			size integer NOT NULL,
			caption text NOT NULL DEFAULT '',
			content text NOT NULL DEFAULT '',
			created_at datetime NOT NULL
		)`,
		`CREATE UNIQUE INDEX idx_attachments_path ON attachments(path)`,
		`CREATE INDEX idx_attachments_project_task ON attachments(project_id, task_id)`,
		`INSERT INTO attachments (project_id, task_id, filename, path, media_type, size, caption, content, created_at)
		 VALUES (1, 7, 'spec.md', '/tmp/spec.md', 'text/markdown', 12, 'caption', 'body', '2026-10-30 12:00:00')`,
	}
	for _, statement := range statements {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatalf("seed legacy database: %v", err)
		}
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("legacy connection: %v", err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatalf("close legacy database: %v", err)
	}
	return path
}

func TestMigrateRelaxesAttachmentOwner(t *testing.T) {
	path := openLegacyDatabase(t)
	db, err := Open(context.Background(), Options{Path: path, Clock: testClock(), Logger: logger.Discard})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	var preserved attachmentRow
	if err := db.Gorm.Where("filename = ?", "spec.md").First(&preserved).Error; err != nil {
		t.Fatalf("load preserved attachment: %v", err)
	}
	if preserved.TaskID == nil || *preserved.TaskID != 7 {
		t.Fatalf("preserved task owner = %v, want 7", preserved.TaskID)
	}
	if preserved.Caption != "caption" || preserved.Content != "body" {
		t.Fatalf("preserved attachment = %+v", preserved)
	}
	if preserved.SupersededByID != nil || preserved.DeltaBaseID != nil {
		t.Fatalf("preserved revision links = %+v", preserved)
	}
	if preserved.StorageKind != string(attachment.StorageFull) {
		t.Fatalf("preserved storage kind = %q, want full", preserved.StorageKind)
	}

	projectOnly := attachmentRow{
		ProjectID: 1,
		Filename:  "cover.png",
		Path:      "/tmp/cover.png",
		MediaType: "image/png",
		Size:      4,
		CreatedAt: testNow,
	}
	if err := gorm.G[attachmentRow](db.Gorm).Create(context.Background(), &projectOnly); err != nil {
		t.Fatalf("insert project-owned attachment: %v", err)
	}
	if projectOnly.TaskID != nil {
		t.Fatalf("project-owned task owner = %v, want nil", projectOnly.TaskID)
	}

	if !db.Gorm.Migrator().HasIndex(&attachmentRow{}, "idx_attachments_project_task") {
		t.Fatal("attachments project/task index was not recreated")
	}
	if !db.Gorm.Migrator().HasIndex(&attachmentRow{}, "idx_attachments_path") {
		t.Fatal("attachments path index was not recreated")
	}

	var indexed int64
	if err := db.Gorm.Raw(
		"SELECT count(*) FROM search_index WHERE kind = 'attachment' AND record_id = ?",
		projectOnly.ID,
	).Scan(&indexed).Error; err != nil {
		t.Fatalf("query search index: %v", err)
	}
	if indexed != 1 {
		t.Fatalf("search index rows for new attachment = %d, want 1", indexed)
	}
}
