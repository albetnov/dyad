package attachment

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

// maxIndexedBytes bounds how much text a single attachment contributes to the
// full-text index. The file itself is always copied in full.
const maxIndexedBytes = 1 << 20

// DefaultReadLimit is the number of bytes a read returns when the caller does
// not choose a limit.
const DefaultReadLimit = 64 << 10

// MaxReadLimit is the largest payload a single read returns.
const MaxReadLimit = 8 << 20

// maxDeltaBytes bounds a revision that may be stored as a delta and the base
// it applies to.
const maxDeltaBytes = 4 << 20

// maxDeltaChain is how many deltas may sit between full copies.
const maxDeltaChain = 8

// maxDeltaDepth bounds reconstruction so a corrupt chain cannot loop.
const maxDeltaDepth = 32

// deltaRatioPercent is the share of the new content a compressed delta must
// stay under to be worth storing.
const deltaRatioPercent = 70

// uriPrefix is the stable reference scheme published in bundles and exports.
const uriPrefix = "dyad://attachment/"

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
	// markdownCache holds the parsed section index of immutable revisions.
	markdownCache sync.Map
	onChange      core.ChangeHook
}

// NewService constructs an attachment service rooted at dir.
func NewService(repo Repository, tasks TaskLookup, clock core.Clock, dir string) *Service {
	if clock == nil {
		clock = core.SystemClock{}
	}
	return &Service{repo: repo, tasks: tasks, clock: clock, dir: dir}
}

// SetChangeHook installs a callback invoked after successful ledger writes.
func (s *Service) SetChangeHook(hook core.ChangeHook) { s.onChange = hook }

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
	// IncludeSuperseded keeps older revisions in the result. The default is
	// current revisions only.
	IncludeSuperseded bool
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
		ProjectID:   input.ProjectID,
		TaskID:      input.TaskID,
		Filename:    filename,
		Path:        destination,
		MediaType:   mediaType,
		Size:        size,
		Caption:     strings.TrimSpace(input.Caption),
		CreatedAt:   s.clock.Now(),
		StorageKind: StorageFull,
	}, indexedText)
	if err != nil {
		_ = os.Remove(destination)
		return Attachment{}, fmt.Errorf("record attachment: %w", err)
	}
	s.onChange.Notify(ctx, created.ProjectID)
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

