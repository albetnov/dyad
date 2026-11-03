package attachment

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/albetnov/dyad/internal/core"
)

func TestChangeHookNotifiesOnWrites(t *testing.T) {
	dir := t.TempDir()
	store := filepath.Join(dir, "attachments")
	source := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return path
	}

	repo := &fakeRepository{}
	service := NewService(repo, fakeTasks{}, core.SystemClock{}, store)
	var notified []core.ProjectID
	service.SetChangeHook(func(_ context.Context, id core.ProjectID) {
		notified = append(notified, id)
	})
	ctx := context.Background()

	first, err := service.Add(ctx, AddInput{ProjectID: 1, SourcePath: source("first.png", "first")})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	second, err := service.Add(ctx, AddInput{ProjectID: 1, SourcePath: source("second.png", "second")})
	if err != nil {
		t.Fatalf("second Add() error = %v", err)
	}
	updated, err := service.Update(ctx, UpdateInput{ID: first.ID, SourcePath: source("first.png", "first revision")})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if _, err := service.Supersede(ctx, second.ID, updated.ID); err != nil {
		t.Fatalf("Supersede() error = %v", err)
	}
	if _, err := service.Delete(ctx, updated.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	if len(notified) != 5 {
		t.Fatalf("notifications = %v, want 5", notified)
	}
	for _, id := range notified {
		if id != 1 {
			t.Fatalf("notification id = %v, want 1", id)
		}
	}

	notified = nil
	if _, err := service.Add(ctx, AddInput{ProjectID: 1}); err == nil {
		t.Fatal("Add() without source error = nil")
	}
	if _, err := service.Update(ctx, UpdateInput{ID: 999, SourcePath: source("third.png", "third")}); err == nil {
		t.Fatal("Update() missing attachment error = nil")
	}
	if _, err := service.Supersede(ctx, second.ID, second.ID); err == nil {
		t.Fatal("Supersede() with itself error = nil")
	}
	if _, err := service.Delete(ctx, 999); err == nil {
		t.Fatal("Delete() missing attachment error = nil")
	}
	if len(notified) != 0 {
		t.Fatalf("failed writes notified: %v", notified)
	}
}
