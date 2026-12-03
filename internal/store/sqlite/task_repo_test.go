package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/task"
)

func createTestTask(t *testing.T, repo *TaskRepository, tsk task.Task) task.Task {
	t.Helper()

	ensureTestProject(t, repo.db, tsk.ProjectID)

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
		PathScopes:  []string{"src/**", "tests/*.go"},
		AcceptanceCriteria: []task.AcceptanceCriterion{
			{Text: "Tests pass", Satisfied: true},
			{Text: "Docs updated"},
		},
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
	if len(got.PathScopes) != 2 || got.PathScopes[0] != "src/**" || got.PathScopes[1] != "tests/*.go" {
		t.Fatalf("PathScopes = %v", got.PathScopes)
	}
	if len(got.AcceptanceCriteria) != 2 ||
		got.AcceptanceCriteria[0].Text != "Tests pass" ||
		!got.AcceptanceCriteria[0].Satisfied ||
		got.AcceptanceCriteria[1].Text != "Docs updated" ||
		got.AcceptanceCriteria[1].Satisfied {
		t.Fatalf("AcceptanceCriteria = %+v", got.AcceptanceCriteria)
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

func TestTaskRepositoryListLoadsContext(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)

	first := createTestTask(t, repo, task.Task{
		ProjectID:  1,
		Title:      "First",
		PathScopes: []string{"src/**"},
		AcceptanceCriteria: []task.AcceptanceCriterion{
			{Text: "Tests pass", Satisfied: true},
		},
	})
	createTestTask(t, repo, task.Task{ProjectID: 1, Title: "Second"})

	tasks, err := repo.List(context.Background(), 1, nil)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("List() length = %d, want 2", len(tasks))
	}
	if tasks[0].ID != first.ID {
		t.Fatalf("first task ID = %v, want %v", tasks[0].ID, first.ID)
	}
	if len(tasks[0].PathScopes) != 1 || tasks[0].PathScopes[0] != "src/**" {
		t.Fatalf("first PathScopes = %v", tasks[0].PathScopes)
	}
	if len(tasks[0].AcceptanceCriteria) != 1 || !tasks[0].AcceptanceCriteria[0].Satisfied {
		t.Fatalf("first AcceptanceCriteria = %+v", tasks[0].AcceptanceCriteria)
	}
	if len(tasks[1].PathScopes) != 0 || len(tasks[1].AcceptanceCriteria) != 0 {
		t.Fatalf("second structured context = %+v", tasks[1])
	}
}

func TestTaskRepositoryUpdateInfoStructuredContext(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	ctx := context.Background()
	created := createTestTask(t, repo, task.Task{
		ProjectID:  1,
		Title:      "Context",
		PathScopes: []string{"src/**"},
		AcceptanceCriteria: []task.AcceptanceCriterion{
			{Text: "Original"},
		},
	})
	updatedAt := testNow.Add(time.Minute)
	scopes := []string{"tests/**", "docs/*.md"}
	criteria := []task.AcceptanceCriterion{
		{Text: "New", Satisfied: true},
	}

	updated, err := repo.UpdateInfo(ctx, created.ID, task.InfoUpdate{
		PathScopes:         &scopes,
		AcceptanceCriteria: &criteria,
	}, updatedAt)
	if err != nil {
		t.Fatalf("UpdateInfo() error = %v", err)
	}
	if len(updated.PathScopes) != 2 || updated.PathScopes[0] != "tests/**" || updated.PathScopes[1] != "docs/*.md" {
		t.Fatalf("PathScopes = %v", updated.PathScopes)
	}
	if len(updated.AcceptanceCriteria) != 1 ||
		updated.AcceptanceCriteria[0].Text != "New" ||
		!updated.AcceptanceCriteria[0].Satisfied {
		t.Fatalf("AcceptanceCriteria = %+v", updated.AcceptanceCriteria)
	}
	if !updated.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("UpdatedAt = %v, want %v", updated.UpdatedAt, updatedAt)
	}

	emptyScopes := []string{}
	emptyCriteria := []task.AcceptanceCriterion{}
	updated, err = repo.UpdateInfo(ctx, created.ID, task.InfoUpdate{
		PathScopes:         &emptyScopes,
		AcceptanceCriteria: &emptyCriteria,
	}, updatedAt.Add(time.Minute))
	if err != nil {
		t.Fatalf("UpdateInfo(clear) error = %v", err)
	}
	if len(updated.PathScopes) != 0 || len(updated.AcceptanceCriteria) != 0 {
		t.Fatalf("structured context was not cleared: %+v", updated)
	}

	var scopeCount, criterionCount int64
	if err := db.Gorm.Model(&taskPathScopeRow{}).Where("task_id = ?", int64(created.ID)).Count(&scopeCount).Error; err != nil {
		t.Fatalf("count path scopes: %v", err)
	}
	if err := db.Gorm.Model(&taskAcceptanceCriterionRow{}).Where("task_id = ?", int64(created.ID)).Count(&criterionCount).Error; err != nil {
		t.Fatalf("count acceptance criteria: %v", err)
	}
	if scopeCount != 0 || criterionCount != 0 {
		t.Fatalf("child rows = %d / %d, want 0 / 0", scopeCount, criterionCount)
	}
}

