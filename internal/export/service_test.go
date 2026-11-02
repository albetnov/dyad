package export

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
)

type fakeExportRepository struct {
	dataset Dataset
}

func (f fakeExportRepository) Load(context.Context, core.ProjectID) (Dataset, error) {
	return f.dataset, nil
}

func (f fakeExportRepository) Inventory(context.Context, core.ProjectID) (Inventory, error) {
	return Inventory{}, nil
}

func (f fakeExportRepository) Apply(context.Context, Plan) error {
	return nil
}

type fakeAttachmentReader struct {
	content []byte
	gotID   core.AttachmentID
	calls   int
}

func (f *fakeAttachmentReader) Read(_ context.Context, input attachment.ReadInput) (attachment.Content, error) {
	f.gotID = input.ID
	f.calls++
	return attachment.Content{
		Attachment: attachment.Attachment{ID: input.ID},
		Data:       f.content,
		Size:       int64(len(f.content)),
	}, nil
}

func TestExportMaterializesDeltaAttachments(t *testing.T) {
	dir := t.TempDir()
	fullPath := filepath.Join(dir, "spec-1.md")
	if err := os.WriteFile(fullPath, []byte("full copy"), 0o600); err != nil {
		t.Fatalf("write full revision: %v", err)
	}
	patchPath := filepath.Join(dir, "spec-2.md.delta")
	if err := os.WriteFile(patchPath, []byte("not the content"), 0o600); err != nil {
		t.Fatalf("write delta revision: %v", err)
	}

	created := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	dataset := Dataset{
		Project: project.Project{ID: 1, Name: "Alpha", RootPath: "/tmp/alpha"},
		Attachments: []attachment.Attachment{
			{
				ID:             1,
				ProjectID:      1,
				Filename:       "spec.md",
				Path:           fullPath,
				MediaType:      "text/markdown",
				Size:           int64(len("full copy")),
				CreatedAt:      created,
				SupersededByID: new(core.AttachmentID(2)),
				StorageKind:    attachment.StorageFull,
			},
			{
				ID:          2,
				ProjectID:   1,
				Filename:    "spec.md",
				Path:        patchPath,
				MediaType:   "text/markdown",
				Size:        int64(len("delta content")),
				CreatedAt:   created,
				StorageKind: attachment.StorageDelta,
				DeltaBaseID: new(core.AttachmentID(1)),
			},
		},
	}

	reader := &fakeAttachmentReader{content: []byte("delta content")}
	service := NewService(fakeExportRepository{dataset: dataset}, reader, core.SystemClock{}, filepath.Join(dir, "store"))

	var out bytes.Buffer
	if _, err := service.Export(context.Background(), ExportInput{ProjectID: 1, Writer: &out}); err != nil {
		t.Fatalf("Export() error = %v", err)
	}
	if reader.calls != 1 || reader.gotID != 2 {
		t.Fatalf("reader calls = %d, id = %v", reader.calls, reader.gotID)
	}

	archive, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatalf("open archive: %v", err)
	}
	files := make(map[string][]byte, len(archive.File))
	for _, file := range archive.File {
		source, err := file.Open()
		if err != nil {
			t.Fatalf("open archive entry %s: %v", file.Name, err)
		}
		data, err := io.ReadAll(source)
		if err != nil {
			t.Fatalf("read archive entry %s: %v", file.Name, err)
		}
		if err := source.Close(); err != nil {
			t.Fatalf("close archive entry %s: %v", file.Name, err)
		}
		files[file.Name] = data
	}

	if got := string(files["attachments/ATT-1-spec.md"]); got != "full copy" {
		t.Fatalf("full payload = %q", got)
	}
	if got := string(files["attachments/ATT-2-spec.md"]); got != "delta content" {
		t.Fatalf("materialized payload = %q", got)
	}

	var snapshot Snapshot
	if err := json.Unmarshal(files[snapshotEntry], &snapshot); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if len(snapshot.Attachments) != 2 {
		t.Fatalf("snapshot attachments = %+v", snapshot.Attachments)
	}
	if snapshot.Attachments[0].SupersededBy != "ATT-2" {
		t.Fatalf("snapshot successor = %q", snapshot.Attachments[0].SupersededBy)
	}
	if snapshot.Attachments[1].SupersededBy != "" {
		t.Fatalf("current revision successor = %q", snapshot.Attachments[1].SupersededBy)
	}
}
