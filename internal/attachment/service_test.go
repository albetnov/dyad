package attachment

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

type fakeRepository struct {
	created     Attachment
	indexedText string
	createErr   error
	items       []Attachment
}

func (f *fakeRepository) Create(_ context.Context, a Attachment, indexedText string) (Attachment, error) {
	if f.createErr != nil {
		return Attachment{}, f.createErr
	}
	a.ID = core.AttachmentID(1)
	f.created = a
	f.indexedText = indexedText
	return a, nil
}

func (f *fakeRepository) Get(_ context.Context, id core.AttachmentID) (Attachment, error) {
	for _, item := range f.items {
		if item.ID == id {
			return item, nil
		}
	}
	return Attachment{}, core.ErrNotFound
}

func (f *fakeRepository) List(_ context.Context, _ core.ProjectID, _ *core.TaskID) ([]Attachment, error) {
	return f.items, nil
}

type fakeTasks struct {
	found map[core.TaskID]task.Task
}

func (f fakeTasks) Get(_ context.Context, id core.TaskID) (task.Task, error) {
	found, ok := f.found[id]
	if !ok {
		return task.Task{}, core.ErrNotFound
	}
	return found, nil
}

func TestAddCopiesTextAndIndexesContent(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "spec.md")
	if err := os.WriteFile(source, []byte("# OAuth\nRefresh tokens."), 0o600); err != nil {
		t.Fatalf("write source: %v", err)
	}

	repo := &fakeRepository{}
	tasks := fakeTasks{found: map[core.TaskID]task.Task{
		7: {ID: 7, ProjectID: 1, Title: "Auth"},
	}}
	service := NewService(repo, tasks, core.SystemClock{}, filepath.Join(dir, "attachments"))

	created, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: source,
		Caption:    "  Auth spec  ",
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	if created.ID != core.AttachmentID(1) || created.Filename != "spec.md" || created.MediaType != "text/markdown" {
		t.Fatalf("attachment = %+v", created)
	}
	if created.Caption != "Auth spec" {
		t.Fatalf("caption = %q", created.Caption)
	}
	if !strings.HasPrefix(created.Path, filepath.Join(dir, "attachments", "proj_1")) {
		t.Fatalf("path = %q", created.Path)
	}
	content, err := os.ReadFile(created.Path)
	if err != nil {
		t.Fatalf("read stored file: %v", err)
	}
	if string(content) != "# OAuth\nRefresh tokens." {
		t.Fatalf("stored content = %q", content)
	}
	if repo.indexedText != string(content) {
		t.Fatalf("indexed text = %q", repo.indexedText)
	}
	if repo.created.Size != int64(len(content)) {
		t.Fatalf("size = %d", repo.created.Size)
	}
}

func TestAddImageLeavesTextIndexEmpty(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "mock.png")
	if err := os.WriteFile(source, []byte{0x89, 'P', 'N', 'G'}, 0o600); err != nil {
		t.Fatalf("write source: %v", err)
	}

	repo := &fakeRepository{}
	service := NewService(repo, fakeTasks{found: map[core.TaskID]task.Task{
		7: {ID: 7, ProjectID: 1},
	}}, core.SystemClock{}, filepath.Join(dir, "attachments"))

	created, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: source,
		Caption:    "Dashboard mock",
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if created.MediaType != "image/png" || repo.indexedText != "" {
		t.Fatalf("attachment = %+v, indexed = %q", created, repo.indexedText)
	}
}

func TestAddRejectsInvalidInput(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "spec.md")
	if err := os.WriteFile(file, []byte("text"), 0o600); err != nil {
		t.Fatalf("write source: %v", err)
	}

	tasks := fakeTasks{found: map[core.TaskID]task.Task{
		7: {ID: 7, ProjectID: 2},
	}}

	tests := []struct {
		name    string
		input   AddInput
		wantErr error
		want    string
	}{
		{name: "missing project", input: AddInput{TaskID: ptrTaskID(7), SourcePath: file}, wantErr: core.ErrInvalidInput},
		{name: "missing path", input: AddInput{ProjectID: 1, TaskID: ptrTaskID(7)}, wantErr: core.ErrInvalidInput},
		{name: "cross project", input: AddInput{ProjectID: 1, TaskID: ptrTaskID(7), SourcePath: file}, wantErr: core.ErrConflict},
		{name: "unknown task", input: AddInput{ProjectID: 1, TaskID: ptrTaskID(8), SourcePath: file}, wantErr: core.ErrNotFound},
		{name: "directory", input: AddInput{ProjectID: 2, TaskID: ptrTaskID(7), SourcePath: dir}, wantErr: core.ErrInvalidInput},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := NewService(&fakeRepository{}, tasks, core.SystemClock{}, filepath.Join(dir, "attachments"))
			_, err := service.Add(context.Background(), tt.input)
			if err == nil {
				t.Fatal("Add() error = nil, want error")
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestAddProjectOwnedAttachment(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "cover.png")
	if err := os.WriteFile(source, []byte("png"), 0o600); err != nil {
		t.Fatalf("write source: %v", err)
	}

	service := NewService(&fakeRepository{}, nil, core.SystemClock{}, filepath.Join(dir, "attachments"))
	created, err := service.Add(context.Background(), AddInput{ProjectID: 1, SourcePath: source, Caption: "  cover  "})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if !created.OwnedByProject() {
		t.Fatalf("TaskID = %v, want project-owned", created.TaskID)
	}
	if created.Caption != "cover" {
		t.Fatalf("Caption = %q", created.Caption)
	}
}

func TestAddRemovesCopiedFileWhenRecordFails(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "spec.md")
	if err := os.WriteFile(source, []byte("text"), 0o600); err != nil {
		t.Fatalf("write source: %v", err)
	}

	attachmentsDir := filepath.Join(dir, "attachments")
	service := NewService(
		&fakeRepository{createErr: errors.New("boom")},
		fakeTasks{found: map[core.TaskID]task.Task{7: {ID: 7, ProjectID: 1}}},
		core.SystemClock{},
		attachmentsDir,
	)

	_, err := service.Add(context.Background(), AddInput{ProjectID: 1, TaskID: ptrTaskID(7), SourcePath: source})
	if err == nil {
		t.Fatal("Add() error = nil, want error")
	}

	entries, err := os.ReadDir(filepath.Join(attachmentsDir, "proj_1"))
	if err != nil {
		t.Fatalf("read attachment directory: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("orphaned files = %v", entries)
	}
}

func ptrTaskID(id core.TaskID) *core.TaskID { return &id }
