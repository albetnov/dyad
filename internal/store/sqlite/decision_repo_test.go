package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
)

func createTestDecisionRecord(t *testing.T, repo *DecisionRepository, record decision.Decision) decision.Decision {
	t.Helper()

	ensureTestProject(t, repo.db, record.ProjectID)

	if record.Status == "" {
		record.Status = decision.StatusProposed
	}
	if record.CreatedAt.IsZero() {
		record.CreatedAt = testNow
	}
	if record.UpdatedAt.IsZero() {
		record.UpdatedAt = testNow
	}

	created, err := repo.Create(context.Background(), record)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	return created
}

func TestDecisionRepositoryCreateGet(t *testing.T) {
	db := openTestDB(t)
	repo := NewDecisionRepository(db.Gorm)

	created := createTestDecisionRecord(t, repo, decision.Decision{
		ProjectID:         1,
		Title:             "Use SQLite",
		Context:           "Local-first",
		OptionsConsidered: []string{"Postgres", "DuckDB"},
		Decision:          "Use embedded SQLite",
		Consequences:      "No server",
		PathScopes:        []string{"internal/store/**", "internal/config/*.go"},
	})
	if created.ID == 0 {
		t.Fatal("Create() ID = 0")
	}

	got, err := repo.Get(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Title != "Use SQLite" || got.Context != "Local-first" || got.Decision != "Use embedded SQLite" {
		t.Fatalf("Get() = %+v", got)
	}
	if len(got.OptionsConsidered) != 2 || got.OptionsConsidered[0] != "Postgres" {
		t.Fatalf("OptionsConsidered = %+v", got.OptionsConsidered)
	}
	if len(got.PathScopes) != 2 || got.PathScopes[0] != "internal/store/**" {
		t.Fatalf("PathScopes = %v", got.PathScopes)
	}
	if got.Status != decision.StatusProposed {
		t.Fatalf("Status = %q", got.Status)
	}

	_, err = repo.Get(context.Background(), core.DecisionID(99))
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Get(missing) error = %v, want ErrNotFound", err)
	}
}

func TestDecisionRepositoryList(t *testing.T) {
	db := openTestDB(t)
	repo := NewDecisionRepository(db.Gorm)

	first := createTestDecisionRecord(t, repo, decision.Decision{ProjectID: 1, Title: "First", Decision: "First"})
	createTestDecisionRecord(t, repo, decision.Decision{ProjectID: 1, Title: "Second", Decision: "Second"})
	createTestDecisionRecord(t, repo, decision.Decision{ProjectID: 2, Title: "Other", Decision: "Other"})

	all, err := repo.List(context.Background(), 1, nil)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(all) != 2 || all[0].ID != first.ID {
		t.Fatalf("List() = %+v", all)
	}

	accepted := decision.StatusAccepted
	if _, err := repo.UpdateStatus(context.Background(), first.ID, decision.StatusProposed, accepted, testNow); err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}
	filtered, err := repo.List(context.Background(), 1, &accepted)
	if err != nil {
		t.Fatalf("List(filtered) error = %v", err)
	}
	if len(filtered) != 1 || filtered[0].ID != first.ID {
		t.Fatalf("filtered = %+v", filtered)
	}
}

func TestDecisionRepositoryUpdateStatus(t *testing.T) {
	db := openTestDB(t)
	repo := NewDecisionRepository(db.Gorm)
	ctx := context.Background()
	created := createTestDecisionRecord(t, repo, decision.Decision{ProjectID: 1, Title: "Decision", Decision: "Do it"})
	decidedAt := testNow.Add(time.Minute)

	updated, err := repo.UpdateStatus(ctx, created.ID, decision.StatusProposed, decision.StatusAccepted, decidedAt)
	if err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}
	if updated.Status != decision.StatusAccepted {
		t.Fatalf("Status = %q", updated.Status)
	}
	if updated.DecidedAt == nil || !updated.DecidedAt.Equal(decidedAt) {
		t.Fatalf("DecidedAt = %v, want %v", updated.DecidedAt, decidedAt)
	}

	_, err = repo.UpdateStatus(ctx, created.ID, decision.StatusProposed, decision.StatusRejected, decidedAt)
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("stale UpdateStatus() error = %v, want ErrConflict", err)
	}

	_, err = repo.UpdateStatus(ctx, core.DecisionID(99), decision.StatusProposed, decision.StatusAccepted, decidedAt)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing UpdateStatus() error = %v, want ErrNotFound", err)
	}
}

func TestDecisionRepositorySupersede(t *testing.T) {
	db := openTestDB(t)
	repo := NewDecisionRepository(db.Gorm)
	ctx := context.Background()
	oldDecision := createTestDecisionRecord(t, repo, decision.Decision{
		ProjectID:  1,
		Title:      "Old",
		Decision:   "Old decision",
		Status:     decision.StatusAccepted,
		PathScopes: []string{"src/**"},
	})
	replacement := createTestDecisionRecord(t, repo, decision.Decision{
		ProjectID:  1,
		Title:      "New",
		Decision:   "New decision",
		Status:     decision.StatusAccepted,
		PathScopes: []string{"src/**"},
	})
	at := testNow.Add(time.Minute)

	superseded, err := repo.Supersede(ctx, oldDecision.ID, replacement.ID, at)
	if err != nil {
		t.Fatalf("Supersede() error = %v", err)
	}
	if superseded.Status != decision.StatusSuperseded {
		t.Fatalf("Status = %q", superseded.Status)
	}
	if superseded.SupersededByID == nil || *superseded.SupersededByID != replacement.ID {
		t.Fatalf("SupersededByID = %v, want %v", superseded.SupersededByID, replacement.ID)
	}
	if superseded.SupersededAt == nil || !superseded.SupersededAt.Equal(at) {
		t.Fatalf("SupersededAt = %v, want %v", superseded.SupersededAt, at)
	}

	updatedReplacement, err := repo.Get(ctx, replacement.ID)
	if err != nil {
		t.Fatalf("Get(replacement) error = %v", err)
	}
	if updatedReplacement.SupersedesID == nil || *updatedReplacement.SupersedesID != oldDecision.ID {
		t.Fatalf("SupersedesID = %v, want %v", updatedReplacement.SupersedesID, oldDecision.ID)
	}
}

func TestDecisionRepositorySupersedeRejectsInvalidReplacement(t *testing.T) {
	db := openTestDB(t)
	repo := NewDecisionRepository(db.Gorm)
	ctx := context.Background()
	oldDecision := createTestDecisionRecord(t, repo, decision.Decision{
		ProjectID: 1,
		Title:     "Old",
		Decision:  "Old decision",
		Status:    decision.StatusAccepted,
	})
	replacement := createTestDecisionRecord(t, repo, decision.Decision{
		ProjectID: 1,
		Title:     "New",
		Decision:  "New decision",
	})

	if _, err := repo.Supersede(ctx, oldDecision.ID, replacement.ID, testNow); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("Supersede() error = %v, want ErrConflict", err)
	}
	saved, err := repo.Get(ctx, oldDecision.ID)
	if err != nil {
		t.Fatalf("Get(old) error = %v", err)
	}
	if saved.Status != decision.StatusAccepted || saved.SupersededByID != nil {
		t.Fatalf("old decision changed despite failed transaction: %+v", saved)
	}
}
