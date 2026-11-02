package attachment

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/albetnov/dyad/internal/core"
)

// finalSuffix marks a revision's derived, materialized content. Revisions are
// immutable, so the stored payload path is a stable cache key. The cache lives
// next to the payload it resolves and is removed with it.
const finalSuffix = ".final"

// readFinal returns the cached materialization of a delta revision. It reports
// false for a full revision, a missing cache, or a cache whose length disagrees
// with the recorded size. An invalid cache file is removed so the next read can
// replace it.
func (s *Service) readFinal(item Attachment) ([]byte, bool) {
	if !item.IsDelta() || item.Size < 0 || item.Size > MaxReadLimit {
		return nil, false
	}
	rel, err := relativePath(s.dir, item.Path+finalSuffix)
	if err != nil {
		return nil, false
	}

	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return nil, false
	}
	defer root.Close()

	info, err := root.Stat(rel)
	if err != nil {
		return nil, false
	}
	if !info.Mode().IsRegular() || info.Size() != item.Size || info.Size() > MaxReadLimit {
		_ = root.Remove(rel)
		return nil, false
	}

	data, err := root.ReadFile(rel)
	if err != nil || int64(len(data)) != item.Size {
		_ = root.Remove(rel)
		return nil, false
	}
	return data, true
}

// cacheFinal writes the resolved content of a current delta revision next to
// its stored payload and removes every other final cache in the chain. The
// cache is derived data: a failed write is ignored and the next read retries.
func (s *Service) cacheFinal(ctx context.Context, item Attachment, content []byte) {
	if !item.IsDelta() || item.Superseded() || int64(len(content)) != item.Size {
		return
	}
	if !s.writeFinal(item.Path, content) {
		return
	}

	// A concurrent update may have superseded the revision while it was being
	// materialized. Re-read the row before keeping the cache, so a stale read
	// cannot leave a second final behind.
	latest, err := s.repo.Get(ctx, item.ID)
	if err != nil || latest.SupersededByID != nil {
		s.dropFinal(item.Path)
		return
	}
	s.pruneFinalCaches(ctx, item, item.ID)
}

// pruneFinalCaches removes derived caches for every revision in item's
// supersession chain except keep. Cleanup is best-effort because the cache is
// regenerable.
func (s *Service) pruneFinalCaches(ctx context.Context, item Attachment, keep core.AttachmentID) {
	items, err := s.repo.List(ctx, ListInput{ProjectID: item.ProjectID, IncludeSuperseded: true})
	if err != nil {
		return
	}
	members := make(map[core.AttachmentID]bool)
	for _, id := range chainIDs(items, item.ID) {
		members[id] = true
	}
	for _, other := range items {
		if other.ProjectID != item.ProjectID || other.ID == keep || !members[other.ID] {
			continue
		}
		s.dropFinal(other.Path)
	}
}

// FinalPath returns a path whose file holds the revision's complete bytes. A
// full copy returns its stored payload. A current delta is materialized and its
// final cache is written when needed. A superseded delta has no final cache and
// returns ErrConflict.
func (s *Service) FinalPath(ctx context.Context, id core.AttachmentID) (string, error) {
	if !id.Valid() {
		return "", fmt.Errorf("%w: attachment id is required", core.ErrInvalidInput)
	}
	if strings.TrimSpace(s.dir) == "" {
		return "", fmt.Errorf("attachment directory is not configured")
	}
	item, err := s.Get(ctx, id)
	if err != nil {
		return "", err
	}
	if !item.IsDelta() {
		return item.Path, nil
	}
	if item.Superseded() {
		return "", fmt.Errorf("%w: attachment %s is superseded and has no final cache", core.ErrConflict, item.ID)
	}

	content, err := s.materializeChain(ctx, item)
	if err != nil {
		return "", err
	}
	if int64(len(content)) != item.Size {
		return "", fmt.Errorf("attachment %s: read %d bytes, recorded %d", item.ID, len(content), item.Size)
	}
	s.cacheFinal(ctx, item, content)

	rel, err := relativePath(s.dir, item.Path+finalSuffix)
	if err != nil {
		return "", fmt.Errorf("attachment %s: %w", item.ID, err)
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return "", fmt.Errorf("open attachment store: %w", err)
	}
	defer root.Close()
	info, err := root.Stat(rel)
	if err != nil || !info.Mode().IsRegular() || info.Size() != item.Size {
		return "", fmt.Errorf("attachment %s: final content is unavailable", item.ID)
	}
	return item.Path + finalSuffix, nil
}

// writeFinal atomically stores content as the final cache for a stored payload.
// It reports whether it wrote, so a cache hit skips the cleanup queries.
func (s *Service) writeFinal(stored string, content []byte) bool {
	rel, err := relativePath(s.dir, stored+finalSuffix)
	if err != nil {
		return false
	}

	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return false
	}
	defer root.Close()

	if info, err := root.Stat(rel); err == nil && info.Mode().IsRegular() && info.Size() == int64(len(content)) {
		return false
	}

	temp := rel + ".tmp-" + randomName()
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false
	}
	_, writeErr := file.Write(content)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		_ = root.Remove(temp)
		return false
	}
	if err := root.Rename(temp, rel); err != nil {
		_ = root.Remove(temp)
		return false
	}
	return true
}

// dropFinal removes the derived cache for a stored payload, if present.
func (s *Service) dropFinal(stored string) {
	rel, err := relativePath(s.dir, stored+finalSuffix)
	if err != nil {
		return
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return
	}
	defer root.Close()
	_ = root.Remove(rel)
}
