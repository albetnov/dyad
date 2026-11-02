package attachment

import (
	"bytes"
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
	nextID      core.AttachmentID
}

func (f *fakeRepository) Create(_ context.Context, a Attachment, indexedText string) (Attachment, error) {
	if f.createErr != nil {
		return Attachment{}, f.createErr
	}
	f.nextID++
	a.ID = f.nextID
	f.created = a
	f.indexedText = indexedText
	f.items = append(f.items, a)
	return a, nil
}

func (f *fakeRepository) CreateRevision(ctx context.Context, a Attachment, indexedText string, supersedes core.AttachmentID) (Attachment, error) {
	created, err := f.Create(ctx, a, indexedText)
	if err != nil {
		return Attachment{}, err
	}
	if err := f.Supersede(ctx, supersedes, created.ID); err != nil {
		return Attachment{}, err
	}
	return created, nil
}

func (f *fakeRepository) Supersede(_ context.Context, id, supersededBy core.AttachmentID) error {
	for position := range f.items {
		if f.items[position].ID != id {
			continue
		}
		if f.items[position].SupersededByID != nil {
			return core.ErrConflict
		}
		f.items[position].SupersededByID = new(supersededBy)
		return nil
	}
	return core.ErrNotFound
}

func (f *fakeRepository) DeleteRevisions(_ context.Context, ids []core.AttachmentID, relinks map[core.AttachmentID]*core.AttachmentID) ([]Attachment, error) {
	for id, successor := range relinks {
		found := false
		for position := range f.items {
			if f.items[position].ID == id {
				f.items[position].SupersededByID = cloneAttachmentID(successor)
				found = true
				break
			}
		}
		if !found {
			return nil, core.ErrNotFound
		}
	}

	deleted := make([]Attachment, 0, len(ids))
	for _, id := range ids {
		position := -1
		for index := range f.items {
			if f.items[index].ID == id {
				position = index
				break
			}
		}
		if position < 0 {
			return nil, core.ErrNotFound
		}
		deleted = append(deleted, f.items[position])
		f.items = append(f.items[:position], f.items[position+1:]...)
	}
	return deleted, nil
}

func cloneAttachmentID(id *core.AttachmentID) *core.AttachmentID {
	if id == nil {
		return nil
	}
	value := *id
	return &value
}

func (f *fakeRepository) Get(_ context.Context, id core.AttachmentID) (Attachment, error) {
	for _, item := range f.items {
		if item.ID == id {
			return item, nil
		}
	}
	return Attachment{}, core.ErrNotFound
}

func (f *fakeRepository) List(_ context.Context, input ListInput) ([]Attachment, error) {
	items := make([]Attachment, 0, len(f.items))
	for _, item := range f.items {
		if input.TaskID != nil && (item.TaskID == nil || *item.TaskID != *input.TaskID) {
			continue
		}
		if !input.IncludeSuperseded && item.SupersededByID != nil {
			continue
		}
		items = append(items, item)
	}
	return items, nil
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

func TestReadPagesTextWithoutSplittingRunes(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "spec.md")
	text := strings.Repeat("a", 9) + "é" + "tail"
	if err := os.WriteFile(source, []byte(text), 0o600); err != nil {
		t.Fatalf("write source: %v", err)
	}

	repo := &fakeRepository{}
	tasks := fakeTasks{found: map[core.TaskID]task.Task{7: {ID: 7, ProjectID: 1}}}
	service := NewService(repo, tasks, core.SystemClock{}, filepath.Join(dir, "attachments"))

	created, err := service.Add(context.Background(), AddInput{ProjectID: 1, TaskID: ptrTaskID(7), SourcePath: source})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	first, err := service.Read(context.Background(), ReadInput{ID: created.ID, Limit: 10})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if got := string(first.Data); got != strings.Repeat("a", 9) {
		t.Fatalf("first page = %q", got)
	}
	if !first.Truncated || first.NextOffset != 9 || first.Size != int64(len(text)) {
		t.Fatalf("first page = %+v", first)
	}

	second, err := service.Read(context.Background(), ReadInput{ID: created.ID, Offset: first.NextOffset, Limit: 10})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if got := string(second.Data); got != "éta" && got != "étail" {
		t.Fatalf("second page = %q", got)
	}
	if second.Truncated || second.NextOffset != int64(len(text)) {
		t.Fatalf("second page = %+v", second)
	}

	if first.Offset != 0 || string(append(first.Data, second.Data...)) != text {
		t.Fatalf("reassembled = %q", append(first.Data, second.Data...))
	}
}

