package project

import (
	"context"
	"testing"

	"github.com/albetnov/dyad/internal/core"
)

func TestChangeHookNotifiesOnWrites(t *testing.T) {
	repo := newFakeRepository()
	service := NewService(repo)
	var notified []core.ProjectID
	service.SetChangeHook(func(_ context.Context, id core.ProjectID) {
		notified = append(notified, id)
	})

	root := makeGitRepository(t)
	registered, err := service.Register(context.Background(), RegisterInput{Path: root})
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if _, err := service.Register(context.Background(), RegisterInput{Path: root}); err != nil {
		t.Fatalf("second Register() error = %v", err)
	}
	if _, err := service.Register(context.Background(), RegisterInput{Path: root, Name: "Renamed"}); err != nil {
		t.Fatalf("rename Register() error = %v", err)
	}
	if _, err := service.UpdateDescription(context.Background(), registered.ID, "cover"); err != nil {
		t.Fatalf("UpdateDescription() error = %v", err)
	}

	if len(notified) != 3 {
		t.Fatalf("notifications = %v, want 3", notified)
	}
	for _, id := range notified {
		if id != registered.ID {
			t.Fatalf("notification id = %v, want %v", id, registered.ID)
		}
	}

	notified = nil
	if _, err := service.UpdateDescription(context.Background(), 999, "missing"); err == nil {
		t.Fatal("UpdateDescription() missing project error = nil")
	}
	if len(notified) != 0 {
		t.Fatalf("failed writes notified: %v", notified)
	}
}