func TestTaskRepositoryDeleteRemovesStructuredContext(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	ctx := context.Background()
	created := createTestTask(t, repo, task.Task{
		ProjectID:          1,
		Title:              "Delete context",
		PathScopes:         []string{"src/**"},
		AcceptanceCriteria: []task.AcceptanceCriterion{{Text: "Criterion"}},
	})

	if err := repo.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	var scopeCount, criterionCount int64
	if err := db.Gorm.Model(&taskPathScopeRow{}).Where("task_id = ?", int64(created.ID)).Count(&scopeCount).Error; err != nil {
		t.Fatalf("count path scopes: %v", err)
	}
	if err := db.Gorm.Model(&taskAcceptanceCriterionRow{}).Where("task_id = ?", int64(created.ID)).Count(&criterionCount).Error; err != nil {
		t.Fatalf("count acceptance criteria: %v", err)
	}
	if scopeCount != 0 || criterionCount != 0 {
		t.Fatalf("child rows = %d / %d, want 0 / 0", scopeCount, criterionCount)
	}
}

func TestTaskRepositoryClaim(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	ctx := context.Background()
	created := createTestTask(t, repo, task.Task{ProjectID: 1, Title: "Claim me"})
	claimedAt := testNow.Add(time.Minute)

	claimed, err := repo.Claim(ctx, created.ID, task.AgentInfo{
		Label:     "agent-a",
		Harness:   "Claude Code",
		Model:     "claude-3-7-sonnet",
		SessionID: "sess-a",
	}, claimedAt)
	if err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if claimed.Status != task.StatusInProgress {
		t.Fatalf("Status = %q, want %q", claimed.Status, task.StatusInProgress)
	}
	if claimed.ClaimedBy == nil || *claimed.ClaimedBy != "agent-a" {
		t.Fatalf("ClaimedBy = %v, want agent-a", claimed.ClaimedBy)
	}
	if claimed.ClaimedByHarness == nil || *claimed.ClaimedByHarness != "Claude Code" {
		t.Fatalf("ClaimedByHarness = %v", claimed.ClaimedByHarness)
	}
	if claimed.ClaimedByModel == nil || *claimed.ClaimedByModel != "claude-3-7-sonnet" {
		t.Fatalf("ClaimedByModel = %v", claimed.ClaimedByModel)
	}
	if claimed.ClaimedBySession == nil || *claimed.ClaimedBySession != "sess-a" {
		t.Fatalf("ClaimedBySession = %v", claimed.ClaimedBySession)
	}
	if claimed.ClaimedAt == nil || !claimed.ClaimedAt.Equal(claimedAt) {
		t.Fatalf("ClaimedAt = %v, want %v", claimed.ClaimedAt, claimedAt)
	}
	if !claimed.UpdatedAt.Equal(claimedAt) {
		t.Fatalf("UpdatedAt = %v, want %v", claimed.UpdatedAt, claimedAt)
	}

	secondAt := claimedAt.Add(time.Minute)
	_, err = repo.Claim(ctx, created.ID, task.AgentInfo{Label: "agent-b"}, secondAt)
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("competing claim: %v", err)
	}
	second, err := repo.Claim(ctx, created.ID, task.AgentInfo{Label: "agent-b", Takeover: true}, secondAt)
	if err != nil {
		t.Fatalf("second Claim() error = %v, want success", err)
	}
	if second.ClaimedBy == nil || *second.ClaimedBy != "agent-b" {
		t.Fatalf("second ClaimedBy = %v, want agent-b", second.ClaimedBy)
	}
	if second.Status != task.StatusInProgress {
		t.Fatalf("second Status = %q, want %q", second.Status, task.StatusInProgress)
	}
	if !second.ClaimedAt.Equal(secondAt) {
		t.Fatalf("second ClaimedAt = %v, want %v", second.ClaimedAt, secondAt)
	}

	_, err = repo.Claim(ctx, core.TaskID(99), task.AgentInfo{Label: "agent-a"}, claimedAt)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing Claim() error = %v, want ErrNotFound", err)
	}
}

