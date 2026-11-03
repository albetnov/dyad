package attachment

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/albetnov/dyad/internal/core"
)

// DeleteResult reports what a hard delete removed.
type DeleteResult struct {
	// Deleted holds the removed revision identifiers in ascending order.
	Deleted []core.AttachmentID
	// Current is the revision that is current after deleting one non-text
	// revision. It is nil when the whole chain was removed.
	Current *core.AttachmentID
}

// Delete removes an attachment's metadata and bytes. A text revision is stored
// as a delta over its predecessor, so deleting one revision would corrupt the
// chain: a text delete removes every revision of the file. Non-text revisions
// are full copies and can be deleted individually, with the chain relinked.
//
// The database transaction runs first; payload files are removed afterwards.
// A failed file removal leaves an orphaned file and reports the error, which is
// preferable to losing bytes while the metadata survives.
func (s *Service) Delete(ctx context.Context, id core.AttachmentID) (DeleteResult, error) {
	if !id.Valid() {
		return DeleteResult{}, fmt.Errorf("%w: attachment id is required", core.ErrInvalidInput)
	}
	if strings.TrimSpace(s.dir) == "" {
		return DeleteResult{}, fmt.Errorf("attachment directory is not configured")
	}

	target, err := s.Get(ctx, id)
	if err != nil {
		return DeleteResult{}, err
	}
	all, err := s.repo.List(ctx, ListInput{ProjectID: target.ProjectID, IncludeSuperseded: true})
	if err != nil {
		return DeleteResult{}, fmt.Errorf("list attachments: %w", err)
	}

	ids := []core.AttachmentID{id}
	relinks := map[core.AttachmentID]*core.AttachmentID{}
	var current *core.AttachmentID
	if IsTextMedia(target.MediaType) {
		ids = chainIDs(all, target.ID)
	} else {
		for index := range all {
			item := all[index]
			if item.SupersededByID != nil && *item.SupersededByID == id {
				relinks[item.ID] = target.SupersededByID
			}
		}
		current = currentAfter(all, target)
	}

	deleted, err := s.repo.DeleteRevisions(ctx, ids, relinks)
	if err != nil {
		return DeleteResult{}, fmt.Errorf("delete attachment %s: %w", id, err)
	}
	s.onChange.Notify(ctx, target.ProjectID)
	for _, removed := range ids {
		s.markdownCache.Delete(removed)
	}

	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return DeleteResult{}, fmt.Errorf("open attachment store: %w", err)
	}
	defer root.Close()
	for _, item := range deleted {
		s.dropFinal(item.Path)
		rel, err := relativePath(s.dir, item.Path)
		if err != nil {
			return DeleteResult{Deleted: ids, Current: current}, fmt.Errorf("attachment %s: %w", item.ID, err)
		}
		if err := root.Remove(rel); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return DeleteResult{Deleted: ids, Current: current}, fmt.Errorf("remove attachment %s payload: %w", item.ID, err)
		}
	}

	return DeleteResult{Deleted: ids, Current: current}, nil
}

// chainIDs returns every revision connected to id by supersession links, oldest
// first.
func chainIDs(items []Attachment, id core.AttachmentID) []core.AttachmentID {
	next := make(map[core.AttachmentID]core.AttachmentID, len(items))
	previous := make(map[core.AttachmentID]core.AttachmentID, len(items))
	for _, item := range items {
		if item.SupersededByID == nil {
			continue
		}
		next[item.ID] = *item.SupersededByID
		previous[*item.SupersededByID] = item.ID
	}

	seen := make(map[core.AttachmentID]bool, len(items))
	queue := []core.AttachmentID{id}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if seen[current] {
			continue
		}
		seen[current] = true
		if value, ok := next[current]; ok {
			queue = append(queue, value)
		}
		if value, ok := previous[current]; ok {
			queue = append(queue, value)
		}
	}

	ids := make([]core.AttachmentID, 0, len(seen))
	for value := range seen {
		ids = append(ids, value)
	}
	slices.Sort(ids)
	return ids
}

// currentAfter reports the revision that becomes current once target is
// deleted. Other revisions keep their successor chain, so the terminal
// revision stays current; deleting the terminal revision promotes its
// predecessor.
func currentAfter(items []Attachment, target Attachment) *core.AttachmentID {
	if target.SupersededByID != nil {
		current := *target.SupersededByID
		seen := map[core.AttachmentID]bool{target.ID: true}
		for !seen[current] {
			seen[current] = true
			next := successorOf(items, current)
			if next == nil {
				return &current
			}
			current = *next
		}
		return nil
	}

	for index := range items {
		item := items[index]
		if item.SupersededByID != nil && *item.SupersededByID == target.ID {
			value := item.ID
			return &value
		}
	}
	return nil
}

// successorOf returns the revision that superseded id, or nil.
func successorOf(items []Attachment, id core.AttachmentID) *core.AttachmentID {
	for index := range items {
		if items[index].ID == id {
			return items[index].SupersededByID
		}
	}
	return nil
}
