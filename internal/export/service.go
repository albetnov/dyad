package export

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/core"
)

// AttachmentReader reconstructs stored attachment bytes, including delta
// revisions.
type AttachmentReader interface {
	Read(ctx context.Context, input attachment.ReadInput) (attachment.Content, error)
}

// Service implements snapshot export, inspection, and import.
type Service struct {
	repo           Repository
	contents       AttachmentReader
	clock          core.Clock
	attachmentsDir string
}

// NewService constructs an export service. attachmentsDir is the local central
// attachment root that imported files are re-anchored into and contents
// materializes delta revisions for export.
func NewService(repo Repository, contents AttachmentReader, clock core.Clock, attachmentsDir string) *Service {
	if clock == nil {
		clock = core.SystemClock{}
	}
	return &Service{repo: repo, contents: contents, clock: clock, attachmentsDir: attachmentsDir}
}

// Export writes a project snapshot. A .dyadpack archive carries attachment
// payloads; a JSON export carries the graph only.
func (s *Service) Export(ctx context.Context, input ExportInput) (ExportResult, error) {
	if !input.ProjectID.Valid() {
		return ExportResult{}, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	if input.Raw {
		if input.JSON {
			return ExportResult{}, fmt.Errorf("%w: raw export cannot be JSON", core.ErrInvalidInput)
		}
		return s.exportRaw(ctx, input)
	}
	if input.Writer == nil {
		return ExportResult{}, fmt.Errorf("%w: export destination is required", core.ErrInvalidInput)
	}

	dataset, err := s.repo.Load(ctx, input.ProjectID)
	if err != nil {
		return ExportResult{}, fmt.Errorf("load project %s: %w", input.ProjectID, err)
	}

	snapshot := snapshotFromDataset(dataset, s.clock.Now())
	var files map[core.AttachmentID]string
	if !input.JSON {
		files = make(map[core.AttachmentID]string, len(snapshot.Attachments))
		for index := range snapshot.Attachments {
			name := archiveAttachmentPath(snapshot.Attachments[index])
			snapshot.Attachments[index].File = name
			id, err := core.ParseAttachmentID(snapshot.Attachments[index].ID)
			if err != nil {
				return ExportResult{}, fmt.Errorf("snapshot attachment id: %w", err)
			}
			files[id] = name
		}
	}
	if err := s.writeSnapshot(ctx, input.Writer, snapshot, dataset, files); err != nil {
		return ExportResult{}, err
	}

	return ExportResult{
		Project: dataset.Project,
		Counts:  countsFor(dataset),
	}, nil
}

// Inspect reads a snapshot's header without applying it.
func (s *Service) Inspect(_ context.Context, path string) (SnapshotInfo, error) {
	snapshot, source, err := readSnapshotFile(path)
	if err != nil {
		return SnapshotInfo{}, err
	}
	defer source.Close()

	if err := validateHeader(snapshot); err != nil {
		return SnapshotInfo{}, err
	}
	return SnapshotInfo{
		ProjectName: snapshot.Project.Name,
		ExportedAt:  snapshot.ExportedAt,
		Counts: Counts{
			Releases:    len(snapshot.Releases),
			Decisions:   len(snapshot.Decisions),
			Tasks:       len(snapshot.Tasks),
			Questions:   len(snapshot.Questions),
			Attachments: len(snapshot.Attachments),
		},
	}, nil
}

// Import applies a snapshot to the target project with the selected conflict
// strategy. Files are copied into the central attachment store before the
// database transaction and removed again when it fails.
func (s *Service) Import(ctx context.Context, input ImportInput) (ImportResult, error) {
	if !input.ProjectID.Valid() {
		return ImportResult{}, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	strategy := input.Strategy
	if strategy == "" {
		strategy = StrategyUpsert
	}
	if !strategy.Valid() {
		return ImportResult{}, fmt.Errorf("%w: invalid import strategy %q", core.ErrInvalidInput, input.Strategy)
	}
	if strings.TrimSpace(input.Path) == "" {
		return ImportResult{}, fmt.Errorf("%w: snapshot path is required", core.ErrInvalidInput)
	}

	snapshot, source, err := readSnapshotFile(input.Path)
	if err != nil {
		return ImportResult{}, err
	}
	defer source.Close()

	if err := validateHeader(snapshot); err != nil {
		return ImportResult{}, err
	}

	parsed, err := parseSnapshot(snapshot, source)
	if err != nil {
		return ImportResult{}, err
	}

	inventory, err := s.repo.Inventory(ctx, input.ProjectID)
	if err != nil {
		return ImportResult{}, fmt.Errorf("inventory records: %w", err)
	}
	current, err := s.repo.Load(ctx, input.ProjectID)
	if err != nil {
		return ImportResult{}, fmt.Errorf("load target project %s: %w", input.ProjectID, err)
	}

	plan, err := buildPlan(parsed, inventory, input.ProjectID, strategy)
	if err != nil {
		return ImportResult{}, err
	}

	createdFiles, err := s.copyAttachments(parsed, &plan)
	if err != nil {
		removeFiles(createdFiles)
		return ImportResult{}, err
	}

	if err := s.repo.Apply(ctx, plan.Plan); err != nil {
		removeFiles(createdFiles)
		return ImportResult{}, fmt.Errorf("apply snapshot: %w", err)
	}

	removeFiles(oldAttachmentFiles(current, plan.Plan, strategy))

	result := ImportResult{
		Project:     current.Project,
		Strategy:    strategy,
		Attachments: len(createdFiles),
	}
	if plan.ProjectDescription != nil {
		result.Project.Description = *plan.ProjectDescription
	}
	countActions(plan.Plan, &result)
	if strategy == StrategyOverwrite {
		result.Deleted = len(current.Releases) + len(current.Decisions) + len(current.Tasks) +
			len(current.Questions) + len(current.Attachments)
	}
	return result, nil
}

// importPlan carries the persistence plan plus the archive entry for each
// attachment record, aligned by index.
type importPlan struct {
	Plan
	attachmentFiles []string
}

func (s *Service) copyAttachments(parsed *parsedSnapshot, plan *importPlan) ([]string, error) {
	if strings.TrimSpace(s.attachmentsDir) == "" && len(plan.Attachments) > 0 {
		return nil, fmt.Errorf("attachment directory is not configured")
	}

	projectDir := filepath.Join(s.attachmentsDir, fmt.Sprintf("proj_%d", int64(plan.ProjectID)))
	created := make([]string, 0, len(plan.Attachments))
	for index := range plan.Attachments {
		record := &plan.Attachments[index]
		if record.Action == ActionSkip {
			continue
		}
		entry := plan.attachmentFiles[index]
		if entry == "" {
			removeFiles(created)
			return nil, fmt.Errorf(
				"%w: attachment %s has no payload; import the .dyadpack archive instead of JSON",
				core.ErrInvalidInput,
				parsed.attachments[index].ID,
			)
		}

		source, err := parsed.source.Open(entry)
		if err != nil {
			removeFiles(created)
			return nil, fmt.Errorf("open attachment %s: %w", entry, err)
		}
		stored, size, storeErr := attachment.StoreFile(projectDir, record.Value.Filename, source)
		closeErr := source.Close()
		if storeErr != nil {
			removeFiles(created)
			return nil, storeErr
		}
		if closeErr != nil {
			_ = os.Remove(stored)
			removeFiles(created)
			return nil, fmt.Errorf("close attachment %s: %w", entry, closeErr)
		}

		indexedText, err := attachment.IndexedText(record.Value.Filename, stored)
		if err != nil {
			_ = os.Remove(stored)
			removeFiles(created)
			return nil, err
		}

		record.Value.Path = stored
		record.Value.Size = size
		if strings.TrimSpace(record.Value.MediaType) == "" {
			record.Value.MediaType = attachment.MediaType(record.Value.Filename)
		}
		record.IndexedText = indexedText
		created = append(created, stored)
	}
	return created, nil
}

func countActions(plan Plan, result *ImportResult) {
	for _, record := range plan.Releases {
		switch record.Action {
		case ActionInsert:
			result.Created++
		case ActionUpdate:
			result.Updated++
		case ActionSkip:
			result.Skipped++
		}
	}
	for _, record := range plan.Decisions {
		switch record.Action {
		case ActionInsert:
			result.Created++
		case ActionUpdate:
			result.Updated++
		case ActionSkip:
			result.Skipped++
		}
	}
	for _, record := range plan.Tasks {
		switch record.Action {
		case ActionInsert:
			result.Created++
		case ActionUpdate:
			result.Updated++
		case ActionSkip:
			result.Skipped++
		}
	}
	for _, record := range plan.Questions {
		switch record.Action {
		case ActionInsert:
			result.Created++
		case ActionUpdate:
			result.Updated++
		case ActionSkip:
			result.Skipped++
		}
	}
	for _, record := range plan.Attachments {
		switch record.Action {
		case ActionInsert:
			result.Created++
		case ActionUpdate:
			result.Updated++
		case ActionSkip:
			result.Skipped++
		}
	}
}

func oldAttachmentFiles(current Dataset, plan Plan, strategy Strategy) []string {
	if strategy == StrategyOverwrite {
		files := make([]string, 0, len(current.Attachments))
		for _, item := range current.Attachments {
			files = append(files, item.Path)
		}
		return files
	}

	existing := make(map[core.AttachmentID]string, len(current.Attachments))
	for _, item := range current.Attachments {
		existing[item.ID] = item.Path
	}
	files := make([]string, 0, len(plan.Attachments))
	for _, record := range plan.Attachments {
		if record.Action == ActionUpdate {
			files = append(files, existing[record.Value.ID])
		}
	}
	return files
}

func removeFiles(paths []string) {
	for _, path := range paths {
		if strings.TrimSpace(path) == "" {
			continue
		}
		_ = os.Remove(path)
	}
}

// writeAttachmentContent copies one attachment revision to w, materializing a
// delta revision through the configured content reader.
func (s *Service) writeAttachmentContent(ctx context.Context, w io.Writer, item attachment.Attachment) error {
	if strings.TrimSpace(item.Path) == "" {
		return fmt.Errorf("attachment %s has no stored path", item.ID)
	}

	if item.IsDelta() {
		if s.contents == nil {
			return fmt.Errorf("attachment %s is a delta and no content reader is configured", item.ID)
		}
		content, err := s.contents.Read(ctx, attachment.ReadInput{ID: item.ID, Limit: attachment.MaxReadLimit})
		if err != nil {
			return fmt.Errorf("read attachment %s: %w", item.ID, err)
		}
		if content.Truncated {
			return fmt.Errorf("attachment %s exceeds the export size limit", item.ID)
		}
		if _, err := w.Write(content.Data); err != nil {
			return fmt.Errorf("write attachment %s: %w", item.ID, err)
		}
		return nil
	}

	file, err := os.Open(item.Path)
	if err != nil {
		return fmt.Errorf("open attachment %s: %w", item.ID, err)
	}
	if _, err := io.Copy(w, file); err != nil {
		_ = file.Close()
		return fmt.Errorf("write attachment %s: %w", item.ID, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close attachment %s: %w", item.ID, err)
	}
	return nil
}

func (s *Service) writeSnapshot(
	ctx context.Context,
	w io.Writer,
	snapshot Snapshot,
	dataset Dataset,
	files map[core.AttachmentID]string,
) error {
	if files == nil {
		encoder := json.NewEncoder(w)
		encoder.SetEscapeHTML(false)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(snapshot); err != nil {
			return fmt.Errorf("encode snapshot: %w", err)
		}
		return nil
	}

	archive := zip.NewWriter(w)
	entry, err := archive.CreateHeader(&zip.FileHeader{
		Name:     snapshotEntry,
		Method:   zip.Deflate,
		Modified: snapshot.ExportedAt,
	})
	if err != nil {
		return fmt.Errorf("create snapshot entry: %w", err)
	}
	encoder := json.NewEncoder(entry)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(snapshot); err != nil {
		return fmt.Errorf("encode snapshot: %w", err)
	}

	for _, item := range dataset.Attachments {
		if strings.TrimSpace(item.Path) == "" {
			return fmt.Errorf("attachment %s has no stored path", item.ID)
		}
		name, ok := files[item.ID]
		if !ok {
			return fmt.Errorf("attachment %s has no archive entry", item.ID)
		}
		header := &zip.FileHeader{
			Name:     name,
			Method:   zip.Deflate,
			Modified: item.CreatedAt,
		}
		target, err := archive.CreateHeader(header)
		if err != nil {
			return fmt.Errorf("create attachment entry %s: %w", header.Name, err)
		}
		if err := s.writeAttachmentContent(ctx, target, item); err != nil {
			return err
		}
	}
	if err := archive.Close(); err != nil {
		return fmt.Errorf("close snapshot archive: %w", err)
	}
	return nil
}

func archiveAttachmentPath(item AttachmentSnapshot) string {
	return attachmentsEntry + item.ID + "-" + safeFilename(item.Filename)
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

// snapshotSource provides access to the snapshot payloads in an archive or a
// plain JSON file.
type snapshotSource struct {
	open  func(name string) (io.ReadCloser, error)
	close func() error
}

// Open returns a reader for an archive entry.
func (s snapshotSource) Open(name string) (io.ReadCloser, error) {
	if s.open == nil {
		return nil, fmt.Errorf("%w: snapshot has no attachment payloads", core.ErrInvalidInput)
	}
	return s.open(name)
}

// Close releases the underlying file.
func (s snapshotSource) Close() error {
	if s.close == nil {
		return nil
	}
	return s.close()
}

func readSnapshotFile(path string) (Snapshot, snapshotSource, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return Snapshot{}, snapshotSource{}, fmt.Errorf("%w: snapshot path is required", core.ErrInvalidInput)
	}

	if strings.EqualFold(filepath.Ext(path), JSONExtension) {
		file, err := os.Open(path)
		if err != nil {
			return Snapshot{}, snapshotSource{}, fmt.Errorf("open snapshot %s: %w", path, err)
		}
		defer file.Close()

		var snapshot Snapshot
		decoder := json.NewDecoder(file)
		if err := decoder.Decode(&snapshot); err != nil {
			return Snapshot{}, snapshotSource{}, fmt.Errorf("decode snapshot %s: %w", path, err)
		}
		return snapshot, snapshotSource{close: func() error { return nil }}, nil
	}

	archive, err := zip.OpenReader(path)
	if err != nil {
		return Snapshot{}, snapshotSource{}, fmt.Errorf("open snapshot %s: %w", path, err)
	}

	source := snapshotSource{
		close: archive.Close,
		open: func(name string) (io.ReadCloser, error) {
			for _, file := range archive.File {
				if file.Name == name {
					return file.Open()
				}
			}
			return nil, fmt.Errorf("%w: snapshot entry %s is missing", core.ErrInvalidInput, name)
		},
	}

	for _, file := range archive.File {
		if file.Name != snapshotEntry {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			_ = archive.Close()
			return Snapshot{}, snapshotSource{}, fmt.Errorf("open snapshot entry: %w", err)
		}
		var snapshot Snapshot
		decodeErr := json.NewDecoder(reader).Decode(&snapshot)
		closeErr := reader.Close()
		if decodeErr != nil {
			_ = archive.Close()
			return Snapshot{}, snapshotSource{}, fmt.Errorf("decode snapshot: %w", decodeErr)
		}
		if closeErr != nil {
			_ = archive.Close()
			return Snapshot{}, snapshotSource{}, fmt.Errorf("close snapshot entry: %w", closeErr)
		}
		return snapshot, source, nil
	}

	_ = archive.Close()
	return Snapshot{}, snapshotSource{}, fmt.Errorf("%w: snapshot contains no %s", core.ErrInvalidInput, snapshotEntry)
}