func TestTaskRepositoryUnclaim(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	ctx := context.Background()
	created := createTestTask(t, repo, task.Task{ProjectID: 1, Title: "Reclaim me"})
	claimedAt := testNow.Add(time.Minute)
	if _, err := repo.Claim(ctx, created.ID, task.AgentInfo{
		Label:     "agent-a",
		Harness:   "h",
		Model:     "m",
		SessionID: "s",
	}, claimedAt); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}

	clearedAt := claimedAt.Add(time.Minute)
	cleared, err := repo.Unclaim(ctx, created.ID, clearedAt)
	if err != nil {
		t.Fatalf("Unclaim() error = %v", err)
	}
	if cleared.Status != task.StatusUnassigned {
		t.Fatalf("Status = %q, want unassigned", cleared.Status)
	}
	if cleared.ClaimedBy != nil || cleared.ClaimedByHarness != nil ||
		cleared.ClaimedByModel != nil || cleared.ClaimedBySession != nil || cleared.ClaimedAt != nil {
		t.Fatalf("claim metadata was not cleared: %+v", cleared)
	}
	if !cleared.UpdatedAt.Equal(clearedAt) {
		t.Fatalf("UpdatedAt = %v, want %v", cleared.UpdatedAt, clearedAt)
	}

	if _, err := repo.Unclaim(ctx, core.TaskID(99), clearedAt); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing Unclaim() error = %v, want ErrNotFound", err)
	}
}

func TestTaskRepositoryUnclaimTerminal(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	created := createTestTask(t, repo, task.Task{
		ProjectID: 1,
		Title:     "Done",
		Status:    task.StatusDone,
	})

	if _, err := repo.Unclaim(context.Background(), created.ID, testNow); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("Unclaim(done) error = %v, want ErrConflict", err)
	}
}

func TestTaskRepositoryClaimTerminal(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	created := createTestTask(t, repo, task.Task{
		ProjectID: 1,
		Title:     "Done",
		Status:    task.StatusDone,
	})

	_, err := repo.Claim(context.Background(), created.ID, task.AgentInfo{Label: "agent-a"}, testNow)
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("Claim(done) error = %v, want ErrConflict", err)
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
			_, err := repo.Claim(context.Background(), created.ID, task.AgentInfo{Label: agent}, testNow)
			results <- result{agent: agent, err: err}
		}(agent)
	}
	close(start)

	successes := 0
	for i := 0; i < 2; i++ {
		result := <-results
		if result.err == nil {
			successes++
		} else if !errors.Is(result.err, core.ErrConflict) {
			t.Fatalf("Claim(%s) error = %v", result.agent, result.err)
		}
	}
	if successes != 1 {
		t.Fatalf("successes = %d, want 1", successes)
	}

	saved, err := repo.Get(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if saved.Status != task.StatusInProgress {
		t.Fatalf("Status = %q, want %q", saved.Status, task.StatusInProgress)
	}
	if saved.ClaimedBy == nil || (*saved.ClaimedBy != "agent-a" && *saved.ClaimedBy != "agent-b") {
		t.Fatalf("ClaimedBy = %v, want one of the claimants", saved.ClaimedBy)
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

	updated, err := repo.UpdateStatus(ctx, created.ID, task.StatusInProgress, task.StatusUpdate{Status: task.StatusAwaitingReview, Summary: "ready"}, updatedAt)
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

	_, err = repo.UpdateStatus(ctx, created.ID, task.StatusInProgress, task.StatusUpdate{Status: task.StatusDone, Summary: "stale"}, updatedAt)
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("stale UpdateStatus() error = %v, want ErrConflict", err)
	}
}

