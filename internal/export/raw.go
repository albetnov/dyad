package export

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
)

const (
	rawManifestEntry  = "dyad-ledger.json"
	rawReleasesDir    = "releases"
	rawDecisionsDir   = "decisions"
	rawTasksDir       = "tasks"
	rawQuestionsDir   = "questions"
	rawAttachmentsDir = "attachments"
)

var rawDirectories = [...]string{
	rawReleasesDir,
	rawDecisionsDir,
	rawTasksDir,
	rawQuestionsDir,
	rawAttachmentsDir,
}

func (s *Service) exportRaw(ctx context.Context, input ExportInput) (ExportResult, error) {
	root := strings.TrimSpace(input.Path)
	if root == "" {
		return ExportResult{}, fmt.Errorf("%w: raw destination directory is required", core.ErrInvalidInput)
	}
	if err := checkRawRoot(root); err != nil {
		return ExportResult{}, err
	}
	if err := ensureRawDirs(root); err != nil {
		return ExportResult{}, err
	}

	dataset, err := s.repo.Load(ctx, input.ProjectID)
	if err != nil {
		return ExportResult{}, fmt.Errorf("load project %s: %w", input.ProjectID, err)
	}

	snapshot := snapshotFromDataset(dataset, time.Time{})
	expected := make(map[string]struct{}, 1+len(snapshot.Releases)+len(snapshot.Decisions)+
		len(snapshot.Tasks)+len(snapshot.Questions)+2*len(snapshot.Attachments))

	if err := writeRawJSON(root, rawManifestEntry, RawManifest{
		Format:  RawFormat,
		Version: RawVersion,
		Project: snapshot.Project,
	}, expected); err != nil {
		return ExportResult{}, err
	}
	for _, item := range snapshot.Releases {
		rel, err := rawRecordPath(rawReleasesDir, item.ID)
		if err != nil {
			return ExportResult{}, err
		}
		if err := writeRawJSON(root, rel, item, expected); err != nil {
			return ExportResult{}, err
		}
	}
	for _, item := range snapshot.Decisions {
		rel, err := rawRecordPath(rawDecisionsDir, item.ID)
		if err != nil {
			return ExportResult{}, err
		}
		if err := writeRawJSON(root, rel, item, expected); err != nil {
			return ExportResult{}, err
		}
	}
	for _, item := range snapshot.Tasks {
		rel, err := rawRecordPath(rawTasksDir, item.ID)
		if err != nil {
			return ExportResult{}, err
		}
		if err := writeRawJSON(root, rel, item, expected); err != nil {
			return ExportResult{}, err
		}
	}
	for _, item := range snapshot.Questions {
		rel, err := rawRecordPath(rawQuestionsDir, item.ID)
		if err != nil {
			return ExportResult{}, err
		}
		if err := writeRawJSON(root, rel, item, expected); err != nil {
			return ExportResult{}, err
		}
	}

	attachmentsByID := make(map[core.AttachmentID]attachment.Attachment, len(dataset.Attachments))
	for _, item := range dataset.Attachments {
		attachmentsByID[item.ID] = item
	}
	for _, item := range snapshot.Attachments {
		id, err := core.ParseAttachmentID(item.ID)
		if err != nil {
			return ExportResult{}, fmt.Errorf("snapshot attachment id: %w", err)
		}
		stored, ok := attachmentsByID[id]
		if !ok {
			return ExportResult{}, fmt.Errorf("%w: attachment %s has no stored record", core.ErrNotFound, item.ID)
		}

		payload, err := rawAttachmentPath(item)
		if err != nil {
			return ExportResult{}, err
		}
		rel, err := rawRecordPath(rawAttachmentsDir, item.ID)
		if err != nil {
			return ExportResult{}, err
		}
		item.File = payload
		if err := writeRawJSON(root, rel, item, expected); err != nil {
			return ExportResult{}, err
		}
		if err := s.writeRawAttachment(ctx, stored, root, payload, expected); err != nil {
			return ExportResult{}, err
		}
	}

	if err := pruneRaw(root, expected); err != nil {
		return ExportResult{}, err
	}
	return ExportResult{
		Project: dataset.Project,
		Path:    root,
		Counts:  countsFor(dataset),
	}, nil
}

func rawAttachmentPath(item AttachmentSnapshot) (string, error) {
	name, err := recordName(item.ID)
	if err != nil {
		return "", err
	}
	return path.Join(rawAttachmentsDir, name+"-"+safeFilename(item.Filename)), nil
}

func recordName(id string) (string, error) {
	name := strings.TrimSpace(id)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("%w: invalid record id %q", core.ErrInvalidInput, id)
	}
	return name, nil
}

func recordFilename(id string) (string, error) {
	name, err := recordName(id)
	if err != nil {
		return "", err
	}
	return name + JSONExtension, nil
}

func rawRecordPath(dir, id string) (string, error) {
	name, err := recordFilename(id)
	if err != nil {
		return "", err
	}
	return path.Join(dir, name), nil
}

// checkRawRoot creates a missing destination and refuses a non-empty directory
// that Dyad has not written before.
func checkRawRoot(root string) error {
	info, err := os.Stat(root)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(root, 0o755); err != nil {
			return fmt.Errorf("create raw export directory %s: %w", root, err)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat raw export directory %s: %w", root, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%w: raw destination %s is not a directory", core.ErrInvalidInput, root)
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return fmt.Errorf("read raw export directory %s: %w", root, err)
	}
	if len(entries) == 0 {
		return nil
	}

	file, err := os.Open(filepath.Join(root, rawManifestEntry))
	if err != nil {
		return fmt.Errorf("%w: %s does not contain a Dyad ledger", core.ErrConflict, root)
	}
	defer file.Close()

	var manifest RawManifest
	if err := json.NewDecoder(file).Decode(&manifest); err != nil {
		return fmt.Errorf("%w: %s does not contain a Dyad ledger", core.ErrConflict, root)
	}
	if manifest.Format != RawFormat || manifest.Version != RawVersion {
		return fmt.Errorf("%w: %s holds an unsupported ledger format", core.ErrConflict, root)
	}
	return nil
}

