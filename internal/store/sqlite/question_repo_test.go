package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/task"
)

func createTestQuestionRecord(t *testing.T, repo *QuestionRepository, q question.Question) question.Question {
	t.Helper()

	ensureTestProject(t, repo.db, q.ProjectID)

	if q.Status == "" {
		q.Status = question.StatusOpen
	}
	if q.Priority == "" {
		q.Priority = question.PriorityMedium
	}
	if q.CreatedAt.IsZero() {
		q.CreatedAt = testNow
	}
	if q.UpdatedAt.IsZero() {
		q.UpdatedAt = testNow
	}

	created, err := repo.Create(context.Background(), q)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	return created
}

func TestQuestionRepositoryCreateGet(t *testing.T) {
	db := openTestDB(t)
	repo := NewQuestionRepository(db.Gorm)
	taskID := createTestTask(t, NewTaskRepository(db.Gorm), task.Task{ProjectID: 1, Title: "anchor"}).ID

	created := createTestQuestionRecord(t, repo, question.Question{
		ProjectID:  1,
		TaskID:     &taskID,
		PathScopes: []string{"src/auth/**", "tests/auth/*.go"},
		Question:   "Should tokens rotate?",
		Context:    "Security review",
		Priority:   question.PriorityHigh,
	})
	if created.ID == 0 {
		t.Fatal("Create() ID = 0")
	}

	got, err := repo.Get(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Question != "Should tokens rotate?" || got.Context != "Security review" {
		t.Fatalf("Get() = %+v", got)
	}
	if got.TaskID == nil || *got.TaskID != taskID {
		t.Fatalf("TaskID = %v, want %v", got.TaskID, taskID)
	}
	if len(got.PathScopes) != 2 || got.PathScopes[0] != "src/auth/**" {
		t.Fatalf("PathScopes = %v", got.PathScopes)
	}
	if got.Priority != question.PriorityHigh || got.Status != question.StatusOpen {
		t.Fatalf("lifecycle = %+v", got)
	}

	_, err = repo.Get(context.Background(), core.QuestionID(99))
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Get(missing) error = %v, want ErrNotFound", err)
	}
}

func TestQuestionRepositoryList(t *testing.T) {
	db := openTestDB(t)
	repo := NewQuestionRepository(db.Gorm)

	first := createTestQuestionRecord(t, repo, question.Question{ProjectID: 1, Question: "First"})
	createTestQuestionRecord(t, repo, question.Question{ProjectID: 1, Question: "Second"})
	createTestQuestionRecord(t, repo, question.Question{ProjectID: 2, Question: "Other"})

	all, err := repo.List(context.Background(), 1, nil)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(all) != 2 || all[0].ID != first.ID {
		t.Fatalf("List() = %+v", all)
	}

	open := question.StatusOpen
	filtered, err := repo.List(context.Background(), 1, &open)
	if err != nil {
		t.Fatalf("List(filtered) error = %v", err)
	}
	if len(filtered) != 2 {
		t.Fatalf("filtered = %+v", filtered)
	}
}

func TestQuestionRepositoryResolve(t *testing.T) {
	db := openTestDB(t)
	repo := NewQuestionRepository(db.Gorm)
	ctx := context.Background()
	created := createTestQuestionRecord(t, repo, question.Question{ProjectID: 1, Question: "Question"})
	decisionID := createTestDecisionRecord(t, NewDecisionRepository(db.Gorm), decision.Decision{ProjectID: 1, Title: "resolution"}).ID
	resolvedAt := testNow.Add(time.Minute)

	resolved, err := repo.Resolve(ctx, created.ID, decisionID, resolvedAt)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if resolved.Status != question.StatusResolved {
		t.Fatalf("Status = %q", resolved.Status)
	}
	if resolved.ResolutionDecisionID == nil || *resolved.ResolutionDecisionID != decisionID {
		t.Fatalf("ResolutionDecisionID = %v, want %v", resolved.ResolutionDecisionID, decisionID)
	}
	if resolved.ResolvedAt == nil || !resolved.ResolvedAt.Equal(resolvedAt) {
		t.Fatalf("ResolvedAt = %v, want %v", resolved.ResolvedAt, resolvedAt)
	}

	_, err = repo.Resolve(ctx, created.ID, decisionID, resolvedAt.Add(time.Minute))
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("second Resolve() error = %v, want ErrConflict", err)
	}

	_, err = repo.Resolve(ctx, core.QuestionID(99), decisionID, resolvedAt)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing Resolve() error = %v, want ErrNotFound", err)
	}
}

func TestQuestionRepositoryCriticalOpenForRelease(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()
	releaseRepo := NewReleaseRepository(db.Gorm)
	taskRepo := NewTaskRepository(db.Gorm)
	repo := NewQuestionRepository(db.Gorm)

	releaseID := createTestRelease(t, releaseRepo, release.Release{
		ProjectID:  1,
		Name:       "Release",
		VersionTag: "v1",
	}).ID
	otherReleaseID := createTestRelease(t, releaseRepo, release.Release{
		ProjectID:  1,
		Name:       "Other",
		VersionTag: "v2",
	}).ID
	taskID := createTestTask(t, taskRepo, task.Task{
		ProjectID: 1,
		Title:     "Release task",
		ReleaseID: &releaseID,
	}).ID

	direct := createTestQuestionRecord(t, repo, question.Question{
		ProjectID: 1,
		ReleaseID: &releaseID,
		Question:  "Direct blocker",
		Priority:  question.PriorityCritical,
	})
	viaTask := createTestQuestionRecord(t, repo, question.Question{
		ProjectID: 1,
		TaskID:    &taskID,
		Question:  "Task blocker",
		Priority:  question.PriorityCritical,
	})
	createTestQuestionRecord(t, repo, question.Question{
		ProjectID: 1,
		ReleaseID: &releaseID,
		Question:  "High priority",
		Priority:  question.PriorityHigh,
	})
	createTestQuestionRecord(t, repo, question.Question{
		ProjectID: 1,
		ReleaseID: &releaseID,
		Question:  "Resolved blocker",
		Priority:  question.PriorityCritical,
		Status:    question.StatusResolved,
	})
	createTestQuestionRecord(t, repo, question.Question{
		ProjectID: 1,
		ReleaseID: &otherReleaseID,
		Question:  "Other release blocker",
		Priority:  question.PriorityCritical,
	})

	blockers, err := repo.CriticalOpenForRelease(ctx, 1, releaseID)
	if err != nil {
		t.Fatalf("CriticalOpenForRelease() error = %v", err)
	}
	if len(blockers) != 2 || blockers[0].ID != direct.ID || blockers[1].ID != viaTask.ID {
		t.Fatalf("blockers = %+v, want [%s %s]", blockers, direct.ID, viaTask.ID)
	}
}