func TestTaskRepositoryPartialTracking(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	ctx := context.Background()
	created := createTestTask(t, repo, task.Task{
		ProjectID: 1,
		Title:     "Partial",
		Status:    task.StatusInProgress,
	})
	reason := createTestDecisionRecord(t, NewDecisionRepository(db.Gorm), decision.Decision{ProjectID: 1, Title: "reason"})
	updatedAt := testNow.Add(time.Minute)

	updated, err := repo.UpdateStatus(ctx, created.ID, task.StatusInProgress, task.StatusUpdate{
		Status:                  task.StatusAwaitingReview,
		CompletionRatio:         new(0.6),
		PartialReasonDecisionID: &reason.ID,
	}, updatedAt)
	if err != nil {
		t.Fatalf("UpdateStatus(partial) error = %v", err)
	}
	if updated.CompletionRatio == nil || *updated.CompletionRatio != 0.6 {
		t.Fatalf("CompletionRatio = %v, want 0.6", updated.CompletionRatio)
	}
	if updated.PartialReasonDecisionID == nil || *updated.PartialReasonDecisionID != reason.ID {
		t.Fatalf("PartialReasonDecisionID = %v, want DEC-3", updated.PartialReasonDecisionID)
	}

	saved, err := repo.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if saved.CompletionRatio == nil || *saved.CompletionRatio != 0.6 {
		t.Fatalf("persisted CompletionRatio = %v, want 0.6", saved.CompletionRatio)
	}
	if saved.PartialReasonDecisionID == nil || *saved.PartialReasonDecisionID != reason.ID {
		t.Fatalf("persisted PartialReasonDecisionID = %v, want DEC-3", saved.PartialReasonDecisionID)
	}

	cleared, err := repo.UpdateStatus(ctx, created.ID, task.StatusAwaitingReview, task.StatusUpdate{
		Status: task.StatusDone,
	}, updatedAt)
	if err != nil {
		t.Fatalf("UpdateStatus(done) error = %v", err)
	}
	if cleared.CompletionRatio != nil || cleared.PartialReasonDecisionID != nil {
		t.Fatalf("cleared tracking = (%v, %v), want nil", cleared.CompletionRatio, cleared.PartialReasonDecisionID)
	}
}

func TestTaskRepositoryReopenClearsClaimAndPartialState(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	claimed := "agent-a"
	created := createTestTask(t, repo, task.Task{
		ProjectID: 1,
		Title:     "Completed task",
		Status:    task.StatusDone,
		ClaimedBy: &claimed,
		AcceptanceCriteria: []task.AcceptanceCriterion{
			{Text: "Previously verified", Satisfied: true},
		},
	})
	updatedAt := testNow.Add(time.Minute)
	criteria := []task.AcceptanceCriterion{{Text: "Previously verified", Satisfied: false}}
	updated, err := repo.Reopen(context.Background(), created.ID, "Reopened: verification failed", criteria, updatedAt)
	if err != nil {
		t.Fatalf("Reopen() error = %v", err)
	}
	if updated.Status != task.StatusUnassigned || updated.LastSummary != "Reopened: verification failed" {
		t.Fatalf("Reopen() task = %+v", updated)
	}
	if updated.ClaimedBy != nil || updated.ClaimedAt != nil {
		t.Fatalf("reopened task retained claim: %+v", updated)
	}
	if !updated.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("UpdatedAt = %v, want %v", updated.UpdatedAt, updatedAt)
	}
	if len(updated.AcceptanceCriteria) != 1 || updated.AcceptanceCriteria[0].Satisfied {
		t.Fatalf("criteria = %+v, want repository to persist reopened criteria", updated.AcceptanceCriteria)
	}
}

func TestTaskRepositoryUpdateStatusNotFound(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)

	_, err := repo.UpdateStatus(context.Background(), core.TaskID(99), task.StatusInProgress, task.StatusUpdate{Status: task.StatusDone}, testNow)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("UpdateStatus() error = %v, want ErrNotFound", err)
	}
}

func TestTaskRepositoryUpdateInfo(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	ctx := context.Background()
	agent := "agent-a"
	parent := createTestTask(t, repo, task.Task{ProjectID: 1, Title: "Parent"})
	created := createTestTask(t, repo, task.Task{
		ProjectID:   1,
		ParentID:    &parent.ID,
		Title:       "Original",
		Description: "Details",
		Status:      task.StatusInProgress,
		ClaimedBy:   &agent,
		LastSummary: "working",
	})
	updatedAt := testNow.Add(time.Minute)
	title := "Updated"
	description := "New details"

	updated, err := repo.UpdateInfo(ctx, created.ID, task.InfoUpdate{
		Title:       &title,
		Description: &description,
	}, updatedAt)
	if err != nil {
		t.Fatalf("UpdateInfo() error = %v", err)
	}
	if updated.Title != title || updated.Description != description {
		t.Fatalf("UpdateInfo() = %+v", updated)
	}
	if updated.Status != task.StatusInProgress {
		t.Fatalf("Status = %q, want %q", updated.Status, task.StatusInProgress)
	}
	if updated.ClaimedBy == nil || *updated.ClaimedBy != agent {
		t.Fatalf("ClaimedBy = %v, want %s", updated.ClaimedBy, agent)
	}
	if updated.LastSummary != "working" {
		t.Fatalf("LastSummary = %q, want working", updated.LastSummary)
	}
	if updated.ParentID == nil || *updated.ParentID != parent.ID {
		t.Fatalf("ParentID = %v, want %v", updated.ParentID, parent.ID)
	}
	if !updated.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("UpdatedAt = %v, want %v", updated.UpdatedAt, updatedAt)
	}

	updated, err = repo.UpdateInfo(ctx, created.ID, task.InfoUpdate{ClearParent: true}, updatedAt.Add(time.Minute))
	if err != nil {
		t.Fatalf("UpdateInfo(clear parent) error = %v", err)
	}
	if updated.ParentID != nil {
		t.Fatalf("ParentID = %v, want nil", updated.ParentID)
	}
}