func TestReadReturnsWholeBinaryFile(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "mock.png")
	payload := []byte{0x89, 'P', 'N', 'G', 0xff, 0xfe}
	if err := os.WriteFile(source, payload, 0o600); err != nil {
		t.Fatalf("write source: %v", err)
	}

	service := NewService(&fakeRepository{}, fakeTasks{found: map[core.TaskID]task.Task{7: {ID: 7, ProjectID: 1}}}, core.SystemClock{}, filepath.Join(dir, "attachments"))
	created, err := service.Add(context.Background(), AddInput{ProjectID: 1, TaskID: ptrTaskID(7), SourcePath: source})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	content, err := service.Read(context.Background(), ReadInput{ID: created.ID})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if !bytes.Equal(content.Data, payload) || content.Truncated {
		t.Fatalf("content = %+v", content)
	}
}

func TestReadRejectsPathsOutsideStore(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "attachments")
	outside := filepath.Join(dir, "outside.md")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "proj_1"), 0o700); err != nil {
		t.Fatalf("create store: %v", err)
	}
	link := filepath.Join(root, "proj_1", "escape.md")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	tests := []struct {
		name string
		path string
	}{
		{name: "traversal", path: outside},
		{name: "symlink escape", path: link},
		{name: "root itself", path: root},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeRepository{items: []Attachment{{ID: 3, ProjectID: 1, Filename: "spec.md", Path: tt.path, MediaType: "text/markdown"}}}
			service := NewService(repo, nil, core.SystemClock{}, root)

			if _, err := service.Read(context.Background(), ReadInput{ID: 3}); err == nil {
				t.Fatal("Read() error = nil, want error")
			}
		})
	}
}

func TestReadReportsMissingFileAndInvalidRange(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "attachments")
	if err := os.MkdirAll(filepath.Join(root, "proj_1"), 0o700); err != nil {
		t.Fatalf("create store: %v", err)
	}

	stored := filepath.Join(root, "proj_1", "gone.md")
	repo := &fakeRepository{items: []Attachment{{ID: 3, ProjectID: 1, Filename: "gone.md", Path: stored, MediaType: "text/markdown", Size: 4}}}
	service := NewService(repo, nil, core.SystemClock{}, root)

	if _, err := service.Read(context.Background(), ReadInput{ID: 3}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("missing file error = %v, want ErrNotFound", err)
	}

	if err := os.WriteFile(stored, []byte("text"), 0o600); err != nil {
		t.Fatalf("write stored file: %v", err)
	}
	if _, err := service.Read(context.Background(), ReadInput{ID: 3, Offset: 5}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("offset error = %v, want ErrInvalidInput", err)
	}
	if _, err := service.Read(context.Background(), ReadInput{ID: 3, Limit: MaxReadLimit + 1}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("limit error = %v, want ErrInvalidInput", err)
	}
	if _, err := service.Read(context.Background(), ReadInput{ID: 3, Offset: -1}); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("negative offset error = %v, want ErrInvalidInput", err)
	}

	empty, err := service.Read(context.Background(), ReadInput{ID: 3, Offset: 4})
	if err != nil {
		t.Fatalf("Read() at end error = %v", err)
	}
	if len(empty.Data) != 0 || empty.Truncated {
		t.Fatalf("end read = %+v", empty)
	}
}

func TestParseReference(t *testing.T) {
	tests := []struct {
		value   string
		want    core.AttachmentID
		wantErr error
	}{
		{value: "ATT-12", want: 12},
		{value: "12", want: 12},
		{value: "dyad://attachment/ATT-12", want: 12},
		{value: "  dyad://attachment/ATT-3  ", want: 3},
		{value: "", wantErr: core.ErrInvalidInput},
		{value: "dyad://task/TSK-1", wantErr: core.ErrInvalidInput},
		{value: "TSK-1", wantErr: core.ErrInvalidInput},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			got, err := ParseReference(tt.value)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("id = %v, want %v", got, tt.want)
			}
		})
	}
}

