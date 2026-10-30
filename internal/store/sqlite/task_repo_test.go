package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

func createTestTask(t *testing.T, repo *TaskRepository, tsk task.Task) task.Task {
	t.Helper()

	if tsk.Status == "" {
		tsk.Status = task.StatusUnassigned
	}
	if tsk.CreatedAt.IsZero() {
		tsk.CreatedAt = testNow
	}
	if tsk.UpdatedAt.IsZero() {
		tsk.UpdatedAt = testNow
	}

	created, err := repo.Create(context.Background(), tsk)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	return created
}

func TestTaskRepositoryCreateGet(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)

	parent := createTestTask(t, repo, task.Task{
		ProjectID: 1,
		Title:     "Parent",
	})
	child := createTestTask(t, repo, task.Task{
		ProjectID:   1,
		ParentID:    &parent.ID,
		Title:       "Child",
		Description: "details",
	})

	if child.ID == 0 {
		t.Fatal("child ID = 0, want non-zero")
	}

	got, err := repo.Get(context.Background(), child.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Title != "Child" || got.Description != "details" {
		t.Fatalf("Get() = %+v", got)
	}
	if got.ParentID == nil || *got.ParentID != parent.ID {
		t.Fatalf("ParentID = %v, want %v", got.ParentID, parent.ID)
	}
	if got.Status != task.StatusUnassigned {
		t.Fatalf("Status = %q, want %q", got.Status, task.StatusUnassigned)
	}
	if !got.CreatedAt.Equal(testNow) || !got.UpdatedAt.Equal(testNow) {
		t.Fatalf("timestamps = %v / %v, want %v", got.CreatedAt, got.UpdatedAt, testNow)
	}
}

func TestTaskRepositoryGetNotFound(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)

	_, err := repo.Get(context.Background(), core.TaskID(99))
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Get() error = %v, want ErrNotFound", err)
	}
}

func TestTaskRepositoryList(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)

	first := createTestTask(t, repo, task.Task{
		ProjectID: 1,
		Title:     "First",
		Status:    task.StatusCancelled,
	})
	createTestTask(t, repo, task.Task{
		ProjectID: 1,
		Title:     "Second",
	})
	createTestTask(t, repo, task.Task{
		ProjectID: 2,
		Title:     "Other project",
	})

	all, err := repo.List(context.Background(), 1, nil)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("List() length = %d, want 2", len(all))
	}
	if all[0].ID >= all[1].ID {
		t.Fatalf("List() is not ordered by ID: %+v", all)
	}

	cancelled := task.StatusCancelled
	filtered, err := repo.List(context.Background(), 1, &cancelled)
	if err != nil {
		t.Fatalf("List(filtered) error = %v", err)
	}
	if len(filtered) != 1 || filtered[0].ID != first.ID {
		t.Fatalf("filtered tasks = %+v, want only %v", filtered, first.ID)
	}
}

func TestTaskRepositoryClaim(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	ctx := context.Background()
	created := createTestTask(t, repo, task.Task{ProjectID: 1, Title: "Claim me"})
	claimedAt := testNow.Add(time.Minute)

	claimed, err := repo.Claim(ctx, created.ID, "agent-a", claimedAt)
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if claimed.Status != task.StatusInProgress {
		t.Fatalf("Status = %q, want %q", claimed.Status, task.StatusInProgress)
	}
	if claimed.ClaimedBy == nil || *claimed.ClaimedBy != "agent-a" {
		t.Fatalf("ClaimedBy = %v, want agent-a", claimed.ClaimedBy)
	}
	if !claimed.UpdatedAt.Equal(claimedAt) {
		t.Fatalf("UpdatedAt = %v, want %v", claimed.UpdatedAt, claimedAt)
	}

	_, err = repo.Claim(ctx, created.ID, "agent-b", claimedAt)
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("second Claim() error = %v, want ErrConflict", err)
	}

	_, err = repo.Claim(ctx, core.TaskID(99), "agent-a", claimedAt)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing Claim() error = %v, want ErrNotFound", err)
	}
}

func TestTaskRepositoryClaimConcurrent(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	created := createTestTask(t, repo, task.Task{ProjectID: 1, Title: "Race me"})

	start := make(chan struct{})
	type result struct {
		agent string
		err   error
	}
	results := make(chan result, 2)

	for _, agent := range []string{"agent-a", "agent-b"} {
		go func(agent string) {
			<-start
			_, err := repo.Claim(context.Background(), created.ID, agent, testNow)
			results <- result{agent: agent, err: err}
		}(agent)
	}
	close(start)

	successes := 0
	conflicts := 0
	for i := 0; i < 2; i++ {
		result := <-results
		switch {
		case result.err == nil:
			successes++
		case errors.Is(result.err, core.ErrConflict):
			conflicts++
		default:
			t.Fatalf("Claim(%s) error = %v", result.agent, result.err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("successes = %d, conflicts = %d, want 1 and 1", successes, conflicts)
	}
}

func TestTaskRepositoryUpdateStatus(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	ctx := context.Background()
	agent := "agent-a"
	created := createTestTask(t, repo, task.Task{
		ProjectID: 1,
		Title:     "Update me",
		Status:    task.StatusInProgress,
		ClaimedBy: &agent,
	})
	updatedAt := testNow.Add(time.Minute)

	updated, err := repo.UpdateStatus(ctx, created.ID, task.StatusInProgress, task.StatusAwaitingReview, "ready", updatedAt)
	if err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}
	if updated.Status != task.StatusAwaitingReview {
		t.Fatalf("Status = %q, want %q", updated.Status, task.StatusAwaitingReview)
	}
	if updated.LastSummary != "ready" {
		t.Fatalf("LastSummary = %q, want ready", updated.LastSummary)
	}
	if !updated.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("UpdatedAt = %v, want %v", updated.UpdatedAt, updatedAt)
	}

	_, err = repo.UpdateStatus(ctx, created.ID, task.StatusInProgress, task.StatusDone, "stale", updatedAt)
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("stale UpdateStatus() error = %v, want ErrConflict", err)
	}
}

func TestTaskRepositoryUpdateStatusNotFound(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)

	_, err := repo.UpdateStatus(context.Background(), core.TaskID(99), task.StatusInProgress, task.StatusDone, "", testNow)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("UpdateStatus() error = %v, want ErrNotFound", err)
	}
}
