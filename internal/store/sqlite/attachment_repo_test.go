package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/search"
	"github.com/albetnov/dyad/internal/task"
)

func TestAttachmentRepositoryCreateGetList(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	registered := createTestProject(t, NewProjectRepository(db.Gorm), "Alpha", "/tmp/alpha")
	taskRepo := NewTaskRepository(db.Gorm)
	first := createTestTask(t, taskRepo, task.Task{ProjectID: registered.ID, Title: "First"})
	second := createTestTask(t, taskRepo, task.Task{ProjectID: registered.ID, Title: "Second"})

	repo := NewAttachmentRepository(db.Gorm)
	created := createTestAttachment(t, repo, attachment.Attachment{
		ProjectID: registered.ID,
		TaskID:    &first.ID,
		Filename:  "spec.md",
		Path:      "/tmp/alpha/spec.md",
		MediaType: "text/markdown",
		Size:      12,
		Caption:   "OAuth specification",
	}, "# OAuth\nRefresh-token rotation")
	if created.ID == 0 {
		t.Fatal("Create() ID = 0")
	}

	got, err := repo.Get(ctx, created.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got.Filename != "spec.md" || got.Caption != "OAuth specification" ||
		got.TaskID == nil || *got.TaskID != first.ID {
		t.Fatalf("Get() = %+v", got)
	}

	all, err := repo.List(ctx, registered.ID, nil)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(all) != 1 {
		t.Fatalf("List() = %+v", all)
	}

	limited, err := repo.List(ctx, registered.ID, &second.ID)
	if err != nil {
		t.Fatalf("List(task) error = %v", err)
	}
	if len(limited) != 0 {
		t.Fatalf("List(second) = %+v", limited)
	}

	if _, err := repo.Get(ctx, core.AttachmentID(99)); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Get(missing) error = %v, want ErrNotFound", err)
	}
}

func TestAttachmentTextIsSearchable(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	registered := createTestProject(t, NewProjectRepository(db.Gorm), "Alpha", "/tmp/alpha")
	taskRepo := NewTaskRepository(db.Gorm)
	tsk := createTestTask(t, taskRepo, task.Task{ProjectID: registered.ID, Title: "Auth"})

	repo := NewAttachmentRepository(db.Gorm)
	createTestAttachment(t, repo, attachment.Attachment{
		ProjectID: registered.ID,
		TaskID:    &tsk.ID,
		Filename:  "schema.json",
		Path:      "/tmp/alpha/schema.json",
		MediaType: "application/json",
		Size:      10,
		Caption:   "Discovery document",
		CreatedAt: testNow,
	}, `{"issuer":"https://issuer.example/oauth"}`)

	searching := search.NewService(NewSearchRepository(db.Gorm))
	results, err := searching.Search(ctx, search.Input{Text: "issuer.example"})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(results) != 1 || results[0].Kind != search.KindAttachment || results[0].ProjectName != "Alpha" {
		t.Fatalf("results = %+v", results)
	}
}

func createTestAttachment(t *testing.T, repo *AttachmentRepository, record attachment.Attachment, indexedText string) attachment.Attachment {
	t.Helper()

	if record.CreatedAt.IsZero() {
		record.CreatedAt = testNow
	}
	created, err := repo.Create(context.Background(), record, indexedText)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	return created
}