// ensureRawDirs creates the managed subdirectories and refuses a symlinked or
// non-directory entry so a redirect cannot capture writes or pruning.
func ensureRawDirs(root string) error {
	for _, dir := range rawDirectories {
		full := filepath.Join(root, dir)
		info, err := os.Lstat(full)
		if errors.Is(err, fs.ErrNotExist) {
			if err := os.Mkdir(full, 0o755); err != nil {
				return fmt.Errorf("create raw directory %s: %w", full, err)
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("stat raw directory %s: %w", full, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("%w: raw entry %s is not a directory", core.ErrConflict, full)
		}
	}
	return nil
}

func writeRawJSON(root, rel string, value any, expected map[string]struct{}) error {
	return writeRawFile(root, rel, expected, func(w io.Writer) error {
		encoder := json.NewEncoder(w)
		encoder.SetEscapeHTML(false)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(value); err != nil {
			return fmt.Errorf("encode %s: %w", rel, err)
		}
		return nil
	})
}

// writeRawFile writes one file through a temporary file in the same directory.
// An unchanged file is left untouched so a Git commit sees no modification.
func writeRawFile(root, rel string, expected map[string]struct{}, write func(io.Writer) error) error {
	if err := validateRawPath(rel); err != nil {
		return err
	}
	expected[rel] = struct{}{}

	full := filepath.Join(root, filepath.FromSlash(rel))
	dir := filepath.Dir(full)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create raw directory %s: %w", dir, err)
	}

	temp, err := os.CreateTemp(dir, ".dyad-raw-*")
	if err != nil {
		return fmt.Errorf("create raw file for %s: %w", rel, err)
	}
	tempName := temp.Name()
	defer os.Remove(tempName)

	writeErr := write(temp)
	closeErr := temp.Close()
	if writeErr != nil {
		return fmt.Errorf("write raw file %s: %w", rel, writeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close raw file %s: %w", rel, closeErr)
	}
	if err := os.Chmod(tempName, 0o644); err != nil {
		return fmt.Errorf("chmod raw file %s: %w", rel, err)
	}

	same, err := sameContents(tempName, full)
	if err != nil {
		return err
	}
	if same {
		return nil
	}
	if err := os.Rename(tempName, full); err != nil {
		return fmt.Errorf("write raw file %s: %w", rel, err)
	}
	return nil
}

func validateRawPath(rel string) error {
	if rel == "" || filepath.IsAbs(rel) || strings.Contains(rel, `\`) || path.Clean(rel) != rel {
		return fmt.Errorf("%w: invalid raw path %q", core.ErrInvalidInput, rel)
	}
	return nil
}

// sameContents reports whether two files hold identical bytes. A missing
// target is different, not an error.
func sameContents(a, b string) (bool, error) {
	first, err := os.Open(a)
	if err != nil {
		return false, fmt.Errorf("open raw file %s: %w", a, err)
	}
	defer first.Close()

	second, err := os.Open(b)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("open raw file %s: %w", b, err)
	}
	defer second.Close()

	firstBuf := make([]byte, 64<<10)
	secondBuf := make([]byte, 64<<10)
	for {
		firstN, firstErr := io.ReadFull(first, firstBuf)
		secondN, secondErr := io.ReadFull(second, secondBuf)
		if firstN != secondN || !bytes.Equal(firstBuf[:firstN], secondBuf[:secondN]) {
			return false, nil
		}
		firstDone := firstErr == io.EOF || firstErr == io.ErrUnexpectedEOF
		secondDone := secondErr == io.EOF || secondErr == io.ErrUnexpectedEOF
		if firstDone || secondDone {
			return firstDone && secondDone, nil
		}
		if firstErr != nil {
			return false, fmt.Errorf("read raw file %s: %w", a, firstErr)
		}
		if secondErr != nil {
			return false, fmt.Errorf("read raw file %s: %w", b, secondErr)
		}
	}
}

// writeRawAttachment skips a payload whose file size already equals the
// revision's logical size: revisions are immutable per ID.
func (s *Service) writeRawAttachment(
	ctx context.Context,
	item attachment.Attachment,
	root, rel string,
	expected map[string]struct{},
) error {
	if err := validateRawPath(rel); err != nil {
		return err
	}

	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	switch {
	case err == nil:
		if info.Mode().IsRegular() && info.Size() == item.Size {
			expected[rel] = struct{}{}
			return nil
		}
	case errors.Is(err, fs.ErrNotExist):
	default:
		return fmt.Errorf("stat raw attachment %s: %w", rel, err)
	}

	return writeRawFile(root, rel, expected, func(w io.Writer) error {
		if err := s.writeAttachmentContent(ctx, w, item); err != nil {
			return err
		}
		return nil
	})
}

// pruneRaw removes managed entries that are no longer part of the ledger. It
// never recurses and never touches top-level files.
func pruneRaw(root string, expected map[string]struct{}) error {
	for _, dir := range rawDirectories {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read raw directory %s: %w", dir, err)
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			rel := path.Join(dir, entry.Name())
			if _, ok := expected[rel]; ok {
				continue
			}
			if err := os.Remove(filepath.Join(root, dir, entry.Name())); err != nil {
				return fmt.Errorf("prune raw entry %s: %w", rel, err)
			}
		}
	}
	return nil
}
