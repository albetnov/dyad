package task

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

	first := addTestTask(t, service, 1, "First")
	if _, err := service.Claim(ctx, ClaimInput{TaskID: first.ID, Agent: agentInfo("agent")}); err != nil {
		t.Fatalf("Claim() error = %v", err)
	}
	if _, err := service.Unclaim(ctx, first.ID); err != nil {
		t.Fatalf("Unclaim() error = %v", err)
	}
	if _, err := service.UpdateStatus(ctx, UpdateStatusInput{TaskID: first.ID, Status: StatusCancelled}); err != nil {
		t.Fatalf("UpdateStatus() error = %v", err)
	}

	second := addTestTask(t, service, 1, "Second")
	title := "Renamed"
	if _, err := service.UpdateInfo(ctx, UpdateInfoInput{TaskID: second.ID, Title: &title}); err != nil {
		t.Fatalf("UpdateInfo() error = %v", err)
	}
	if err := service.Delete(ctx, second.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	if len(notified) != 7 {
		t.Fatalf("notifications = %v, want 7", notified)
	}
	for _, id := range notified {
		if id != 1 {
			t.Fatalf("notification id = %v, want 1", id)
		}
	}

	notified = nil
	if _, err := service.Add(ctx, AddInput{ProjectID: 1}); err == nil {
		t.Fatal("Add() without title error = nil")
	}
	if _, err := service.UpdateStatus(ctx, UpdateStatusInput{TaskID: second.ID, Status: StatusDone}); err == nil {
		t.Fatal("UpdateStatus() on deleted task error = nil")
	}
	if err := service.Delete(ctx, 999); err == nil {
		t.Fatal("Delete() missing task error = nil")
	}
	if len(notified) != 0 {
		t.Fatalf("failed writes notified: %v", notified)
	}
}
