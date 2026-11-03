package export

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/task"
)

func rawDataset(t *testing.T) (Dataset, *fakeAttachmentReader) {
	t.Helper()
	dir := t.TempDir()
	fullPath := filepath.Join(dir, "spec-full.md")
	if err := os.WriteFile(fullPath, []byte("full copy"), 0o600); err != nil {
		t.Fatalf("write full attachment: %v", err)
	}
	deltaPath := filepath.Join(dir, "spec-delta.md.delta")
	if err := os.WriteFile(deltaPath, []byte("not the content"), 0o600); err != nil {
		t.Fatalf("write delta attachment: %v", err)
	}

	created := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	dataset := Dataset{
		Project: project.Project{ID: 1, Name: "Alpha", Description: "cover"},
		Releases: []release.Release{{
			ID: 1, ProjectID: 1, Number: 1, Name: "Launch", VersionTag: "v1.0.0",
			Status: release.StatusPlanned, CreatedAt: created, UpdatedAt: created,
		}},
		Decisions: []decision.Decision{{
			ID: 1, ProjectID: 1, Number: 1, Title: "Use SQLite", Decision: "SQLite",
			Status: decision.StatusProposed, CreatedAt: created, UpdatedAt: created,
		}},
		Tasks: []task.Task{{
			ID: 1, ProjectID: 1, Number: 1, Title: "First task",
			Status: task.StatusUnassigned, CreatedAt: created, UpdatedAt: created,
		}},
		Questions: []question.Question{{
			ID: 1, ProjectID: 1, Number: 1, Question: "Which store?",
			Priority: question.PriorityMedium, Status: question.StatusOpen,
			CreatedAt: created, UpdatedAt: created,
		}},
		Attachments: []attachment.Attachment{
			{
				ID: 1, ProjectID: 1, Filename: "spec.md", Path: fullPath,
				MediaType: "text/markdown", Size: int64(len("full copy")),
				CreatedAt: created, StorageKind: attachment.StorageFull,
			},
			{
				ID: 2, ProjectID: 1, Filename: "spec.md", Path: deltaPath,
				MediaType: "text/markdown", Size: int64(len("delta content")),
				CreatedAt: created, StorageKind: attachment.StorageDelta,
			},
		},
	}
	reader := &fakeAttachmentReader{content: []byte("delta content")}
	return dataset, reader
}

func TestExportRawWritesRecordFilesAndAttachments(t *testing.T) {
	dataset, reader := rawDataset(t)
	root := filepath.Join(t.TempDir(), "ledger")
	service := NewService(fakeExportRepository{dataset: dataset}, reader, core.SystemClock{}, t.TempDir())

	result, err := service.Export(context.Background(), ExportInput{ProjectID: 1, Path: root, Raw: true})
	if err != nil {
		t.Fatalf("Export() error = %v", err)
	}
	if result.Path != root || result.Project.Name != "Alpha" || result.Counts.Tasks != 1 {
		t.Fatalf("result = %+v", result)
	}

	manifestBytes := readRawFile(t, filepath.Join(root, rawManifestEntry))
	if strings.Contains(string(manifestBytes), "exported_at") {
		t.Fatalf("manifest contains exported_at: %s", manifestBytes)
	}
	var manifest RawManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if manifest.Format != RawFormat || manifest.Version != RawVersion || manifest.Project.Name != "Alpha" {
		t.Fatalf("manifest = %+v", manifest)
	}

	var releaseSnapshot ReleaseSnapshot
	decodeRawFile(t, filepath.Join(root, "releases", "REL-1.json"), &releaseSnapshot)
	if releaseSnapshot.ID != "REL-1" || releaseSnapshot.Name != "Launch" {
		t.Fatalf("release = %+v", releaseSnapshot)
	}
	var decisionSnapshot DecisionSnapshot
	decodeRawFile(t, filepath.Join(root, "decisions", "DEC-1.json"), &decisionSnapshot)
	if decisionSnapshot.ID != "DEC-1" || decisionSnapshot.Title != "Use SQLite" {
		t.Fatalf("decision = %+v", decisionSnapshot)
	}
	var taskSnapshot TaskSnapshot
	decodeRawFile(t, filepath.Join(root, "tasks", "TSK-1.json"), &taskSnapshot)
	if taskSnapshot.ID != "TSK-1" || taskSnapshot.Title != "First task" {
		t.Fatalf("task = %+v", taskSnapshot)
	}
	var questionSnapshot QuestionSnapshot
	decodeRawFile(t, filepath.Join(root, "questions", "Q-1.json"), &questionSnapshot)
	if questionSnapshot.ID != "Q-1" || questionSnapshot.Question != "Which store?" {
		t.Fatalf("question = %+v", questionSnapshot)
	}

	var first AttachmentSnapshot
	decodeRawFile(t, filepath.Join(root, "attachments", "ATT-1.json"), &first)
	if first.File != "attachments/ATT-1-spec.md" {
		t.Fatalf("first attachment file = %q", first.File)
	}
	var second AttachmentSnapshot
	decodeRawFile(t, filepath.Join(root, "attachments", "ATT-2.json"), &second)
	if second.File != "attachments/ATT-2-spec.md" {
		t.Fatalf("second attachment file = %q", second.File)
	}
	if got := string(readRawFile(t, filepath.Join(root, filepath.FromSlash(first.File)))); got != "full copy" {
		t.Fatalf("full payload = %q", got)
	}
	if got := string(readRawFile(t, filepath.Join(root, filepath.FromSlash(second.File)))); got != "delta content" {
		t.Fatalf("delta payload = %q", got)
	}
	if reader.calls != 1 {
		t.Fatalf("reader calls = %d", reader.calls)
	}
}

