package attachment

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/core"
)

func TestExportRevisionMaterializesWithoutTouchingFinalCache(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)
	base := strings.Repeat("stable line for export\n", 40)
	first, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: writeTestFile(t, dir, "source.md", base),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(base, "stable line", "revised line", 1)
	second, err := service.Update(context.Background(), UpdateInput{
		ID:         first.ID,
		SourcePath: writeTestFile(t, dir, "source-next.md", want),
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.StorageKind != StorageDelta {
		t.Fatalf("revision storage = %q, want delta", second.StorageKind)
	}

	cachePath := second.Path + finalSuffix
	poisoned := bytes.Repeat([]byte{'x'}, len(want))
	if err := os.WriteFile(cachePath, poisoned, 0o600); err != nil {
		t.Fatal(err)
	}
	var exported bytes.Buffer
	metadata, digest, err := service.ExportRevision(context.Background(), second.ID, &exported)
	if err != nil {
		t.Fatalf("export revision: %v", err)
	}
	if exported.String() != want {
		t.Fatalf("exported bytes = %q, want %q", exported.String(), want)
	}
	if metadata.ID != second.ID || metadata.Size != int64(len(want)) {
		t.Fatalf("export metadata = %+v", metadata)
	}
	sum := sha256.Sum256([]byte(want))
	if digest != hex.EncodeToString(sum[:]) {
		t.Fatalf("digest = %s, want %x", digest, sum)
	}
	actualCache, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actualCache, poisoned) {
		t.Fatal("read-only export changed the existing derived cache")
	}
}

func TestExportRevisionStreamsLargeFullFiles(t *testing.T) {
	dir := t.TempDir()
	service := newTextService(t, dir, &fakeRepository{})
	payload := bytes.Repeat([]byte{0, 1, 0xff, 'x'}, MaxReadLimit/2)
	source := filepath.Join(dir, "large.bin")
	if err := os.WriteFile(source, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	created, err := service.Add(context.Background(), AddInput{ProjectID: 1, SourcePath: source})
	if err != nil {
		t.Fatal(err)
	}
	var exported bytes.Buffer
	_, digest, err := service.ExportRevision(context.Background(), created.ID, &exported)
	if err != nil {
		t.Fatalf("export large revision: %v", err)
	}
	if !bytes.Equal(exported.Bytes(), payload) {
		t.Fatalf("exported size = %d, want %d", exported.Len(), len(payload))
	}
	sum := sha256.Sum256(payload)
	if digest != hex.EncodeToString(sum[:]) {
		t.Fatalf("digest = %s, want %x", digest, sum)
	}
}

func TestDownloadMaterializesCurrentAndHistoricalRevisions(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)

	base := strings.Repeat("stable line for the delta codec\n", 40)
	first, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: writeTestFile(t, dir, "spec.md", base),
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	updated := strings.Replace(base, "stable line", "revised line", 1)
	second, err := service.Update(context.Background(), UpdateInput{
		ID:         first.ID,
		SourcePath: writeTestFile(t, dir, "spec-v2.md", updated),
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if second.StorageKind != StorageDelta {
		t.Fatalf("revision storage = %+v, want a delta", second)
	}

	downloads := filepath.Join(dir, "downloads")
	current, err := service.Download(context.Background(), second.ID, downloads)
	if err != nil {
		t.Fatalf("Download(current) error = %v", err)
	}
	if want := filepath.Join(downloads, "ATT-2-spec.md"); current.Path != want {
		t.Fatalf("download path = %q, want %q", current.Path, want)
	}
	if got := readDownloaded(t, current.Path); got != updated {
		t.Fatalf("downloaded current = %d bytes, want %d", len(got), len(updated))
	}
	if current.Attachment.Filename != "spec.md" || current.Attachment.MediaType != "text/markdown" {
		t.Fatalf("download metadata = %+v", current.Attachment)
	}
	cached, err := os.ReadFile(second.Path + finalSuffix)
	if err != nil {
		t.Fatalf("read final cache after download: %v", err)
	}
	if string(cached) != updated {
		t.Fatalf("final cache after download = %q, want %q", cached, updated)
	}

	previous, err := service.Download(context.Background(), first.ID, downloads)
	if err != nil {
		t.Fatalf("Download(historical) error = %v", err)
	}
	if got := readDownloaded(t, previous.Path); got != base {
		t.Fatalf("downloaded historical = %d bytes, want %d", len(got), len(base))
	}
}

func TestDownloadMaterializesBinaryInPages(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)

	// Larger than one read page, so the download loop must advance.
	payload := bytes.Repeat([]byte{0x89, 'P', 'N', 'G', 0x00, 0xff}, MaxReadLimit/(6*1024)+2)
	if err := os.WriteFile(filepath.Join(dir, "mock.png"), payload, 0o600); err != nil {
		t.Fatalf("write binary: %v", err)
	}
	created, err := service.Add(context.Background(), AddInput{ProjectID: 1, TaskID: ptrTaskID(7), SourcePath: filepath.Join(dir, "mock.png")})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	download, err := service.Download(context.Background(), created.ID, filepath.Join(dir, "nested", "downloads"))
	if err != nil {
		t.Fatalf("Download() error = %v", err)
	}
	if got := readDownloaded(t, download.Path); got != string(payload) {
		t.Fatalf("downloaded binary = %d bytes, want %d", len(got), len(payload))
	}
}

func TestDownloadRejectsInvalidInput(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)
	created, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: writeTestFile(t, dir, "spec.md", "hello\n"),
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	if _, err := service.Download(context.Background(), 0, dir); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Download(no id) error = %v, want ErrInvalidInput", err)
	}
	if _, err := service.Download(context.Background(), created.ID, "  "); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Download(no dir) error = %v, want ErrInvalidInput", err)
	}
	if _, err := service.Download(context.Background(), core.AttachmentID(99), dir); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Download(missing) error = %v, want ErrNotFound", err)
	}
}

func readDownloaded(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read download %s: %v", path, err)
	}
	return string(data)
}
