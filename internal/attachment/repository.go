package attachment

import (
	"context"

	"github.com/albetnov/dyad/internal/core"
)

// Repository persists attachment metadata. IndexedText is the extracted text
// that the full-text index stores; it is never returned to callers.
type Repository interface {
	Create(ctx context.Context, attachment Attachment, indexedText string) (Attachment, error)
	// CreateRevision inserts a revision and marks supersedes as superseded by
	// it in one transaction.
	CreateRevision(ctx context.Context, attachment Attachment, indexedText string, supersedes core.AttachmentID) (Attachment, error)
	// Supersede marks id as superseded by supersededBy.
	Supersede(ctx context.Context, id, supersededBy core.AttachmentID) error
	// DeleteRevisions removes the given revisions and applies relinks to
	// surviving revisions in one transaction. It returns the deleted rows.
	DeleteRevisions(ctx context.Context, ids []core.AttachmentID, relinks map[core.AttachmentID]*core.AttachmentID) ([]Attachment, error)
	Get(ctx context.Context, id core.AttachmentID) (Attachment, error)
	List(ctx context.Context, input ListInput) ([]Attachment, error)
}
