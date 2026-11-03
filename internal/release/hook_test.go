package release

import (
	"context"
	"testing"

	"github.com/albetnov/dyad/internal/core"
)

func TestChangeHookNotifiesOnWrites(t *testing.T) {
	service, _, blockers := newTestService()
	var notified []core.ProjectID
	service.SetChangeHook(func(_ context.Context, id core.ProjectID) {
		notified = append(notified, id)
	})
	ctx := context.Background()

	first, err := service.Declare(ctx, DeclareInput{ProjectID: 1, Name: "First", VersionTag: "v1"})
	if err != nil {
		t.Fatalf("Declare() error = %v", err)
	}
	if _, err := service.Cut(ctx, CutInput{ReleaseID: first.ID}); err != nil {
		t.Fatalf("Cut() error = %v", err)
	}
	second, err := service.Declare(ctx, DeclareInput{ProjectID: 1, Name: "Second", VersionTag: "v2"})
	if err != nil {
		t.Fatalf("second Declare() error = %v", err)
	}

	if len(notified) != 3 {
		t.Fatalf("notifications = %v, want 3", notified)
	}
	for _, id := range notified {
		if id != 1 {
			t.Fatalf("notification id = %v, want 1", id)
		}
	}

	notified = nil
	blockers.blockers[second.ID] = []Blocker{{QuestionID: 1, Question: "Blocked"}}
	if _, err := service.Cut(ctx, CutInput{ReleaseID: second.ID}); err == nil {
		t.Fatal("blocked Cut() error = nil")
	}
	if _, err := service.Declare(ctx, DeclareInput{ProjectID: 1, VersionTag: "v3"}); err == nil {
		t.Fatal("Declare() without name error = nil")
	}
	if _, err := service.Cut(ctx, CutInput{ReleaseID: 999}); err == nil {
		t.Fatal("Cut() missing release error = nil")
	}
	if len(notified) != 0 {
		t.Fatalf("failed writes notified: %v", notified)
	}
}
