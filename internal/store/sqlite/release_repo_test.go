package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/release"
)

func createTestRelease(t *testing.T, repo *ReleaseRepository, item release.Release) release.Release {
	t.Helper()

	ensureTestProject(t, repo.db, item.ProjectID)

	if item.Status == "" {
		item.Status = release.StatusPlanned
	}
	if item.CreatedAt.IsZero() {
		item.CreatedAt = testNow
	}
	if item.UpdatedAt.IsZero() {
		item.UpdatedAt = testNow
	}

	created, err := repo.Create(context.Background(), item)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	return created
}

func TestReleaseRepositoryCreateGetList(t *testing.T) {
	db := openTestDB(t)
	repo := NewReleaseRepository(db.Gorm)

	created := createTestRelease(t, repo, release.Release{
		ProjectID:    1,
		Name:         "First",
		VersionTag:   "v1.0.0-beta",
		GitCommit:    "abc123",
		GitTag:       "v1.0.0-beta",
		GitRemoteURL: "https://example.com/team/repo.git",
	})
	createTestRelease(t, repo, release.Release{ProjectID: 1, Name: "Second", VersionTag: "v1.0.0"})
	createTestRelease(t, repo, release.Release{ProjectID: 2, Name: "Other", VersionTag: "v2"})

	got, err := repo.Get(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Name != "First" || got.VersionTag != "v1.0.0-beta" || got.Status != release.StatusPlanned {
		t.Fatalf("Get() = %+v", got)
	}
	if got.GitCommit != "abc123" || got.GitTag != "v1.0.0-beta" || got.GitRemoteURL != "https://example.com/team/repo.git" {
		t.Fatalf("Git metadata = %+v", got)
	}

	all, err := repo.List(context.Background(), 1, nil)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(all) != 2 || all[0].ID != created.ID {
		t.Fatalf("List() = %+v", all)
	}

	planned := release.StatusPlanned
	filtered, err := repo.List(context.Background(), 1, &planned)
	if err != nil {
		t.Fatalf("List(filtered) error = %v", err)
	}
	if len(filtered) != 2 {
		t.Fatalf("List(filtered) = %+v", filtered)
	}

	_, err = repo.Get(context.Background(), core.ReleaseID(99))
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Get(missing) error = %v, want ErrNotFound", err)
	}
}

func TestReleaseRepositoryRejectsDuplicateVersion(t *testing.T) {
	db := openTestDB(t)
	repo := NewReleaseRepository(db.Gorm)

	createTestRelease(t, repo, release.Release{ProjectID: 1, Name: "First", VersionTag: "v1"})
	_, err := repo.Create(context.Background(), release.Release{
		ProjectID:  1,
		Name:       "Duplicate",
		VersionTag: "v1",
		Status:     release.StatusPlanned,
		CreatedAt:  testNow,
		UpdatedAt:  testNow,
	})
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("Create(duplicate) error = %v, want ErrConflict", err)
	}
}

func TestReleaseRepositoryCut(t *testing.T) {
	db := openTestDB(t)
	repo := NewReleaseRepository(db.Gorm)
	created := createTestRelease(t, repo, release.Release{
		ProjectID:  1,
		Name:       "Release",
		VersionTag: "v1",
		GitCommit:  "old",
	})
	cutAt := testNow.Add(time.Hour)
	commit := "new"
	remote := "https://example.com/team/repo.git"

	cut, err := repo.Cut(context.Background(), created.ID, release.StatusPlanned, release.CutUpdate{
		GitCommit:    &commit,
		GitRemoteURL: &remote,
		Forced:       true,
	}, cutAt)
	if err != nil {
		t.Fatalf("Cut() error = %v", err)
	}
	if cut.Status != release.StatusCut || !cut.Forced {
		t.Fatalf("Cut() = %+v", cut)
	}
	if cut.GitCommit != "new" || cut.GitTag != "" || cut.GitRemoteURL != remote {
		t.Fatalf("Cut() Git metadata = %+v", cut)
	}
	if cut.CutAt == nil || !cut.CutAt.Equal(cutAt) {
		t.Fatalf("CutAt = %v, want %v", cut.CutAt, cutAt)
	}

	_, err = repo.Cut(context.Background(), created.ID, release.StatusPlanned, release.CutUpdate{}, cutAt)
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("second Cut() error = %v, want ErrConflict", err)
	}
}
