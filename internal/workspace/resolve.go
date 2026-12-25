package workspace

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/albetnov/dyad/internal/document"
)

// ResolveTaskRef resolves a task reference — a canonical UUIDv7, a
// workspace-relative task path (.dyad/tasks/<slug>.md), or the same path
// with a leading @ as pasted from the TUI copy affordance — to the task's
// canonical UUIDv7. The UUID remains the stable identity underneath;
// paths are a convenience reference that can break on rename/archive,
// which is why resolution errors name the reference clearly.
func (s *Service) ResolveTaskRef(ctx context.Context, start, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", fmt.Errorf("task reference is empty: pass a canonical task UUIDv7 or a .dyad/tasks/<slug>.md path")
	}
	// Canonical UUID fast path: keep working exactly as before.
	if err := checkCanonicalID(ref, "task_id"); err == nil {
		return ref, nil
	}
	candidate := strings.TrimPrefix(ref, "@")
	if !strings.HasSuffix(candidate, ".md") {
		return "", fmt.Errorf("task_id %q is not a canonical UUIDv7 or a task path (.dyad/tasks/<slug>.md)", ref)
	}
	// Restrict to plain workspace-relative task paths: no traversal, no
	// absolute paths, no backslashes.
	if strings.Contains(candidate, "\\") || strings.HasPrefix(candidate, "/") || strings.Contains(candidate, "..") {
		return "", fmt.Errorf("task path %q must be workspace-relative under .dyad/tasks/", ref)
	}
	clean := path.Clean(candidate)
	if path.Dir(clean) != ".dyad/tasks" {
		return "", fmt.Errorf("task path %q must be a task file under .dyad/tasks/ (got %q)", ref, clean)
	}
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return "", err
	}
	for _, doc := range snapshot.Documents {
		if doc.Kind == document.KindTask && doc.Path == clean && doc.ID != "" {
			return doc.ID, nil
		}
	}
	return "", fmt.Errorf("no task document at %q in this workspace (path may have been renamed or archived; use the canonical UUIDv7 instead)", clean)
}

// ResolveTaskRefFromSnapshot is ResolveTaskRef against an already-read
// snapshot, for adapters that hold one.
func ResolveTaskRefFromSnapshot(snapshot Snapshot, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", fmt.Errorf("task reference is empty")
	}
	if err := checkCanonicalID(ref, "task_id"); err == nil {
		return ref, nil
	}
	candidate := strings.TrimPrefix(ref, "@")
	if !strings.HasSuffix(candidate, ".md") {
		return "", fmt.Errorf("task_id %q is not a canonical UUIDv7 or a task path (.dyad/tasks/<slug>.md)", ref)
	}
	clean := path.Clean(candidate)
	if path.Dir(clean) != ".dyad/tasks" {
		return "", fmt.Errorf("task path %q must be a task file under .dyad/tasks/ (got %q)", ref, clean)
	}
	for _, doc := range snapshot.Documents {
		if doc.Kind == document.KindTask && doc.Path == clean && doc.ID != "" {
			return doc.ID, nil
		}
	}
	return "", fmt.Errorf("no task document at %q in this workspace", clean)
}
