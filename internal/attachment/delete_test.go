package attachment

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/core"
)

func TestDeleteTextRemovesTheWholeChain(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)
	ctx := context.Background()

	base := strings.Repeat("stable line for the delta codec\n", 40)
	first, err := service.Add(ctx, AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: writeTestFile(t, dir, "spec.md", base),
	})
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	second, err := service.Update(ctx, UpdateInput{
		ID:         first.ID,
		SourcePath: writeTestFile(t, dir, "spec-v2.md", strings.Replace(base, "stable line", "revised line", 1)),
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	third, err := service.Update(ctx, UpdateInput{
		ID:         second.ID,
		SourcePath: writeTestFile(t, dir, "spec-v3.md", strings.Replace(base, "stable line", "third line", 1)),
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if second.StorageKind != StorageDelta || third.StorageKind != StorageDelta {
		t.Fatalf("chain storage = %q, %q, want deltas", second.StorageKind, third.StorageKind)
	}
	if _, err := service.Read(ctx, ReadInput{ID: third.ID}); err != nil {
		t.Fatalf("Read(third) error = %v", err)
	}
	if _, err := os.Stat(third.Path + finalSuffix); err != nil {
		t.Fatalf("current final cache: %v", err)
	}

	// Deleting any text revision removes the whole chain, because the deltas
	// depend on their base.
	result, err := service.Delete(ctx, second.ID)
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if want := []core.AttachmentID{first.ID, second.ID, third.ID}; !slices.Equal(result.Deleted, want) {
		t.Fatalf("deleted = %v, want %v", result.Deleted, want)
	}
	if result.Current != nil {
		t.Fatalf("current = %v, want nil", result.Current)
	}

	for _, item := range []Attachment{first, second, third} {
		if _, err := service.Get(ctx, item.ID); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("Get(%s) error = %v, want ErrNotFound", item.ID, err)
		}
		if _, err := os.Stat(item.Path); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("payload for %s still exists: %v", item.ID, err)
		}
		if _, err := os.Stat(item.Path + finalSuffix); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("final cache for %s still exists: %v", item.ID, err)
		}
	}
}

func TestDeleteBinaryRevisionRelinksTheChain(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)
	ctx := context.Background()

	payload := []byte{0x89, 'P', 'N', 'G', 0x01}
	first := addBinary(t, service, dir, "mock.png", payload)
	second := updateBinary(t, service, dir, first.ID, append(payload, 0x02))
	third := updateBinary(t, service, dir, second.ID, append(payload, 0x03))
	if second.StorageKind != StorageFull || third.StorageKind != StorageFull {
		t.Fatalf("binary chain storage = %q, %q, want full copies", second.StorageKind, third.StorageKind)
	}

	result, err := service.Delete(ctx, second.ID)
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if !slices.Equal(result.Deleted, []core.AttachmentID{second.ID}) {
		t.Fatalf("deleted = %v, want only the middle revision", result.Deleted)
	}
	if result.Current == nil || *result.Current != third.ID {
		t.Fatalf("current = %v, want %s", result.Current, third.ID)
	}

	got, err := service.Get(ctx, first.ID)
	if err != nil {
		t.Fatalf("Get(first) error = %v", err)
	}
	if got.SupersededByID == nil || *got.SupersededByID != third.ID {
		t.Fatalf("first successor = %v, want %s", got.SupersededByID, third.ID)
	}
	if _, err := os.Stat(second.Path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("middle payload still exists: %v", err)
	}
}

func TestDeleteCurrentBinaryPromotesThePredecessor(t *testing.T) {
	dir := t.TempDir()
	repo := &fakeRepository{}
	service := newTextService(t, dir, repo)
	ctx := context.Background()

	payload := []byte{0x89, 'P', 'N', 'G', 0x01}
	first := addBinary(t, service, dir, "mock.png", payload)
	second := updateBinary(t, service, dir, first.ID, append(payload, 0x02))

	result, err := service.Delete(ctx, second.ID)
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if result.Current == nil || *result.Current != first.ID {
		t.Fatalf("current = %v, want %s", result.Current, first.ID)
	}

	got, err := service.Get(ctx, first.ID)
	if err != nil {
		t.Fatalf("Get(first) error = %v", err)
	}
	if got.SupersededByID != nil {
		t.Fatalf("first successor = %v, want nil", got.SupersededByID)
	}

	single := addBinary(t, service, dir, "other.png", payload)
	result, err = service.Delete(ctx, single.ID)
	if err != nil {
		t.Fatalf("Delete(single) error = %v", err)
	}
	if result.Current != nil {
		t.Fatalf("single current = %v, want nil", result.Current)
	}
}

func TestDeleteRejectsUnknownAttachment(t *testing.T) {
	dir := t.TempDir()
	service := newTextService(t, dir, &fakeRepository{})

	if _, err := service.Delete(context.Background(), core.AttachmentID(99)); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("Delete(missing) error = %v, want ErrNotFound", err)
	}
	if _, err := service.Delete(context.Background(), 0); !errors.Is(err, core.ErrInvalidInput) {
		t.Fatalf("Delete(no id) error = %v, want ErrInvalidInput", err)
	}
}

func addBinary(t *testing.T, service *Service, dir, name string, payload []byte) Attachment {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	created, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: path,
	})
	if err != nil {
		t.Fatalf("Add(%s) error = %v", name, err)
	}
	return created
}

func updateBinary(t *testing.T, service *Service, dir string, id core.AttachmentID, payload []byte) Attachment {
	t.Helper()
	path := filepath.Join(dir, "revision.png")
	if err := os.WriteFile(path, payload, 0o600); err != nil {
		t.Fatalf("write revision: %v", err)
	}
	updated, err := service.Update(context.Background(), UpdateInput{ID: id, SourcePath: path})
	if err != nil {
		t.Fatalf("Update(%s) error = %v", id, err)
	}
	return updated
}