// List returns current attachments for a project, optionally limited to one
// task. IncludeSuperseded keeps older revisions in the result.
func (s *Service) List(ctx context.Context, input ListInput) ([]Attachment, error) {
	if !input.ProjectID.Valid() {
		return nil, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	if input.TaskID != nil && !input.TaskID.Valid() {
		return nil, fmt.Errorf("%w: task id is invalid", core.ErrInvalidInput)
	}
	attachments, err := s.repo.List(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("list attachments: %w", err)
	}
	return attachments, nil
}

// UpdateInput describes a new revision of an existing attachment.
type UpdateInput struct {
	ID         core.AttachmentID
	SourcePath string
	// Caption replaces the caption when non-nil; nil keeps the previous one.
	Caption *string
}

// Update stores a new revision of an attachment and marks the previous one
// superseded. Text revisions are stored as a delta over the previous content
// when that is smaller than a full copy.
func (s *Service) Update(ctx context.Context, input UpdateInput) (Attachment, error) {
	previous, err := s.Get(ctx, input.ID)
	if err != nil {
		return Attachment{}, err
	}
	if previous.SupersededByID != nil {
		return Attachment{}, fmt.Errorf("%w: attachment %s is already superseded by %s", core.ErrConflict, previous.ID, *previous.SupersededByID)
	}

	source := strings.TrimSpace(input.SourcePath)
	if source == "" {
		return Attachment{}, fmt.Errorf("%w: attachment path is required", core.ErrInvalidInput)
	}
	if strings.TrimSpace(s.dir) == "" {
		return Attachment{}, fmt.Errorf("attachment directory is not configured")
	}

	info, err := os.Stat(source)
	if err != nil {
		return Attachment{}, fmt.Errorf("stat attachment %s: %w", source, err)
	}
	if !info.Mode().IsRegular() {
		return Attachment{}, fmt.Errorf("%w: attachment %s is not a regular file", core.ErrInvalidInput, source)
	}

	caption := previous.Caption
	if input.Caption != nil {
		caption = strings.TrimSpace(*input.Caption)
	}
	projectDir := filepath.Join(s.dir, fmt.Sprintf("proj_%d", int64(previous.ProjectID)))

	// A revision keeps the attachment's identity: the supplied path is only a
	// byte source, so an extensionless temp file cannot rename the file or
	// change how its bytes are stored and indexed.
	storedPath, size, kind, deltaBase, indexedText, err := s.storeRevision(
		ctx, previous, revision{source: source, size: info.Size()}, previous.Filename, previous.MediaType, projectDir,
	)
	if err != nil {
		return Attachment{}, err
	}

	created, err := s.repo.CreateRevision(ctx, Attachment{
		ProjectID:   previous.ProjectID,
		TaskID:      previous.TaskID,
		Filename:    previous.Filename,
		Path:        storedPath,
		MediaType:   previous.MediaType,
		Size:        size,
		Caption:     caption,
		CreatedAt:   s.clock.Now(),
		StorageKind: kind,
		DeltaBaseID: deltaBase,
	}, indexedText, previous.ID)
	if err != nil {
		_ = os.Remove(storedPath)
		return Attachment{}, fmt.Errorf("record attachment revision: %w", err)
	}
	s.onChange.Notify(ctx, created.ProjectID)
	// The predecessor is no longer current. Keep at most one derived
	// materialization in the chain: a concurrent reader may already have
	// written the new revision's cache, so keep that one if present.
	s.pruneFinalCaches(ctx, created, created.ID)
	return created, nil
}

// revision is a new revision's payload: bytes already in memory, or a file to
// copy into the store.
type revision struct {
	// data is the complete content; it is used in place of source.
	data []byte
	// source is the file to stream into the store.
	source string
	// size is the logical content size.
	size int64
}

// storeRevision writes the new revision's payload and returns its stored path,
// logical size, storage kind, delta base, and indexed text.
func (s *Service) storeRevision(
	ctx context.Context,
	previous Attachment,
	rev revision,
	filename, mediaType string,
	projectDir string,
) (string, int64, StorageKind, *core.AttachmentID, string, error) {
	if IsTextMedia(previous.MediaType) &&
		IsTextMedia(mediaType) &&
		rev.size <= maxDeltaBytes &&
		previous.Size <= maxDeltaBytes &&
		s.deltaDepth(ctx, previous)+1 <= maxDeltaChain {
		var content []byte
		if rev.source == "" {
			content = rev.data
		} else if read, err := os.ReadFile(rev.source); err == nil && int64(len(read)) == rev.size {
			content = read
		}
		if content != nil {
			base, baseErr := s.materializeChain(ctx, previous)
			if baseErr == nil {
				if stored, ok := s.storeDelta(projectDir, filename, base, content); ok {
					return stored, int64(len(content)), StorageDelta, new(previous.ID), indexedTextBytes(filename, content), nil
				}
			}
		}
	}

	stored, size, err := s.storeFullCopy(projectDir, filename, rev)
	if err != nil {
		return "", 0, "", nil, "", err
	}
	indexedText, err := IndexedText(filename, stored)
	if err != nil {
		_ = os.Remove(stored)
		return "", 0, "", nil, "", err
	}
	return stored, size, StorageFull, nil, indexedText, nil
}

// storeDelta persists a compressed delta when it is worth the reconstruction
// cost, and reports whether it did.
func (s *Service) storeDelta(projectDir, filename string, base, content []byte) (string, bool) {
	delta, err := buildDelta(base, content)
	if err != nil {
		return "", false
	}
	compressed, err := compressDelta(delta)
	if err != nil {
		return "", false
	}
	if len(compressed)*100 >= len(content)*deltaRatioPercent {
		return "", false
	}
	stored, _, err := StoreFile(projectDir, filename+".delta", bytes.NewReader(compressed))
	if err != nil {
		return "", false
	}
	return stored, true
}

func (s *Service) storeFullCopy(projectDir, filename string, rev revision) (string, int64, error) {
	if rev.source == "" {
		return StoreFile(projectDir, filename, bytes.NewReader(rev.data))
	}
	file, err := os.Open(rev.source)
	if err != nil {
		return "", 0, fmt.Errorf("open attachment %s: %w", rev.source, err)
	}
	stored, size, err := StoreFile(projectDir, filename, file)
	closeErr := file.Close()
	if err != nil {
		return "", 0, err
	}
	if closeErr != nil {
		_ = os.Remove(stored)
		return "", 0, fmt.Errorf("close attachment %s: %w", rev.source, closeErr)
	}
	return stored, size, nil
}

// deltaDepth counts the deltas between an attachment and its nearest full
// copy.
func (s *Service) deltaDepth(ctx context.Context, item Attachment) int {
	depth := 0
	next := item
	for next.IsDelta() && next.DeltaBaseID != nil && depth <= maxDeltaDepth {
		depth++
		base, err := s.Get(ctx, *next.DeltaBaseID)
		if err != nil {
			return depth
		}
		next = base
	}
	return depth
}

// Supersede marks an existing attachment as replaced by a newer revision and
// returns that revision.
func (s *Service) Supersede(ctx context.Context, id, supersededBy core.AttachmentID) (Attachment, error) {
	if !id.Valid() || !supersededBy.Valid() {
		return Attachment{}, fmt.Errorf("%w: attachment ids are required", core.ErrInvalidInput)
	}
	if id == supersededBy {
		return Attachment{}, fmt.Errorf("%w: an attachment cannot supersede itself", core.ErrInvalidInput)
	}

	if runner, ok := s.repo.(interface {
		WithinSupersede(context.Context, func(Repository) error) error
	}); ok {
		var result Attachment
		err := runner.WithinSupersede(ctx, func(repo Repository) error {
			inner := NewService(repo, s.tasks, s.clock, s.dir)
			var err error
			result, err = inner.supersede(ctx, id, supersededBy)
			return err
		})
		if err != nil {
			return Attachment{}, err
		}
		s.onChange.Notify(ctx, result.ProjectID)
		s.pruneFinalCaches(ctx, result, result.ID)
		return result, nil
	}
	result, err := s.supersede(ctx, id, supersededBy)
	if err == nil {
		s.pruneFinalCaches(ctx, result, result.ID)
	}
	return result, err
}

func (s *Service) supersede(ctx context.Context, id, supersededBy core.AttachmentID) (Attachment, error) {
	older, err := s.Get(ctx, id)
	if err != nil {
		return Attachment{}, err
	}
	newer, err := s.Get(ctx, supersededBy)
	if err != nil {
		return Attachment{}, err
	}
	if older.ProjectID != newer.ProjectID {
		return Attachment{}, fmt.Errorf("%w: attachments %s and %s belong to different projects", core.ErrConflict, id, supersededBy)
	}
	if older.SupersededByID != nil {
		return Attachment{}, fmt.Errorf("%w: attachment %s is already superseded by %s", core.ErrConflict, id, *older.SupersededByID)
	}
	if newer.ID <= older.ID {
		return Attachment{}, fmt.Errorf("%w: successor %s is not newer than %s", core.ErrInvalidInput, supersededBy, id)
	}

	seen := map[core.AttachmentID]bool{newer.ID: true}
	next := newer
	for next.SupersededByID != nil {
		if *next.SupersededByID == older.ID || seen[*next.SupersededByID] {
			return Attachment{}, fmt.Errorf("%w: attachment %s is already in the chain of %s", core.ErrConflict, id, supersededBy)
		}
		seen[*next.SupersededByID] = true
		next, err = s.Get(ctx, *next.SupersededByID)
		if err != nil {
			return Attachment{}, err
		}
	}

	if err := s.repo.Supersede(ctx, id, supersededBy); err != nil {
		return Attachment{}, fmt.Errorf("supersede attachment: %w", err)
	}
	s.onChange.Notify(ctx, newer.ProjectID)
	return s.Get(ctx, supersededBy)
}

// ReadInput selects a byte range of one stored attachment.
type ReadInput struct {
	ID core.AttachmentID
	// Offset is the first byte to return.
	Offset int64
	// Limit is the maximum number of bytes to return. Zero uses
	// DefaultReadLimit; values above MaxReadLimit are rejected.
	Limit int
}

// Content is one byte range of a stored attachment.
type Content struct {
	Attachment Attachment
	Data       []byte
	Offset     int64
	Size       int64
	Truncated  bool
	NextOffset int64
}

// Read returns a byte range of the attachment's stored file. The stored path
// must stay inside the service's attachment root, and text media is trimmed to
// a complete UTF-8 boundary so callers can page without splitting runes.
func (s *Service) Read(ctx context.Context, input ReadInput) (Content, error) {
	if !input.ID.Valid() {
		return Content{}, fmt.Errorf("%w: attachment id is required", core.ErrInvalidInput)
	}
	if input.Offset < 0 {
		return Content{}, fmt.Errorf("%w: offset must not be negative", core.ErrInvalidInput)
	}
	limit := input.Limit
	if limit == 0 {
		limit = DefaultReadLimit
	}
	if limit < 0 || limit > MaxReadLimit {
		return Content{}, fmt.Errorf("%w: limit must be between 1 and %d bytes", core.ErrInvalidInput, MaxReadLimit)
	}

	found, err := s.Get(ctx, input.ID)
	if err != nil {
		return Content{}, err
	}
	if strings.TrimSpace(s.dir) == "" {
		return Content{}, fmt.Errorf("attachment directory is not configured")
	}

	if found.IsDelta() {
		return s.readDelta(ctx, found, input.Offset, limit)
	}

	rel, err := relativePath(s.dir, found.Path)
	if err != nil {
		return Content{}, fmt.Errorf("attachment %s: %w", found.ID, err)
	}

	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return Content{}, fmt.Errorf("open attachment store: %w", err)
	}
	defer root.Close()

	file, err := root.Open(rel)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Content{}, fmt.Errorf("read attachment %s: %w", found.ID, core.ErrNotFound)
		}
		return Content{}, fmt.Errorf("open attachment %s: %w", found.ID, err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return Content{}, fmt.Errorf("stat attachment %s: %w", found.ID, err)
	}
	if !info.Mode().IsRegular() {
		return Content{}, fmt.Errorf("%w: attachment %s is not a regular file", core.ErrInvalidInput, found.ID)
	}
	if input.Offset > info.Size() {
		return Content{}, fmt.Errorf("%w: offset %d is beyond attachment size %d", core.ErrInvalidInput, input.Offset, info.Size())
	}
	if _, err := file.Seek(input.Offset, io.SeekStart); err != nil {
		return Content{}, fmt.Errorf("seek attachment %s: %w", found.ID, err)
	}

	data, err := io.ReadAll(io.LimitReader(file, int64(limit)))
	if err != nil {
		return Content{}, fmt.Errorf("read attachment %s: %w", found.ID, err)
	}
	if IsTextMedia(found.MediaType) {
		data = trimPartialRune(data)
	}

	next := input.Offset + int64(len(data))
	return Content{
		Attachment: found,
		Data:       data,
		Offset:     input.Offset,
		Size:       info.Size(),
		Truncated:  next < info.Size(),
		NextOffset: next,
	}, nil
}

