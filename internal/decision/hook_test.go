package decision

import (
	"context"
	"testing"

	"github.com/albetnov/dyad/internal/core"
)

func TestChangeHookNotifiesOnWrites(t *testing.T) {
	service, _ := newTestService()
	var notified []core.ProjectID
	service.SetChangeHook(func(_ context.Context, id core.ProjectID) {
		notified = append(notified, id)
	})
	ctx := context.Background()

	first := createTestDecision(t, service, 1, "First")
	if _, err := service.Accept(ctx, first.ID); err != nil {
		t.Fatalf("Accept() error = %v", err)
	}
	rejected := createTestDecision(t, service, 1, "Rejected")
	if _, err := service.Reject(ctx, rejected.ID); err != nil {
		t.Fatalf("Reject() error = %v", err)
	}
	replacement := createTestDecision(t, service, 1, "Replacement")
	if _, err := service.Accept(ctx, replacement.ID); err != nil {
		t.Fatalf("Accept() replacement error = %v", err)
	}
	if _, err := service.Supersede(ctx, first.ID, replacement.ID); err != nil {
		t.Fatalf("Supersede() error = %v", err)
	}
	if _, err := service.CreateAccepted(ctx, CreateInput{
		ProjectID: 1,
		Title:     "Accepted on create",
		Decision:  "Do it",
	}); err != nil {
		t.Fatalf("CreateAccepted() error = %v", err)
	}

	if len(notified) != 9 {
		t.Fatalf("notifications = %v, want 9", notified)
	}
	for _, id := range notified {
		if id != 1 {
			t.Fatalf("notification id = %v, want 1", id)
		}
	}

	notified = nil
	if _, err := service.Create(ctx, CreateInput{ProjectID: 1, Decision: "Do it"}); err == nil {
		t.Fatal("Create() without title error = nil")
	}
	if _, err := service.Accept(ctx, 999); err == nil {
		t.Fatal("Accept() missing decision error = nil")
	}
	if len(notified) != 0 {
		t.Fatalf("failed writes notified: %v", notified)
	}
}
