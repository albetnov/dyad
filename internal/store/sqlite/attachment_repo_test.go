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

	all, err := repo.List(ctx, attachment.ListInput{ProjectID: registered.ID})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(all) != 1 {
		t.Fatalf("List() = %+v", all)
	}

	limited, err := repo.List(ctx, attachment.ListInput{ProjectID: registered.ID, TaskID: &second.ID})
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

	ensureTestProject(t, repo.db, record.ProjectID)

	if record.CreatedAt.IsZero() {
		record.CreatedAt = testNow
	}
	created, err := repo.Create(context.Background(), record, indexedText)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	return created
}

func TestAttachmentRepositoryRevisions(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	registered := createTestProject(t, NewProjectRepository(db.Gorm), "Alpha", "/tmp/alpha")
	taskRepo := NewTaskRepository(db.Gorm)
	tsk := createTestTask(t, taskRepo, task.Task{ProjectID: registered.ID, Title: "Spec"})

	repo := NewAttachmentRepository(db.Gorm)
	first := createTestAttachment(t, repo, attachment.Attachment{
		ProjectID: registered.ID,
		TaskID:    &tsk.ID,
		Filename:  "spec.md",
		Path:      "/tmp/alpha/spec-1.md",
		MediaType: "text/markdown",
		Size:      6,
		CreatedAt: testNow,
	}, "shared first revision")

	revision, err := repo.CreateRevision(ctx, attachment.Attachment{
		ProjectID:   registered.ID,
		TaskID:      &tsk.ID,
		Filename:    "spec.md",
		Path:        "/tmp/alpha/spec-2.md",
		MediaType:   "text/markdown",
		Size:        7,
		CreatedAt:   testNow,
		StorageKind: attachment.StorageDelta,
		DeltaBaseID: &first.ID,
	}, "shared second revision", first.ID)
	if err != nil {
		t.Fatalf("CreateRevision() error = %v", err)
	}
	if revision.StorageKind != attachment.StorageDelta || revision.DeltaBaseID == nil || *revision.DeltaBaseID != first.ID {
		t.Fatalf("revision = %+v", revision)
	}

	superseded, err := repo.Get(ctx, first.ID)
	if err != nil {
		t.Fatalf("Get(previous) error = %v", err)
	}
	if superseded.SupersededByID == nil || *superseded.SupersededByID != revision.ID {
		t.Fatalf("previous successor = %v", superseded.SupersededByID)
	}

	current, err := repo.List(ctx, attachment.ListInput{ProjectID: registered.ID})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(current) != 1 || current[0].ID != revision.ID {
		t.Fatalf("current revisions = %+v", current)
	}

	all, err := repo.List(ctx, attachment.ListInput{ProjectID: registered.ID, IncludeSuperseded: true})
	if err != nil {
		t.Fatalf("List(all) error = %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("all revisions = %+v", all)
	}

	if err := repo.Supersede(ctx, core.AttachmentID(99), revision.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Supersede(missing) error = %v, want ErrNotFound", err)
	}
	if _, err := repo.CreateRevision(ctx, attachment.Attachment{
		ProjectID: registered.ID,
		Filename:  "spec.md",
		Path:      "/tmp/alpha/spec-3.md",
		MediaType: "text/markdown",
		CreatedAt: testNow,
	}, "third", core.AttachmentID(99)); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("CreateRevision(missing) error = %v, want ErrNotFound", err)
	}

	// A revision that already has a successor cannot gain a second one, so a
	// writer branching from a stale base conflicts instead of orphaning it.
	if _, err := repo.CreateRevision(ctx, attachment.Attachment{
		ProjectID: registered.ID,
		Filename:  "spec.md",
		Path:      "/tmp/alpha/spec-4.md",
		MediaType: "text/markdown",
		CreatedAt: testNow,
	}, "stale branch", first.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("CreateRevision(superseded) error = %v, want ErrConflict", err)
	}
	afterConflict, err := repo.List(ctx, attachment.ListInput{ProjectID: registered.ID, IncludeSuperseded: true})
	if err != nil {
		t.Fatalf("List(after conflict) error = %v", err)
	}
	if len(afterConflict) != 2 {
		t.Fatalf("revisions after conflict = %+v, want the two committed revisions", afterConflict)
	}
}

