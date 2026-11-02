package attachment

import (
	"context"
	"fmt"

	"github.com/albetnov/dyad/internal/core"
)

// DefaultPreviewLimit is the byte window the shell loads for a document
// preview. The full attachment remains readable through Read and the URI.
const DefaultPreviewLimit = 256 << 10

// Preview is a bounded text read for a reader surface. Sections are computed
// from the returned window, so their line spans always address Data.
type Preview struct {
	Attachment Attachment
	Data       []byte
	Size       int64
	Truncated  bool
	Sections   []MarkdownSection
}

// Preview returns up to limit bytes of a text attachment and, for Markdown,
// the section table of contents for that window. It is a read-only use case:
// the stored revision and its size never change.
func (s *Service) Preview(ctx context.Context, id core.AttachmentID, limit int) (Preview, error) {
	if !id.Valid() {
		return Preview{}, fmt.Errorf("%w: attachment id is required", core.ErrInvalidInput)
	}
	if limit == 0 {
		limit = DefaultPreviewLimit
	}
	if limit < 1 || limit > MaxReadLimit {
		return Preview{}, fmt.Errorf("%w: preview limit must be between 1 and %d bytes", core.ErrInvalidInput, MaxReadLimit)
	}

	item, err := s.Get(ctx, id)
	if err != nil {
		return Preview{}, err
	}
	if !IsTextMedia(item.MediaType) {
		return Preview{}, fmt.Errorf("%w: attachment %s is not text", core.ErrInvalidInput, id)
	}

	content, err := s.Read(ctx, ReadInput{ID: id, Limit: limit})
	if err != nil {
		return Preview{}, err
	}
	preview := Preview{
		Attachment: content.Attachment,
		Data:       content.Data,
		Size:       content.Size,
		Truncated:  content.Truncated,
	}
	if IsMarkdownMedia(item.MediaType) {
		preview.Sections = buildMarkdownDocument(content.Data).sections
	}
	return preview, nil
}
