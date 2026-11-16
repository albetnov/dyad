package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	ledgerexport "github.com/albetnov/dyad/internal/export"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/task"
	"github.com/libtnb/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func legacyRelationshipsDB(t *testing.T, invalid bool) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&projectRow{}, &taskRow{}, &taskPathScopeRow{}, &taskAcceptanceCriterionRow{}, &decisionRow{}, &decisionPathScopeRow{}, &questionRow{}, &questionPathScopeRow{}, &releaseRow{}, &attachmentRow{}, &syncSettingsRow{}, &mcpReplayRow{}); err != nil {
		t.Fatal(err)
	}
	// Seed through the current task repository, then remove this empty table to
	// retain the legacy schema under test.
	if err := db.Exec("CREATE TABLE task_decision_refs (task_id INTEGER, decision_id INTEGER, position INTEGER)").Error; err != nil {
		t.Fatal(err)
	}
	ensureTestProject(t, db, 1)
	tr := NewTaskRepository(db)
	parent := createTestTask(t, tr, task.Task{ProjectID: 1, Title: "parent"})
	child := createTestTask(t, tr, task.Task{ProjectID: 1, Title: "child", ParentID: &parent.ID})
	createTestQuestionRecord(t, NewQuestionRepository(db), question.Question{ProjectID: 1, Question: "question", TaskID: &child.ID})
	createTestAttachment(t, NewAttachmentRepository(db), attachment.Attachment{ProjectID: 1, TaskID: &child.ID, Filename: "spec.md", Path: "/tmp/legacy-spec", MediaType: "text/plain"}, "text")
	if err := db.Exec("DROP TABLE task_decision_refs").Error; err != nil {
		t.Fatal(err)
	}
	// Deleted identifiers must remain retired after rebuilding AUTOINCREMENT tables.
	if err := db.Create(&taskRow{ID: 900, ProjectID: 1, Number: 900, Title: "retired", Status: "unassigned", CreatedAt: testNow, UpdatedAt: testNow}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&taskRow{}, 900).Error; err != nil {
		t.Fatal(err)
	}
	if invalid {
		if err := db.Exec("UPDATE questions SET task_id = 999").Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := migrateSearch(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRelationshipMigrationPreservesGraphAndRejectsOrphans(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		path := legacyRelationshipsDB(t, false)
		db, err := Open(context.Background(), Options{Path: path, Clock: testClock(), Logger: logger.Discard})
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var count int64
		if err := db.Gorm.Model(&taskRow{}).Count(&count).Error; err != nil || count != 2 {
			t.Fatalf("tasks=%d: %v", count, err)
		}
		var fks []struct{ ID int }
		if err := db.Gorm.Raw("PRAGMA foreign_key_list(questions)").Scan(&fks).Error; err != nil || len(fks) == 0 {
			t.Fatalf("foreign keys=%v: %v", fks, err)
		}
		if err := Migrate(context.Background(), db.Gorm); err != nil {
			t.Fatalf("repeat migrate: %v", err)
		}
		created := createTestTask(t, NewTaskRepository(db.Gorm), task.Task{ProjectID: 1, Title: "after migration"})
		if created.ID <= 900 {
			t.Fatalf("reused retired identifier: %s", created.ID)
		}
		var indexed int64
		if err := db.Gorm.Raw("SELECT count(*) FROM search_index WHERE kind = 'attachment'").Scan(&indexed).Error; err != nil || indexed != 1 {
			t.Fatalf("search index=%d: %v", indexed, err)
		}
	})
	t.Run("invalid", func(t *testing.T) {
		path := legacyRelationshipsDB(t, true)
		if _, err := Open(context.Background(), Options{Path: path, Logger: logger.Discard}); err == nil || !strings.Contains(err.Error(), "questions.task_id") {
			t.Fatalf("open error=%v", err)
		}
		raw, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: logger.Discard})
		if err != nil {
			t.Fatal(err)
		}
		var value int64
		if err := raw.Raw("SELECT task_id FROM questions LIMIT 1").Scan(&value).Error; err != nil || value != 999 {
			t.Fatalf("original reference=%d: %v", value, err)
		}
		var fks []struct{ ID int }
		if err := raw.Raw("PRAGMA foreign_key_list(tasks)").Scan(&fks).Error; err != nil || len(fks) != 0 {
			t.Fatalf("unexpected partial migration %v: %v", fks, err)
		}
		conn, _ := raw.DB()
		_ = conn.Close()
	})
}

func TestRelationshipConstraintsPreventOrphans(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	tr := NewTaskRepository(db.Gorm)
	one := createTestTask(t, tr, task.Task{ProjectID: 1, Title: "one"})
	two := createTestTask(t, tr, task.Task{ProjectID: 2, Title: "two"})
	if _, err := tr.Create(ctx, task.Task{ProjectID: 1, Title: "invalid", Status: task.StatusUnassigned, ParentID: &two.ID, CreatedAt: testNow, UpdatedAt: testNow}); err == nil {
		t.Fatal("accepted cross-project parent")
	}
	q := createTestQuestionRecord(t, NewQuestionRepository(db.Gorm), question.Question{ProjectID: 1, TaskID: &one.ID, Question: "anchor"})
	if err := tr.Delete(ctx, one.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("delete referenced task error = %v, want conflict", err)
	}
	if _, err := tr.Get(ctx, one.ID); err != nil {
		t.Fatalf("task lost after rejected deletion: %v", err)
	}
	if _, err := NewQuestionRepository(db.Gorm).Get(ctx, q.ID); err != nil {
		t.Fatal(err)
	}
	bad := core.TaskID(99999)
	if _, err := NewQuestionRepository(db.Gorm).Create(ctx, question.Question{ProjectID: 1, TaskID: &bad, Question: "bad", Priority: question.PriorityMedium, Status: question.StatusOpen, CreatedAt: testNow, UpdatedAt: testNow}); err == nil {
		t.Fatal("accepted missing task")
	}
}

func TestImportWithDeferredRelationships(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	ensureTestProject(t, db.Gorm, 1)
	parentID := core.TaskID(50)
	parent := task.Task{ID: parentID, ProjectID: 1, Number: 2, Title: "parent", Status: task.StatusUnassigned, CreatedAt: testNow, UpdatedAt: testNow}
	child := task.Task{ID: 49, ProjectID: 1, Number: 1, Title: "child", Status: task.StatusUnassigned, ParentID: &parentID, CreatedAt: testNow, UpdatedAt: testNow}
	plan := ledgerexport.Plan{ProjectID: 1, Tasks: []ledgerexport.Record[task.Task]{{Value: child}, {Value: parent}}}
	repo := NewExportRepository(db.Gorm)
	if err := repo.Apply(ctx, plan); err != nil {
		t.Fatalf("import forward reference: %v", err)
	}
	plan.Replace = true
	if err := repo.Apply(ctx, plan); err != nil {
		t.Fatalf("replace graph: %v", err)
	}
	missing := core.TaskID(999)
	plan.Tasks[0].Value.ParentID = &missing
	if err := repo.Apply(ctx, plan); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("invalid replace error=%v", err)
	}
	got, err := NewTaskRepository(db.Gorm).Get(ctx, child.ID)
	if err != nil || got.ParentID == nil || *got.ParentID != parentID {
		t.Fatalf("failed replace changed graph: %+v, %v", got, err)
	}
}