func newTextService(t *testing.T, dir string, repo *fakeRepository) *Service {
	t.Helper()
	tasks := fakeTasks{found: map[core.TaskID]task.Task{
		7: {ID: 7, ProjectID: 1},
		8: {ID: 8, ProjectID: 2},
	}}
	return NewService(repo, tasks, core.SystemClock{}, filepath.Join(dir, "attachments"))
}

func writeTestFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func TestUpdateCreatesDeltaRevision(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)

	base := strings.Builder{}
	for index := range 40 {
		base.WriteString("stable line " + string(rune('a'+index%26)) + " for the delta codec\n")
	}
	first, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: writeTestFile(t, dir, "spec.md", base.String()),
		Caption:    "first revision",
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	updated := strings.Replace(base.String(), "stable line c", "revised line c", 1)
	second, err := service.Update(context.Background(), UpdateInput{
		ID:         first.ID,
		SourcePath: writeTestFile(t, dir, "spec-v2.md", updated),
		Caption:    new("second revision"),
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	if second.ID == first.ID {
		t.Fatalf("revision reuses id %v", second.ID)
	}
	if second.StorageKind != StorageDelta || second.DeltaBaseID == nil || *second.DeltaBaseID != first.ID {
		t.Fatalf("revision storage = %+v", second)
	}
	if second.Caption != "second revision" || second.Size != int64(len(updated)) {
		t.Fatalf("revision metadata = %+v", second)
	}

	superseded, err := service.Get(context.Background(), first.ID)
	if err != nil {
		t.Fatalf("Get(previous) error = %v", err)
	}
	if superseded.SupersededByID == nil || *superseded.SupersededByID != second.ID {
		t.Fatalf("previous successor = %v", superseded.SupersededByID)
	}

	patch, err := os.Stat(second.Path)
	if err != nil {
		t.Fatalf("stat delta: %v", err)
	}
	if patch.Size() >= int64(len(updated))/2 {
		t.Fatalf("delta = %d bytes, content = %d", patch.Size(), len(updated))
	}

	current, err := service.Read(context.Background(), ReadInput{ID: second.ID})
	if err != nil {
		t.Fatalf("Read(revision) error = %v", err)
	}
	if string(current.Data) != updated || current.Size != int64(len(updated)) {
		t.Fatalf("Read(revision) = %+v", current)
	}

	previous, err := service.Read(context.Background(), ReadInput{ID: first.ID})
	if err != nil {
		t.Fatalf("Read(previous) error = %v", err)
	}
	if string(previous.Data) != base.String() {
		t.Fatalf("Read(previous) = %q", previous.Data)
	}

	currentOnly, err := service.List(context.Background(), ListInput{ProjectID: 1})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(currentOnly) != 1 || currentOnly[0].ID != second.ID {
		t.Fatalf("current revisions = %+v", currentOnly)
	}

	all, err := service.List(context.Background(), ListInput{ProjectID: 1, IncludeSuperseded: true})
	if err != nil {
		t.Fatalf("List(all) error = %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("all revisions = %+v", all)
	}
}

func TestUpdateChainsDeltasAndSnapshots(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)

	content := strings.Builder{}
	for index := range 20 {
		content.WriteString("line " + string(rune('a'+index)) + " of the specification\n")
	}
	current, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: writeTestFile(t, dir, "spec.md", content.String()),
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	want := content.String()
	for revision := 1; revision <= maxDeltaChain+1; revision++ {
		want = strings.Replace(want, "line c", "line c rev"+string(rune('0'+revision)), 1)
		current, err = service.Update(context.Background(), UpdateInput{
			ID:         current.ID,
			SourcePath: writeTestFile(t, dir, "spec-"+string(rune('0'+revision))+".md", want),
		})
		if err != nil {
			t.Fatalf("Update(%d) error = %v", revision, err)
		}
		if revision <= maxDeltaChain && current.StorageKind != StorageDelta {
			t.Fatalf("revision %d storage = %q, want delta", revision, current.StorageKind)
		}
		if revision == maxDeltaChain+1 && current.StorageKind != StorageFull {
			t.Fatalf("snapshot revision storage = %q, want full", current.StorageKind)
		}
		read, err := service.Read(context.Background(), ReadInput{ID: current.ID})
		if err != nil {
			t.Fatalf("Read(%d) error = %v", revision, err)
		}
		if string(read.Data) != want {
			t.Fatalf("Read(%d) = %q, want %q", revision, read.Data, want)
		}
	}
}

func TestUpdateFallsBackToFullCopyForBinary(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)

	first, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: writeTestFile(t, dir, "mock.png", "\x89PNG\r\n\x1a\nfirst"),
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	second, err := service.Update(context.Background(), UpdateInput{
		ID:         first.ID,
		SourcePath: writeTestFile(t, dir, "mock-v2.png", "\x89PNG\r\n\x1a\nsecond"),
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if second.StorageKind != StorageFull || second.DeltaBaseID != nil {
		t.Fatalf("binary revision storage = %+v", second)
	}

	read, err := service.Read(context.Background(), ReadInput{ID: second.ID})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if string(read.Data) != "\x89PNG\r\n\x1a\nsecond" {
		t.Fatalf("Read() = %q", read.Data)
	}
}

func TestUpdateRejectsSupersededTarget(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)

	first, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: writeTestFile(t, dir, "spec.md", "one\ntwo\n"),
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if _, err := service.Update(context.Background(), UpdateInput{
		ID:         first.ID,
		SourcePath: writeTestFile(t, dir, "spec-v2.md", "one\ntwo\nthree\n"),
	}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	_, err = service.Update(context.Background(), UpdateInput{
		ID:         first.ID,
		SourcePath: writeTestFile(t, dir, "spec-v3.md", "one\ntwo\nthree\nfour\n"),
	})
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("second Update() error = %v, want ErrConflict", err)
	}
}

func TestReadRejectsCorruptDelta(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)

	base := strings.Repeat("alpha beta gamma delta epsilon zeta\n", 40)
	first, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: writeTestFile(t, dir, "spec.md", base),
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	second, err := service.Update(context.Background(), UpdateInput{
		ID:         first.ID,
		SourcePath: writeTestFile(t, dir, "spec-v2.md", strings.Replace(base, "epsilon", "EPSILON", 1)),
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if second.StorageKind != StorageDelta {
		t.Fatalf("revision storage = %q, want delta", second.StorageKind)
	}

	if err := os.WriteFile(second.Path, []byte("corrupt"), 0o600); err != nil {
		t.Fatalf("corrupt delta: %v", err)
	}
	if _, err := service.Read(context.Background(), ReadInput{ID: second.ID}); err == nil {
		t.Fatal("Read() error = nil, want corruption error")
	}
}

func TestSupersedeLinksExistingRevisions(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)

	older, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: writeTestFile(t, dir, "spec.md", "one\n"),
	})
	if err != nil {
		t.Fatalf("Add(older) error = %v", err)
	}
	newer, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: writeTestFile(t, dir, "spec-v2.md", "two\n"),
	})
	if err != nil {
		t.Fatalf("Add(newer) error = %v", err)
	}
	otherProject, err := service.Add(context.Background(), AddInput{
		ProjectID:  2,
		TaskID:     ptrTaskID(8),
		SourcePath: writeTestFile(t, dir, "other.md", "other\n"),
	})
	if err != nil {
		t.Fatalf("Add(other project) error = %v", err)
	}

	successor, err := service.Supersede(context.Background(), older.ID, newer.ID)
	if err != nil {
		t.Fatalf("Supersede() error = %v", err)
	}
	if successor.ID != newer.ID {
		t.Fatalf("Supersede() = %+v", successor)
	}
	linked, err := service.Get(context.Background(), older.ID)
	if err != nil {
		t.Fatalf("Get(older) error = %v", err)
	}
	if linked.SupersededByID == nil || *linked.SupersededByID != newer.ID {
		t.Fatalf("older successor = %v", linked.SupersededByID)
	}

	if _, err := service.Supersede(context.Background(), older.ID, newer.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("repeat Supersede() error = %v, want ErrConflict", err)
	}
	if _, err := service.Supersede(context.Background(), older.ID, older.ID); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("self Supersede() error = %v, want ErrInvalidInput", err)
	}
	if _, err := service.Supersede(context.Background(), otherProject.ID, newer.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("cross-project Supersede() error = %v, want ErrConflict", err)
	}
}
