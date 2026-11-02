package attachment

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/albetnov/dyad/internal/core"
)

func TestReadCachesCurrentDeltaRevision(t *testing.T) {
	dir := t.TempDir()
	service := newTextService(t, dir, &fakeRepository{})

	base := strings.Repeat("stable line for the cache test\n", 40)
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
		t.Fatalf("revision storage = %q, want delta", second.StorageKind)
	}

	cachePath := second.Path + finalSuffix
	if _, err := os.Stat(cachePath); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("cache exists before the first read: %v", err)
	}

	read, err := service.Read(context.Background(), ReadInput{ID: second.ID})
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if string(read.Data) != updated {
		t.Fatalf("Read() = %q, want %q", read.Data, updated)
	}
	cached, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("read final cache: %v", err)
	}
	if string(cached) != updated {
		t.Fatalf("final cache = %q, want %q", cached, updated)
	}

	// Serve the second read from the cache alone. Removing both the delta and
	// its base makes a chain reconstruction impossible.
	if err := os.Remove(second.Path); err != nil {
		t.Fatalf("remove delta: %v", err)
	}
	if err := os.Remove(first.Path); err != nil {
		t.Fatalf("remove base: %v", err)
	}
	read, err = service.Read(context.Background(), ReadInput{ID: second.ID})
	if err != nil {
		t.Fatalf("Read() from cache error = %v", err)
	}
	if string(read.Data) != updated {
		t.Fatalf("Read() from cache = %q, want %q", read.Data, updated)
	}
}

func TestReadRebuildsInvalidFinalCache(t *testing.T) {
	dir := t.TempDir()
	service := newTextService(t, dir, &fakeRepository{})

	base := strings.Repeat("stable line for the cache test\n", 40)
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
	if _, err := service.Read(context.Background(), ReadInput{ID: second.ID}); err != nil {
		t.Fatalf("Read() error = %v", err)
	}

	cachePath := second.Path + finalSuffix
	if err := os.WriteFile(cachePath, []byte("short"), 0o600); err != nil {
		t.Fatalf("truncate final cache: %v", err)
	}
	read, err := service.Read(context.Background(), ReadInput{ID: second.ID})
	if err != nil {
		t.Fatalf("Read() with short cache error = %v", err)
	}
	if string(read.Data) != updated {
		t.Fatalf("Read() with short cache = %q, want %q", read.Data, updated)
	}
	cached, err := os.ReadFile(cachePath)
	if err != nil {
		t.Fatalf("read rebuilt final cache: %v", err)
	}
	if string(cached) != updated {
		t.Fatalf("rebuilt final cache = %q, want %q", cached, updated)
	}
}

func TestUpdateKeepsAtMostOneFinalCache(t *testing.T) {
	dir := t.TempDir()
	service := newTextService(t, dir, &fakeRepository{})

	base := strings.Repeat("stable line for the cache test\n", 40)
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
		SourcePath: writeTestFile(t, dir, "spec-v2.md", strings.Replace(base, "stable line", "second line", 1)),
	})
	if err != nil {
		t.Fatalf("Update(second) error = %v", err)
	}
	if _, err := service.Read(context.Background(), ReadInput{ID: second.ID}); err != nil {
		t.Fatalf("Read(second) error = %v", err)
	}
	if _, err := os.Stat(second.Path + finalSuffix); err != nil {
		t.Fatalf("second final cache: %v", err)
	}
	// Simulate a stale cache left on an older revision of the same chain.
	service.writeFinal(first.Path, []byte(base))

	third, err := service.Update(context.Background(), UpdateInput{
		ID:         second.ID,
		SourcePath: writeTestFile(t, dir, "spec-v3.md", strings.Replace(base, "stable line", "third line", 1)),
	})
	if err != nil {
		t.Fatalf("Update(third) error = %v", err)
	}
	if _, err := os.Stat(second.Path + finalSuffix); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("previous final cache still exists: %v", err)
	}
	if _, err := os.Stat(first.Path + finalSuffix); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("stale base final cache still exists: %v", err)
	}
	if _, err := os.Stat(third.Path + finalSuffix); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("update wrote the new final cache before a read: %v", err)
	}

	// A superseded revision reconstructs on demand and must not leave a cache
	// behind, so a long chain cannot accumulate full copies.
	if _, err := service.Read(context.Background(), ReadInput{ID: second.ID}); err != nil {
		t.Fatalf("Read(superseded) error = %v", err)
	}
	if _, err := os.Stat(second.Path + finalSuffix); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("superseded read wrote a final cache: %v", err)
	}
}