func (s *Service) readDelta(ctx context.Context, item Attachment, offset int64, limit int) (Content, error) {
	data, err := s.materializeChain(ctx, item)
	if err != nil {
		return Content{}, err
	}
	if int64(len(data)) != item.Size {
		return Content{}, fmt.Errorf("read attachment %s: reconstructed %d bytes, recorded %d", item.ID, len(data), item.Size)
	}
	if offset > int64(len(data)) {
		return Content{}, fmt.Errorf("%w: offset %d is beyond attachment size %d", core.ErrInvalidInput, offset, len(data))
	}

	end := offset + int64(limit)
	if end > int64(len(data)) {
		end = int64(len(data))
	}
	s.cacheFinal(ctx, item, data)
	chunk := data[offset:end]
	if IsTextMedia(item.MediaType) {
		chunk = trimPartialRune(chunk)
	}
	next := offset + int64(len(chunk))
	return Content{
		Attachment: item,
		Data:       chunk,
		Offset:     offset,
		Size:       int64(len(data)),
		Truncated:  next < int64(len(data)),
		NextOffset: next,
	}, nil
}

func (s *Service) materializeChain(ctx context.Context, item Attachment) ([]byte, error) {
	return s.materialize(ctx, item, 0)
}

func (s *Service) materialize(ctx context.Context, item Attachment, depth int) ([]byte, error) {
	return s.materializeWithCache(ctx, item, depth, true)
}

