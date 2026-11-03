package question

import (
	"context"
	"errors"
	"testing"

	"github.com/albetnov/dyad/internal/core"
)

func TestChangeHookNotifiesOnWrites(t *testing.T) {
	service, _, _, promoter := newTestService()
	var notified []core.ProjectID
	service.SetChangeHook(func(_ context.Context, id core.ProjectID) {
		notified = append(notified, id)
	})
	ctx := context.Background()

	created, err := service.Create(ctx, CreateInput{ProjectID: 1, Question: "Which store?"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if _, err := service.Resolve(ctx, ResolveInput{QuestionID: created.ID, Decision: "SQLite"}); err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}

	if len(notified) != 2 {
		t.Fatalf("notifications = %v, want 2", notified)
	}
	for _, id := range notified {
		if id != 1 {
			t.Fatalf("notification id = %v, want 1", id)
		}
	}

	notified = nil
	if _, err := service.Create(ctx, CreateInput{ProjectID: 1}); err == nil {
		t.Fatal("Create() without question error = nil")
	}
	if _, err := service.Resolve(ctx, ResolveInput{QuestionID: 999, Decision: "No"}); err == nil {
		t.Fatal("Resolve() missing question error = nil")
	}

	unresolved, err := service.Create(ctx, CreateInput{ProjectID: 1, Question: "Second?"})
	if err != nil {
		t.Fatalf("second Create() error = %v", err)
	}
	notified = nil
	promoter.err = errors.New("promoter failed")
	if _, err := service.Resolve(ctx, ResolveInput{QuestionID: unresolved.ID, Decision: "No"}); err == nil {
		t.Fatal("Resolve() promoter failure error = nil")
	}
	if len(notified) != 0 {
		t.Fatalf("failed writes notified: %v", notified)
	}
}