func TestSearchSkipsSupersededAttachments(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	registered := createTestProject(t, NewProjectRepository(db.Gorm), "Alpha", "/tmp/alpha")
	repo := NewAttachmentRepository(db.Gorm)
	first := createTestAttachment(t, repo, attachment.Attachment{
		ProjectID: registered.ID,
		Filename:  "spec.md",
		Path:      "/tmp/alpha/spec-1.md",
		MediaType: "text/markdown",
		Size:      10,
		CreatedAt: testNow,
	}, "shared legacy specification text")
	revision, err := repo.CreateRevision(ctx, attachment.Attachment{
		ProjectID: registered.ID,
		Filename:  "spec.md",
		Path:      "/tmp/alpha/spec-2.md",
		MediaType: "text/markdown",
		Size:      11,
		CreatedAt: testNow,
	}, "shared current specification text", first.ID)
	if err != nil {
		t.Fatalf("CreateRevision() error = %v", err)
	}

	searching := search.NewService(NewSearchRepository(db.Gorm))
	results, err := searching.Search(ctx, search.Input{Text: "shared"})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(results) != 1 || results[0].ID != revision.ID.String() {
		t.Fatalf("results = %+v", results)
	}
}

func TestAttachmentRepositoryDeleteRevisions(t *testing.T) {
	db := openTestDB(t)
	ctx := context.Background()

	registered := createTestProject(t, NewProjectRepository(db.Gorm), "Alpha", "/tmp/alpha")
	repo := NewAttachmentRepository(db.Gorm)
	first := createTestAttachment(t, repo, attachment.Attachment{
		ProjectID: registered.ID,
		Filename:  "spec.md",
		Path:      "/tmp/alpha/spec-1.md",
		MediaType: "text/markdown",
		Size:      6,
		CreatedAt: testNow,
	}, "alpha revision text")
	second, err := repo.CreateRevision(ctx, attachment.Attachment{
		ProjectID: registered.ID,
		Filename:  "spec.md",
		Path:      "/tmp/alpha/spec-2.md",
		MediaType: "text/markdown",
		Size:      6,
		CreatedAt: testNow,
	}, "beta revision text", first.ID)
	if err != nil {
		t.Fatalf("CreateRevision() error = %v", err)
	}
	third, err := repo.CreateRevision(ctx, attachment.Attachment{
		ProjectID: registered.ID,
		Filename:  "spec.md",
		Path:      "/tmp/alpha/spec-3.md",
		MediaType: "text/markdown",
		Size:      7,
		CreatedAt: testNow,
	}, "gamma revision text", second.ID)
	if err != nil {
		t.Fatalf("CreateRevision() error = %v", err)
	}

	deleted, err := repo.DeleteRevisions(ctx, []core.AttachmentID{second.ID}, map[core.AttachmentID]*core.AttachmentID{first.ID: &third.ID})
	if err != nil {
		t.Fatalf("DeleteRevisions() error = %v", err)
	}
	if len(deleted) != 1 || deleted[0].ID != second.ID {
		t.Fatalf("deleted = %+v, want the middle revision", deleted)
	}

	relinked, err := repo.Get(ctx, first.ID)
	if err != nil {
		t.Fatalf("Get(first) error = %v", err)
	}
	if relinked.SupersededByID == nil || *relinked.SupersededByID != third.ID {
		t.Fatalf("first successor = %v, want %s", relinked.SupersededByID, third.ID)
	}

	searching := search.NewService(NewSearchRepository(db.Gorm))
	results, err := searching.Search(ctx, search.Input{Text: "beta"})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("deleted revision remains indexed: %+v", results)
	}

	deleted, err = repo.DeleteRevisions(ctx, []core.AttachmentID{first.ID, third.ID}, nil)
	if err != nil {
		t.Fatalf("DeleteRevisions(chain) error = %v", err)
	}
	if len(deleted) != 2 {
		t.Fatalf("deleted chain = %+v", deleted)
	}
	remaining, err := repo.List(ctx, attachment.ListInput{ProjectID: registered.ID, IncludeSuperseded: true})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("remaining revisions = %+v", remaining)
	}

	if _, err := repo.DeleteRevisions(ctx, []core.AttachmentID{first.ID}, nil); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("DeleteRevisions(missing) error = %v, want ErrNotFound", err)
	}
}