func (s *Service) materializeWithCache(ctx context.Context, item Attachment, depth int, useCache bool) ([]byte, error) {
	if depth > maxDeltaDepth {
		return nil, fmt.Errorf("%w: attachment %s revision chain is too deep", core.ErrInvalidInput, item.ID)
	}
	if useCache {
		if data, ok := s.readFinal(item); ok {
			return data, nil
		}
	}
	payload, err := s.readStored(item)
	if err != nil {
		return nil, err
	}
	if !item.IsDelta() {
		return payload, nil
	}
	if item.DeltaBaseID == nil {
		return nil, fmt.Errorf("read attachment %s: delta has no base revision", item.ID)
	}

	base, err := s.Get(ctx, *item.DeltaBaseID)
	if err != nil {
		return nil, fmt.Errorf("load delta base %s: %w", *item.DeltaBaseID, err)
	}
	baseContent, err := s.materializeWithCache(ctx, base, depth+1, useCache)
	if err != nil {
		return nil, err
	}
	delta, err := decompressDelta(payload)
	if err != nil {
		return nil, fmt.Errorf("read attachment %s: %w", item.ID, err)
	}
	content, err := applyDelta(baseContent, delta)
	if err != nil {
		return nil, fmt.Errorf("read attachment %s: %w", item.ID, err)
	}
	return content, nil
}