func TestTaskRepositoryUpdateInfoNotFound(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	title := "Missing"

	_, err := repo.UpdateInfo(context.Background(), core.TaskID(99), task.InfoUpdate{Title: &title}, testNow)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("UpdateInfo() error = %v, want ErrNotFound", err)
	}
}

func TestTaskRepositoryDelete(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	ctx := context.Background()
	created := createTestTask(t, repo, task.Task{ProjectID: 1, Title: "Delete me"})

	if err := repo.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := repo.Get(ctx, created.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Get(deleted) error = %v, want ErrNotFound", err)
	}
	if err := repo.Delete(ctx, created.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("second Delete() error = %v, want ErrNotFound", err)
	}
}

func TestTaskRepositoryHasChildren(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	ctx := context.Background()
	parent := createTestTask(t, repo, task.Task{ProjectID: 1, Title: "Parent"})
	createTestTask(t, repo, task.Task{ProjectID: 1, ParentID: &parent.ID, Title: "Child"})

	hasChildren, err := repo.HasChildren(ctx, parent.ID)
	if err != nil {
		t.Fatalf("HasChildren() error = %v", err)
	}
	if !hasChildren {
		t.Fatal("HasChildren() = false, want true")
	}

	hasChildren, err = repo.HasChildren(ctx, core.TaskID(99))
	if err != nil {
		t.Fatalf("HasChildren(missing) error = %v", err)
	}
	if hasChildren {
		t.Fatal("HasChildren(missing) = true, want false")
	}
}

func TestTaskRepositoryReleaseAssociation(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	releaseID := createTestRelease(t, NewReleaseRepository(db.Gorm), release.Release{ProjectID: 1, Name: "release", VersionTag: "v1"}).ID

	created := createTestTask(t, repo, task.Task{
		ProjectID: 1,
		Title:     "Assigned",
		ReleaseID: &releaseID,
	})
	if created.ReleaseID == nil || *created.ReleaseID != releaseID {
		t.Fatalf("created ReleaseID = %v, want %v", created.ReleaseID, releaseID)
	}

	got, err := repo.Get(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.ReleaseID == nil || *got.ReleaseID != releaseID {
		t.Fatalf("Get() ReleaseID = %v, want %v", got.ReleaseID, releaseID)
	}

	cleared, err := repo.UpdateInfo(context.Background(), created.ID, task.InfoUpdate{ClearRelease: true}, testNow.Add(time.Minute))
	if err != nil {
		t.Fatalf("UpdateInfo(clear) error = %v", err)
	}
	if cleared.ReleaseID != nil {
		t.Fatalf("cleared ReleaseID = %v, want nil", cleared.ReleaseID)
	}
}

func TestClaimIdentityAndExplicitTakeover(t *testing.T) {
	db := openTestDB(t)
	repo := NewTaskRepository(db.Gorm)
	ctx := context.Background()
	item := createTestTask(t, repo, task.Task{ProjectID: 1, Title: "Identity"})
	agent := task.AgentInfo{Label: "agent", SessionID: "one"}
	if _, err := repo.Claim(ctx, item.ID, agent, testNow); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Claim(ctx, item.ID, agent, testNow); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	for _, other := range []task.AgentInfo{{Label: "agent", SessionID: "two"}, {Label: "other", SessionID: "one"}, {Label: "agent"}, {}} {
		if _, err := repo.Claim(ctx, item.ID, other, testNow); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("claim %+v: %v", other, err)
		}
	}
	if _, err := repo.Claim(ctx, item.ID, task.AgentInfo{Label: "new", Takeover: true}, testNow); err != nil {
		t.Fatalf("takeover: %v", err)
	}
	if _, err := repo.Claim(ctx, item.ID, task.AgentInfo{Label: "new"}, testNow); err != nil {
		t.Fatalf("label refresh: %v", err)
	}
}