func TestSupersedeDropsOlderFinalCache(t *testing.T) {
	dir := t.TempDir()
	service := newTextService(t, dir, &fakeRepository{})

	base := strings.Repeat("stable line for the cache test\n", 40)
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
		SourcePath: writeTestFile(t, dir, "spec-v2.md", strings.Replace(base, "stable line", "second line", 1)),
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if _, err := service.Read(context.Background(), ReadInput{ID: second.ID}); err != nil {
		t.Fatalf("Read(second) error = %v", err)
	}
	if _, err := os.Stat(second.Path + finalSuffix); err != nil {
		t.Fatalf("second final cache: %v", err)
	}
	service.writeFinal(first.Path, []byte(base))

	replacement, err := service.Add(context.Background(), AddInput{
		ProjectID:  1,
		TaskID:     ptrTaskID(7),
		SourcePath: writeTestFile(t, dir, "replacement.md", base),
	})
	if err != nil {
		t.Fatalf("Add(replacement) error = %v", err)
	}
	if _, err := service.Supersede(context.Background(), second.ID, replacement.ID); err != nil {
		t.Fatalf("Supersede() error = %v", err)
	}
	if _, err := os.Stat(second.Path + finalSuffix); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("superseded final cache still exists: %v", err)
	}
	if _, err := os.Stat(first.Path + finalSuffix); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("older chain final cache still exists: %v", err)
	}
}

func TestFinalPathMaterializesCurrentDelta(t *testing.T) {
	dir := t.TempDir()
	service := newTextService(t, dir, &fakeRepository{})

	base := strings.Repeat("stable line for the cache test\n", 40)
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

	path, err := service.FinalPath(context.Background(), second.ID)
	if err != nil {
		t.Fatalf("FinalPath() error = %v", err)
	}
	if want := second.Path + finalSuffix; path != want {
		t.Fatalf("FinalPath() = %q, want %q", path, want)
	}
	cached, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read final path: %v", err)
	}
	if string(cached) != updated {
		t.Fatalf("final path content = %q, want %q", cached, updated)
	}

	fullPath, err := service.FinalPath(context.Background(), first.ID)
	if err != nil {
		t.Fatalf("FinalPath(full) error = %v", err)
	}
	if fullPath != first.Path {
		t.Fatalf("FinalPath(full) = %q, want %q", fullPath, first.Path)
	}
}

func TestFinalPathRejectsSupersededDelta(t *testing.T) {
	dir := t.TempDir()
	service := newTextService(t, dir, &fakeRepository{})

	base := strings.Repeat("stable line for the cache test\n", 40)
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
		SourcePath: writeTestFile(t, dir, "spec-v2.md", strings.Replace(base, "stable line", "second line", 1)),
	})
	if err != nil {
		t.Fatalf("Update(second) error = %v", err)
	}
	if _, err := service.Update(context.Background(), UpdateInput{
		ID:         second.ID,
		SourcePath: writeTestFile(t, dir, "spec-v3.md", strings.Replace(base, "stable line", "third line", 1)),
	}); err != nil {
		t.Fatalf("Update(third) error = %v", err)
	}

	if _, err := service.FinalPath(context.Background(), second.ID); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("FinalPath(superseded) error = %v, want ErrConflict", err)
	}
}

func TestReadPrunesOtherChainFinalCaches(t *testing.T) {
	dir := t.TempDir()
	service := newTextService(t, dir, &fakeRepository{})

	base := strings.Repeat("stable line for the cache test\n", 40)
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
		SourcePath: writeTestFile(t, dir, "spec-v2.md", strings.Replace(base, "stable line", "second line", 1)),
	})
	if err != nil {
		t.Fatalf("Update(second) error = %v", err)
	}
	third, err := service.Update(context.Background(), UpdateInput{
		ID:         second.ID,
		SourcePath: writeTestFile(t, dir, "spec-v3.md", strings.Replace(base, "stable line", "third line", 1)),
	})
	if err != nil {
		t.Fatalf("Update(third) error = %v", err)
	}

	// A stale final on either superseded revision must not survive the next
	// materialization of the current revision.
	service.writeFinal(first.Path, []byte(base))
	service.writeFinal(second.Path, []byte(base))

	updated, err := os.ReadFile(filepath.Join(dir, "spec-v3.md"))
	if err != nil {
		t.Fatalf("read third source: %v", err)
	}
	read, err := service.Read(context.Background(), ReadInput{ID: third.ID})
	if err != nil {
		t.Fatalf("Read(third) error = %v", err)
	}
	if string(read.Data) != string(updated) {
		t.Fatalf("Read(third) = %q, want %q", read.Data, updated)
	}
	if _, err := os.Stat(first.Path + finalSuffix); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("first final cache still exists: %v", err)
	}
	if _, err := os.Stat(second.Path + finalSuffix); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("second final cache still exists: %v", err)
	}
	if _, err := os.Stat(third.Path + finalSuffix); err != nil {
		t.Fatalf("third final cache: %v", err)
	}
}
