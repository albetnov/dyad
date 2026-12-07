package attachment

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"

	"github.com/albetnov/dyad/internal/core"
)

// ExportRevision copies a revision's complete bytes to dst and returns its
// metadata and SHA-256. It reads the stored source revision directly and never
// creates, repairs, or removes a derived .final cache. This is intended for
// read-only export and migration workflows.
func (s *Service) ExportRevision(ctx context.Context, id core.AttachmentID, dst io.Writer) (Attachment, string, error) {
	if !id.Valid() {
		return Attachment{}, "", fmt.Errorf("%w: attachment id is required", core.ErrInvalidInput)
	}
	if dst == nil {
		return Attachment{}, "", fmt.Errorf("%w: export writer is required", core.ErrInvalidInput)
	}
	item, err := s.Get(ctx, id)
	if err != nil {
		return Attachment{}, "", err
	}
	if s.dir == "" {
		return Attachment{}, "", fmt.Errorf("attachment directory is not configured")
	}

	hash := sha256.New()
	writer := io.MultiWriter(dst, hash)
	var copied int64
	if item.IsDelta() {
		data, err := s.materializeWithCache(ctx, item, 0, false)
		if err != nil {
			return Attachment{}, "", fmt.Errorf("materialize attachment %s for export: %w", item.ID, err)
		}
		if int64(len(data)) != item.Size {
			return Attachment{}, "", fmt.Errorf("export attachment %s: reconstructed %d bytes, recorded %d", item.ID, len(data), item.Size)
		}
		copied, err = copyContext(ctx, writer, bytes.NewReader(data))
	} else {
		rel, err := relativePath(s.dir, item.Path)
		if err != nil {
			return Attachment{}, "", fmt.Errorf("attachment %s: %w", item.ID, err)
		}
		root, err := os.OpenRoot(s.dir)
		if err != nil {
			return Attachment{}, "", fmt.Errorf("open attachment store: %w", err)
		}
		file, openErr := root.Open(rel)
		if openErr != nil {
			_ = root.Close()
			return Attachment{}, "", fmt.Errorf("open attachment %s: %w", item.ID, openErr)
		}
		info, statErr := file.Stat()
		if statErr != nil || !info.Mode().IsRegular() {
			_ = file.Close()
			_ = root.Close()
			if statErr != nil {
				return Attachment{}, "", fmt.Errorf("stat attachment %s: %w", item.ID, statErr)
			}
			return Attachment{}, "", fmt.Errorf("attachment %s is not a regular file", item.ID)
		}
		copied, err = copyContext(ctx, writer, file)
		closeErr := file.Close()
		rootErr := root.Close()
		if err == nil {
			err = closeErr
		}
		if err == nil {
			err = rootErr
		}
		if err != nil {
			return Attachment{}, "", fmt.Errorf("read attachment %s for export: %w", item.ID, err)
		}
	}
	if err != nil {
		return Attachment{}, "", fmt.Errorf("write attachment %s for export: %w", item.ID, err)
	}
	if copied != item.Size {
		return Attachment{}, "", fmt.Errorf("export attachment %s: copied %d bytes, recorded %d", item.ID, copied, item.Size)
	}
	return item, hex.EncodeToString(hash.Sum(nil)), nil
}

func copyContext(ctx context.Context, dst io.Writer, src io.Reader) (int64, error) {
	buffer := make([]byte, 128*1024)
	var copied int64
	for {
		if err := ctx.Err(); err != nil {
			return copied, err
		}
		count, readErr := src.Read(buffer)
		if count > 0 {
			written, writeErr := dst.Write(buffer[:count])
			copied += int64(written)
			if writeErr != nil {
				return copied, writeErr
			}
			if written != count {
				return copied, io.ErrShortWrite
			}
		}
		if readErr == io.EOF {
			return copied, nil
		}
		if readErr != nil {
			return copied, readErr
		}
	}
}
