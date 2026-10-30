package sqlite

import (
	"context"
	"errors"
	"testing"

	"gorm.io/gorm"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
)

func TestProjectRepositoryUpsert(t *testing.T) {
	db := openTestDB(t)
	repo := NewProjectRepository(db.Gorm)
	ctx := context.Background()

	first, err := repo.Upsert(ctx, project.Project{Name: "Dyad", RootPath: "/tmp/dyad"})
	if err != nil {
		t.Fatalf("first Upsert() error = %v", err)
	}
	if first.ID == 0 {
		t.Fatal("first Upsert() ID = 0")
	}
	if !first.CreatedAt.Equal(testNow) {
		t.Fatalf("CreatedAt = %v, want %v", first.CreatedAt, testNow)
	}

	second, err := repo.Upsert(ctx, project.Project{Name: "Renamed", RootPath: "/tmp/dyad"})
	if err != nil {
		t.Fatalf("second Upsert() error = %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("second ID = %v, want %v", second.ID, first.ID)
	}
	if second.Name != "Renamed" {
		t.Fatalf("second Name = %q, want Renamed", second.Name)
	}

	count, err := gorm.G[projectRow](db.Gorm).Count(ctx, "id")
	if err != nil {
		t.Fatalf("Count() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("project count = %d, want 1", count)
	}
}

func TestProjectRepositoryByRootPathNotFound(t *testing.T) {
	db := openTestDB(t)
	repo := NewProjectRepository(db.Gorm)

	_, err := repo.ByRootPath(context.Background(), "/tmp/missing")
	if err == nil {
		t.Fatal("ByRootPath() error = nil, want error")
	}
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("ByRootPath() error = %v, want ErrNotFound", err)
	}
}
