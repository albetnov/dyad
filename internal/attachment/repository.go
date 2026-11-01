package attachment

import (
	"context"

	"github.com/albetnov/dyad/internal/core"
)

// Repository persists attachment metadata. IndexedText is the extracted text
// that the full-text index stores; it is never returned to callers.
type Repository interface {
	Create(ctx context.Context, attachment Attachment, indexedText string) (Attachment, error)
	Get(ctx context.Context, id core.AttachmentID) (Attachment, error)
	List(ctx context.Context, projectID core.ProjectID, taskID *core.TaskID) ([]Attachment, error)
}
