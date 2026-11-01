package attachment

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

// maxIndexedBytes bounds how much text a single attachment contributes to the
// full-text index. The file itself is always copied in full.
const maxIndexedBytes = 1 << 20

// TaskLookup resolves the task an attachment belongs to.
type TaskLookup interface {
	Get(ctx context.Context, id core.TaskID) (task.Task, error)
}

// Service implements attachment use cases.
type Service struct {
	repo  Repository
	tasks TaskLookup
	clock core.Clock
	dir   string
}

// NewService constructs an attachment service rooted at dir.
func NewService(repo Repository, tasks TaskLookup, clock core.Clock, dir string) *Service {
	if clock == nil {
		clock = core.SystemClock{}
	}
	return &Service{repo: repo, tasks: tasks, clock: clock, dir: dir}
}

// AddInput describes a file to copy into the attachment store.
type AddInput struct {
	ProjectID core.ProjectID
	// TaskID is the owning task. Nil stores the file for the project itself.
	TaskID     *core.TaskID
	SourcePath string
	Caption    string
}

// ListInput filters attachments for a project.
type ListInput struct {
	ProjectID core.ProjectID
	TaskID    *core.TaskID
}

// Add copies a file into the project's attachment directory and records its
// metadata. Text files and captions are indexed for search.
func (s *Service) Add(ctx context.Context, input AddInput) (Attachment, error) {
	if !input.ProjectID.Valid() {
		return Attachment{}, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	source := strings.TrimSpace(input.SourcePath)
	if source == "" {
		return Attachment{}, fmt.Errorf("%w: attachment path is required", core.ErrInvalidInput)
	}
	if strings.TrimSpace(s.dir) == "" {
		return Attachment{}, fmt.Errorf("attachment directory is not configured")
	}

	if input.TaskID != nil {
		if !input.TaskID.Valid() {
			return Attachment{}, fmt.Errorf("%w: task id is invalid", core.ErrInvalidInput)
		}
		if s.tasks == nil {
			return Attachment{}, fmt.Errorf("task lookup is not configured")
		}
		owner, err := s.tasks.Get(ctx, *input.TaskID)
		if err != nil {
			return Attachment{}, fmt.Errorf("load attachment task: %w", err)
		}
		if owner.ProjectID != input.ProjectID {
			return Attachment{}, fmt.Errorf("%w: task %s belongs to another project", core.ErrConflict, *input.TaskID)
		}
	}

	info, err := os.Stat(source)
	if err != nil {
		return Attachment{}, fmt.Errorf("stat attachment %s: %w", source, err)
	}
	if !info.Mode().IsRegular() {
		return Attachment{}, fmt.Errorf("%w: attachment %s is not a regular file", core.ErrInvalidInput, source)
	}

	filename := filepath.Base(source)
	mediaType := mediaTypeFor(filename)
	projectDir := filepath.Join(s.dir, fmt.Sprintf("proj_%d", int64(input.ProjectID)))

	file, err := os.Open(source)
	if err != nil {
		return Attachment{}, fmt.Errorf("open attachment %s: %w", source, err)
	}
	destination, size, err := StoreFile(projectDir, filename, file)
	closeErr := file.Close()
	if err != nil {
		return Attachment{}, err
	}
	if closeErr != nil {
		_ = os.Remove(destination)
		return Attachment{}, fmt.Errorf("close attachment %s: %w", source, closeErr)
	}

	indexedText, err := IndexedText(filename, destination)
	if err != nil {
		_ = os.Remove(destination)
		return Attachment{}, err
	}

	created, err := s.repo.Create(ctx, Attachment{
		ProjectID: input.ProjectID,
		TaskID:    input.TaskID,
		Filename:  filename,
		Path:      destination,
		MediaType: mediaType,
		Size:      size,
		Caption:   strings.TrimSpace(input.Caption),
		CreatedAt: s.clock.Now(),
	}, indexedText)
	if err != nil {
		_ = os.Remove(destination)
		return Attachment{}, fmt.Errorf("record attachment: %w", err)
	}
	return created, nil
}

// Get returns one attachment.
func (s *Service) Get(ctx context.Context, id core.AttachmentID) (Attachment, error) {
	if !id.Valid() {
		return Attachment{}, fmt.Errorf("%w: attachment id is required", core.ErrInvalidInput)
	}
	found, err := s.repo.Get(ctx, id)
	if err != nil {
		return Attachment{}, fmt.Errorf("get attachment: %w", err)
	}
	return found, nil
}

// List returns attachments for a project, optionally limited to one task.
func (s *Service) List(ctx context.Context, input ListInput) ([]Attachment, error) {
	if !input.ProjectID.Valid() {
		return nil, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	if input.TaskID != nil && !input.TaskID.Valid() {
		return nil, fmt.Errorf("%w: task id is invalid", core.ErrInvalidInput)
	}
	attachments, err := s.repo.List(ctx, input.ProjectID, input.TaskID)
	if err != nil {
		return nil, fmt.Errorf("list attachments: %w", err)
	}
	return attachments, nil
}

// StoreFile copies source into dir under a random, inspectable name and
// returns the stored absolute path and the copied size. The directory is
// created when missing.
func StoreFile(dir, filename string, source io.Reader) (string, int64, error) {
	if strings.TrimSpace(dir) == "" {
		return "", 0, fmt.Errorf("attachment directory is not configured")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", 0, fmt.Errorf("create attachment directory: %w", err)
	}

	destination := filepath.Join(dir, randomName()+"-"+safeFilename(filename))
	target, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", 0, fmt.Errorf("create attachment file: %w", err)
	}

	size, copyErr := io.Copy(target, source)
	closeErr := target.Close()
	if copyErr != nil {
		_ = os.Remove(destination)
		return "", 0, fmt.Errorf("copy attachment: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(destination)
		return "", 0, fmt.Errorf("close attachment file: %w", closeErr)
	}
	return destination, size, nil
}

// IndexedText returns the text a stored file contributes to the full-text
// index. Files with a non-text media type return an empty string.
func IndexedText(filename, path string) (string, error) {
	if !isText(filename) {
		return "", nil
	}
	return readIndexedText(path)
}

// MediaType returns the media type derived from a filename extension.
func MediaType(filename string) string {
	return mediaTypeFor(filename)
}

func safeFilename(filename string) string {
	name := strings.TrimSpace(filepath.Base(filename))
	name = strings.NewReplacer("/", "-", "\\", "-").Replace(name)
	if name == "" || name == "." {
		return "attachment"
	}
	if len(name) > 100 {
		name = name[:100]
	}
	return name
}

func randomName() string {
	var bytes [8]byte
	if _, err := rand.Read(bytes[:]); err == nil {
		return hex.EncodeToString(bytes[:])
	}
	return fmt.Sprintf("%d", time.Now().UTC().UnixNano())
}

func readIndexedText(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("open indexed attachment: %w", err)
	}
	defer file.Close()

	content, err := io.ReadAll(io.LimitReader(file, maxIndexedBytes))
	if err != nil {
		return "", fmt.Errorf("read indexed attachment: %w", err)
	}
	return string(content), nil
}

func mediaTypeFor(filename string) string {
	extension := strings.ToLower(filepath.Ext(filename))
	if value, ok := textMediaTypes[extension]; ok {
		return value
	}
	if value, ok := binaryMediaTypes[extension]; ok {
		return value
	}
	return "application/octet-stream"
}

func isText(filename string) bool {
	_, ok := textMediaTypes[strings.ToLower(filepath.Ext(filename))]
	return ok
}

var textMediaTypes = map[string]string{
	".md":       "text/markdown",
	".markdown": "text/markdown",
	".txt":      "text/plain",
	".json":     "application/json",
	".yaml":     "application/yaml",
	".yml":      "application/yaml",
	".toml":     "application/toml",
	".xml":      "application/xml",
	".csv":      "text/csv",
	".go":       "text/x-go",
	".js":       "text/javascript",
	".ts":       "text/typescript",
	".tsx":      "text/typescript",
	".jsx":      "text/javascript",
	".sql":      "text/x-sql",
	".html":     "text/html",
	".css":      "text/css",
	".sh":       "text/x-shellscript",
	".log":      "text/plain",
}

var binaryMediaTypes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".pdf":  "application/pdf",
	".svg":  "image/svg+xml",
}
