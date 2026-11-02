package attachment

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/albetnov/dyad/internal/core"
)

// Download is one revision materialized as a local file.
type Download struct {
	Attachment Attachment
	Path       string
}

// Download writes a revision's bytes to a file named after the attachment and
// returns its path. Any revision is accepted, including a superseded one, so a
// caller can inspect or repair history. The destination directory is created
// when missing.
//
// The caller owns the file: a client edits it with its own tools and stores the
// result with Update.
func (s *Service) Download(ctx context.Context, id core.AttachmentID, dir string) (Download, error) {
	if !id.Valid() {
		return Download{}, fmt.Errorf("%w: attachment id is required", core.ErrInvalidInput)
	}
	destination := strings.TrimSpace(dir)
	if destination == "" {
		return Download{}, fmt.Errorf("%w: download directory is required", core.ErrInvalidInput)
	}

	found, err := s.Get(ctx, id)
	if err != nil {
		return Download{}, err
	}
	if err := os.MkdirAll(destination, 0o700); err != nil {
		return Download{}, fmt.Errorf("create download directory: %w", err)
	}

	path := filepath.Join(destination, fmt.Sprintf("%s-%s", found.ID, safeFilename(found.Filename)))
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return Download{}, fmt.Errorf("create download file: %w", err)
	}
	written, copyErr := s.copyRevision(ctx, found.ID, file)
	closeErr := file.Close()
	if copyErr != nil {
		_ = os.Remove(path)
		return Download{}, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(path)
		return Download{}, fmt.Errorf("close download file: %w", closeErr)
	}
	if written != found.Size {
		_ = os.Remove(path)
		return Download{}, fmt.Errorf("download attachment %s: wrote %d bytes, recorded %d", found.ID, written, found.Size)
	}
	return Download{Attachment: found, Path: path}, nil
}

// copyRevision streams a revision through the paged reader so full copies and
// delta chains both materialize without a second code path.
func (s *Service) copyRevision(ctx context.Context, id core.AttachmentID, target io.Writer) (int64, error) {
	offset := int64(0)
	var written int64
	for {
		page, err := s.Read(ctx, ReadInput{ID: id, Offset: offset, Limit: MaxReadLimit})
		if err != nil {
			return written, err
		}
		if _, err := target.Write(page.Data); err != nil {
			return written, fmt.Errorf("write attachment %s: %w", id, err)
		}
		written += int64(len(page.Data))
		if !page.Truncated {
			return written, nil
		}
		if page.NextOffset <= offset {
			return written, fmt.Errorf("read attachment %s: paging did not advance", id)
		}
		offset = page.NextOffset
	}
}
