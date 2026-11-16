package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/ledgersync"
)

func TestSyncSettingsRepository(t *testing.T) {
	db := openTestDB(t)
	ensureTestProject(t, db.Gorm, 1)
	repo := NewSyncSettingsRepository(db.Gorm)
	ctx := context.Background()

	if _, err := repo.Get(ctx, 1); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Get() missing error = %v, want not found", err)
	}

	settings := ledgersync.Settings{
		ProjectID:  1,
		MirrorPath: "/repo/.dyad/ledger",
	}
	if err := repo.Upsert(ctx, settings); err != nil {
		t.Fatalf("Upsert() error = %v", err)
	}
	got, err := repo.Get(ctx, 1)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got != settings {
		t.Fatalf("Get() = %+v, want %+v", got, settings)
	}

	settings.MirrorPath = "/repo/.dyad/other"
	if err := repo.Upsert(ctx, settings); err != nil {
		t.Fatalf("second Upsert() error = %v", err)
	}
	got, err = repo.Get(ctx, 1)
	if err != nil {
		t.Fatalf("second Get() error = %v", err)
	}
	if got.MirrorPath != "/repo/.dyad/other" {
		t.Fatalf("Get() path = %q", got.MirrorPath)
	}

	if err := repo.Delete(ctx, 1); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := repo.Get(ctx, 1); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Get() after delete error = %v, want not found", err)
	}
	if err := repo.Delete(ctx, 1); err != nil {
		t.Fatalf("second Delete() error = %v", err)
	}
}