func (s *Service) readStored(item Attachment) ([]byte, error) {
	rel, err := relativePath(s.dir, item.Path)
	if err != nil {
		return nil, fmt.Errorf("attachment %s: %w", item.ID, err)
	}

	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return nil, fmt.Errorf("open attachment store: %w", err)
	}
	defer root.Close()

	file, err := root.Open(rel)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("read attachment %s: %w", item.ID, core.ErrNotFound)
		}
		return nil, fmt.Errorf("open attachment %s: %w", item.ID, err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat attachment %s: %w", item.ID, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: attachment %s is not a regular file", core.ErrInvalidInput, item.ID)
	}
	if info.Size() > MaxReadLimit {
		return nil, fmt.Errorf("%w: attachment %s exceeds the %d byte reconstruction cap", core.ErrInvalidInput, item.ID, MaxReadLimit)
	}

	data, err := io.ReadAll(io.LimitReader(file, MaxReadLimit))
	if err != nil {
		return nil, fmt.Errorf("read attachment %s: %w", item.ID, err)
	}
	return data, nil
}

// ParseReference parses "ATT-12", "12", or "dyad://attachment/ATT-12".
func ParseReference(value string) (core.AttachmentID, error) {
	trimmed := strings.TrimSpace(value)
	if rest, ok := strings.CutPrefix(trimmed, uriPrefix); ok {
		trimmed = rest
	} else if strings.Contains(trimmed, "://") {
		return 0, fmt.Errorf("%w: unknown attachment reference %q", core.ErrInvalidInput, value)
	}
	return core.ParseAttachmentID(trimmed)
}

// IsTextMedia reports whether a media type carries UTF-8 text.
func IsTextMedia(mediaType string) bool {
	if strings.HasPrefix(mediaType, "text/") {
		return true
	}
	switch mediaType {
	case "application/json", "application/yaml", "application/toml", "application/xml":
		return true
	}
	return false
}

// IsRasterImageMedia reports whether a media type names an image format that
// MCP image content can carry.
func IsRasterImageMedia(mediaType string) bool {
	switch mediaType {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return true
	}
	return false
}

func relativePath(rootDir, stored string) (string, error) {
	root, err := filepath.Abs(rootDir)
	if err != nil {
		return "", fmt.Errorf("resolve attachment store: %w", err)
	}
	path, err := filepath.Abs(stored)
	if err != nil {
		return "", fmt.Errorf("resolve stored attachment: %w", err)
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("%w: stored file is outside the attachment store", core.ErrInvalidInput)
	}
	return rel, nil
}

// trimPartialRune drops an incomplete UTF-8 sequence at the end of data so a
// byte range never splits a rune. Invalid bytes elsewhere are left untouched.
func trimPartialRune(data []byte) []byte {
	for i := 1; i <= 3 && i <= len(data); i++ {
		b := data[len(data)-i]
		if b < utf8.RuneSelf {
			return data
		}
		if utf8.RuneStart(b) {
			if !utf8.FullRune(data[len(data)-i:]) {
				return data[:len(data)-i]
			}
			return data
		}
	}
	return data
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

// indexedTextBytes returns the text a revision contributes to the full-text
// index when its content is already in memory.
func indexedTextBytes(filename string, content []byte) string {
	if !isText(filename) {
		return ""
	}
	if len(content) > maxIndexedBytes {
		content = content[:maxIndexedBytes]
	}
	return string(content)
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