func TestExportRawSkipsUnchangedFiles(t *testing.T) {
	dataset, reader := rawDataset(t)
	root := filepath.Join(t.TempDir(), "ledger")
	repo := &fakeExportRepository{dataset: dataset}
	service := NewService(repo, reader, core.SystemClock{}, t.TempDir())
	input := ExportInput{ProjectID: 1, Path: root, Raw: true}

	if _, err := service.Export(context.Background(), input); err != nil {
		t.Fatalf("first Export() error = %v", err)
	}

	manifestPath := filepath.Join(root, rawManifestEntry)
	taskPath := filepath.Join(root, "tasks", "TSK-1.json")
	decisionPath := filepath.Join(root, "decisions", "DEC-1.json")
	payloadPath := filepath.Join(root, "attachments", "ATT-2-spec.md")
	stamp := time.Unix(1_000_000_000, 0)
	for _, path := range []string{manifestPath, taskPath, decisionPath, payloadPath} {
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatalf("chtimes %s: %v", path, err)
		}
	}

	if _, err := service.Export(context.Background(), input); err != nil {
		t.Fatalf("second Export() error = %v", err)
	}
	for _, path := range []string{manifestPath, taskPath, decisionPath, payloadPath} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat %s: %v", path, err)
		}
		if info.ModTime().Unix() != stamp.Unix() {
			t.Fatalf("%s was rewritten at %v", path, info.ModTime())
		}
	}
	if reader.calls != 1 {
		t.Fatalf("reader calls after unchanged export = %d", reader.calls)
	}

	repo.dataset.Tasks[0].Title = "Renamed task"
	if err := os.Remove(payloadPath); err != nil {
		t.Fatalf("remove payload: %v", err)
	}
	if _, err := service.Export(context.Background(), input); err != nil {
		t.Fatalf("third Export() error = %v", err)
	}
	if !strings.Contains(string(readRawFile(t, taskPath)), "Renamed task") {
		t.Fatalf("task file was not rewritten: %s", readRawFile(t, taskPath))
	}
	if got := string(readRawFile(t, payloadPath)); got != "delta content" {
		t.Fatalf("recreated payload = %q", got)
	}
	if reader.calls != 2 {
		t.Fatalf("reader calls after payload removal = %d", reader.calls)
	}
}

func TestExportRawPrunesDeletedRecords(t *testing.T) {
	dataset, reader := rawDataset(t)
	second := dataset.Tasks[0]
	second.ID = 2
	second.Number = 2
	second.Title = "Second task"
	dataset.Tasks = append(dataset.Tasks, second)

	root := filepath.Join(t.TempDir(), "ledger")
	repo := &fakeExportRepository{dataset: dataset}
	service := NewService(repo, reader, core.SystemClock{}, t.TempDir())
	input := ExportInput{ProjectID: 1, Path: root, Raw: true}

	if _, err := service.Export(context.Background(), input); err != nil {
		t.Fatalf("first Export() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "tasks", "TSK-2.json")); err != nil {
		t.Fatalf("second task file missing: %v", err)
	}

	repo.dataset.Tasks = repo.dataset.Tasks[:1]
	if _, err := service.Export(context.Background(), input); err != nil {
		t.Fatalf("second Export() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "tasks", "TSK-2.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("TSK-2.json still exists: %v", err)
	}
}

func TestExportRawRefusesForeignDirectory(t *testing.T) {
	dataset, reader := rawDataset(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("keep"), 0o600); err != nil {
		t.Fatalf("write notes: %v", err)
	}
	service := NewService(fakeExportRepository{dataset: dataset}, reader, core.SystemClock{}, t.TempDir())

	_, err := service.Export(context.Background(), ExportInput{ProjectID: 1, Path: root, Raw: true})
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("Export() error = %v, want conflict", err)
	}
	if _, err := os.Stat(filepath.Join(root, "notes.txt")); err != nil {
		t.Fatalf("notes.txt was removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, rawManifestEntry)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("manifest was created: %v", err)
	}
}

func TestExportRawRejectsJSON(t *testing.T) {
	dataset, reader := rawDataset(t)
	service := NewService(fakeExportRepository{dataset: dataset}, reader, core.SystemClock{}, t.TempDir())

	_, err := service.Export(context.Background(), ExportInput{
		ProjectID: 1,
		Path:      t.TempDir(),
		Raw:       true,
		JSON:      true,
	})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Export() error = %v, want invalid input", err)
	}
}

func TestExportRawRequiresPath(t *testing.T) {
	dataset, reader := rawDataset(t)
	service := NewService(fakeExportRepository{dataset: dataset}, reader, core.SystemClock{}, t.TempDir())

	_, err := service.Export(context.Background(), ExportInput{ProjectID: 1, Raw: true})
	if !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Export() error = %v, want invalid input", err)
	}
}

func readRawFile(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return content
}

func decodeRawFile(t *testing.T, path string, value any) {
	t.Helper()
	if err := json.Unmarshal(readRawFile(t, path), value); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
}
