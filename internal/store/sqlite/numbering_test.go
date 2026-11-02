package sqlite

import (
	"context"
	"testing"

	"github.com/albetnov/dyad/internal/task"
)

func TestTaskNumbersArePerProject(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	first := createTestProject(t, NewProjectRepository(db.Gorm), "Alpha", "/tmp/alpha")
	second := createTestProject(t, NewProjectRepository(db.Gorm), "Beta", "/tmp/beta")
	repo := NewTaskRepository(db.Gorm)

	alphaOne := createTestTask(t, repo, task.Task{ProjectID: first.ID, Title: "Alpha one"})
	alphaTwo := createTestTask(t, repo, task.Task{ProjectID: first.ID, Title: "Alpha two"})
	betaOne := createTestTask(t, repo, task.Task{ProjectID: second.ID, Title: "Beta one"})

	if alphaOne.Number != 1 || alphaTwo.Number != 2 {
		t.Fatalf("alpha numbers = %d, %d, want 1, 2", alphaOne.Number, alphaTwo.Number)
	}
	if betaOne.Number != 1 {
		t.Fatalf("beta number = %d, want 1", betaOne.Number)
	}

	found, err := repo.GetByNumber(ctx, second.ID, 1)
	if err != nil {
		t.Fatalf("GetByNumber() error = %v", err)
	}
	if found.ID != betaOne.ID || found.Title != "Beta one" {
		t.Fatalf("GetByNumber() = %+v", found)
	}
	if _, err := repo.GetByNumber(ctx, first.ID, 3); err == nil {
		t.Fatal("GetByNumber(missing) error = nil")
	}

	// Deleting a task never renumbers the survivors, and the next allocation
	// continues above the highest number in the project.
	if err := repo.Delete(ctx, alphaOne.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	remaining, err := repo.Get(ctx, alphaTwo.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if remaining.Number != 2 {
		t.Fatalf("survivor number = %d, want 2", remaining.Number)
	}
	alphaThree := createTestTask(t, repo, task.Task{ProjectID: first.ID, Title: "Alpha three"})
	if alphaThree.Number != 3 {
		t.Fatalf("next alpha number = %d, want 3", alphaThree.Number)
	}
}

func TestMigrateNumbersPreservesExistingIdentifiers(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	first := createTestProject(t, NewProjectRepository(db.Gorm), "Alpha", "/tmp/alpha")
	second := createTestProject(t, NewProjectRepository(db.Gorm), "Beta", "/tmp/beta")

	// Simulate a pre-numbering database: rows at non-contiguous global keys
	// with no project number, and no uniqueness guard yet. Their identifiers
	// are already cited, so the backfill must not renumber them.
	if err := db.Gorm.Exec("DROP INDEX IF EXISTS idx_tasks_project_number").Error; err != nil {
		t.Fatalf("drop number index: %v", err)
	}
	if err := db.Gorm.Exec(`
		INSERT INTO tasks (id, project_id, number, title, description, status, last_summary, created_at, updated_at)
		VALUES (5, ?, 0, 'alpha first', '', 'unassigned', '', ?, ?),
		       (9, ?, 0, 'alpha second', '', 'unassigned', '', ?, ?),
		       (20, ?, 0, 'beta first', '', 'unassigned', '', ?, ?)`,
		int64(first.ID), testNow, testNow,
		int64(first.ID), testNow, testNow,
		int64(second.ID), testNow, testNow,
	).Error; err != nil {
		t.Fatalf("seed legacy rows: %v", err)
	}

	if err := Migrate(ctx, db.Gorm); err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}

	rows, err := gormTaskNumbers(ctx, db)
	if err != nil {
		t.Fatalf("read numbers: %v", err)
	}
	want := map[int64]int64{5: 5, 9: 9, 20: 20}
	for id, number := range want {
		if rows[id] != number {
			t.Fatalf("task %d number = %d, want %d (all = %v)", id, rows[id], number, rows)
		}
	}

	// The backfill is idempotent and the unique guard is in place.
	if err := Migrate(ctx, db.Gorm); err != nil {
		t.Fatalf("second Migrate() error = %v", err)
	}
	if err := db.Gorm.Exec(`
		INSERT INTO tasks (id, project_id, number, title, description, status, last_summary, created_at, updated_at)
		VALUES (30, ?, 5, 'duplicate', '', 'unassigned', '', ?, ?)`,
		int64(first.ID), testNow, testNow,
	).Error; err == nil {
		t.Fatal("duplicate project number accepted")
	}
}

func gormTaskNumbers(ctx context.Context, db *DB) (map[int64]int64, error) {
	var rows []taskRow
	if err := db.Gorm.WithContext(ctx).Select("id", "number").Find(&rows).Error; err != nil {
		return nil, err
	}
	numbers := make(map[int64]int64, len(rows))
	for _, row := range rows {
		numbers[row.ID] = row.Number
	}
	return numbers, nil
}
