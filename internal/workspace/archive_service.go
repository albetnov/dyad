package workspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/document"
)

var (
	// ErrArchivePlanStale reports that the workspace changed between the
	// seal/unpack preview and apply; the operator must re-preview.
	ErrArchivePlanStale = errors.New("archive plan is stale")
	// ErrArchiveUnsafe reports a record that cannot be sealed safely.
	ErrArchiveUnsafe = errors.New("archive record cannot be sealed")
)

var archivePackNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// SealOptions selects the tasks a seal plan covers.
type SealOptions struct {
	// ReleaseTag labels the pack (e.g. v1.2.0). When a release document
	// carries this version_tag, only its tasks are eligible; with no such
	// document the tag is a label only and every terminal task is eligible.
	ReleaseTag string
	// AllTerminal seals every terminal task regardless of release.
	AllTerminal bool
}

// SealCandidate is one task selected for sealing, bound by digest.
type SealCandidate struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}

// SealPlan is the digest-bound preview of a sealing operation. Applying a
// plan revalidates every digest before writing anything.
type SealPlan struct {
	Root               string          `json:"root"`
	ReleaseTag         string          `json:"release_tag,omitempty"`
	ReleaseID          string          `json:"release_id,omitempty"`
	AllTerminal        bool            `json:"all_terminal,omitempty"`
	PackFile           string          `json:"pack_file"`
	PackPath           string          `json:"pack_path"`
	PackSHA256         string          `json:"pack_sha256"`
	Candidates         []SealCandidate `json:"candidates"`
	TotalBytes         int64           `json:"total_bytes"`
	ManifestBefore     string          `json:"manifest_digest_before,omitempty"`
	ManifestAfter      string          `json:"manifest_digest_after"`
	Referrers          []string        `json:"referrers,omitempty"`
	packBytes          []byte
	manifestAfterBytes []byte
}

func (p *SealPlan) packIDs() []string {
	ids := make([]string, 0, len(p.Candidates))
	for _, c := range p.Candidates {
		ids = append(ids, c.ID)
	}
	return ids
}

// PlanSeal builds a seal preview without writing. It refuses when the
// workspace is invalid, when no release/all-terminal selector is given,
// when a candidate is sentinel-unsafe, or when the pack name is taken.
func (s *Service) PlanSeal(ctx context.Context, start string, opts SealOptions) (*SealPlan, error) {
	if !opts.AllTerminal && strings.TrimSpace(opts.ReleaseTag) == "" {
		return nil, fmt.Errorf("seal requires --release <tag> or --all-terminal")
	}
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return nil, err
	}
	if !snapshot.Report.Valid {
		for _, diag := range snapshot.Report.Diagnostics {
			if diag.Severity == document.SeverityError {
				return nil, fmt.Errorf("workspace is invalid (%s at %s); fix it before sealing", diag.Code, diag.Path)
			}
		}
		return nil, fmt.Errorf("workspace is invalid; fix it before sealing")
	}
	root := snapshot.Report.Root

	releaseID := ""
	if opts.ReleaseTag != "" {
		for _, doc := range snapshot.Documents {
			if doc.Kind == document.KindRelease && doc.Fields["version_tag"] == opts.ReleaseTag {
				releaseID = doc.ID
				break
			}
		}
	}

	validByPath := make(map[string]SourceFile, len(snapshot.Files))
	for _, file := range snapshot.Files {
		validByPath[file.Path] = file
	}

	plan := &SealPlan{
		Root:        root,
		ReleaseTag:  opts.ReleaseTag,
		ReleaseID:   releaseID,
		AllTerminal: opts.AllTerminal,
	}
	var packBuf bytes.Buffer
	var refs []ArchiveRecordRef
	candidateIDs := make(map[string]bool)
	for _, doc := range snapshot.Documents {
		if doc.Kind != document.KindTask {
			continue
		}
		status, _ := doc.Fields["status"].(string)
		if status != "done" && status != "cancelled" {
			continue
		}
		if releaseID != "" && !opts.AllTerminal {
			if doc.Fields["release_id"] != releaseID {
				continue
			}
		}
		file, ok := validByPath[doc.Path]
		if !ok || !file.Valid {
			continue
		}
		raw, readErr := readRegular(filepath.Join(root, filepath.FromSlash(doc.Path)))
		if readErr != nil {
			return nil, fmt.Errorf("read candidate %s: %w", doc.Path, readErr)
		}
		if digestBytes(raw) != file.Digest {
			return nil, fmt.Errorf("%w: candidate %s changed while planning", ErrArchivePlanStale, doc.Path)
		}
		if archiveRecordUnsafe(raw) {
			return nil, fmt.Errorf("%w: %s contains a dyad:record sentinel line", ErrArchiveUnsafe, doc.Path)
		}
		stored := packSegmentBytes(raw)
		candidate := SealCandidate{ID: doc.ID, Path: doc.Path, Digest: digestBytes(stored), Size: int64(len(stored))}
		plan.Candidates = append(plan.Candidates, candidate)
		plan.TotalBytes += int64(len(stored))
		candidateIDs[doc.ID] = true
		refs = append(refs, ArchiveRecordRef{ID: doc.ID, Name: filepath.Base(filepath.FromSlash(doc.Path)), SHA256: candidate.Digest})
		fmt.Fprintf(&packBuf, "<!-- dyad:record id=%s sha256=%s -->\n", doc.ID, candidate.Digest)
		packBuf.Write(stored)
	}
	if len(plan.Candidates) == 0 {
		return nil, fmt.Errorf("no terminal tasks are eligible to seal")
	}
	sort.Slice(plan.Candidates, func(i, j int) bool { return plan.Candidates[i].ID < plan.Candidates[j].ID })
	// Rebuild the pack in ID order for deterministic bytes.
	sort.Slice(refs, func(i, j int) bool { return refs[i].ID < refs[j].ID })
	byIDraw := make(map[string][]byte, len(plan.Candidates))
	for _, doc := range snapshot.Documents {
		if !candidateIDs[doc.ID] {
			continue
		}
		raw, readErr := readRegular(filepath.Join(root, filepath.FromSlash(doc.Path)))
		if readErr != nil {
			return nil, fmt.Errorf("read candidate %s: %w", doc.Path, readErr)
		}
		byIDraw[doc.ID] = packSegmentBytes(raw)
	}
	packBuf.Reset()
	for _, ref := range refs {
		fmt.Fprintf(&packBuf, "<!-- dyad:record id=%s sha256=%s -->\n", ref.ID, ref.SHA256)
		packBuf.Write(byIDraw[ref.ID])
	}
	plan.packBytes = packBuf.Bytes()
	plan.PackSHA256 = digestBytes(plan.packBytes)

	packName := opts.ReleaseTag
	if packName == "" {
		packName = s.now().UTC().Format("2006-01")
	}
	packName = strings.TrimSuffix(packName, ".md")
	if !archivePackNamePattern.MatchString(packName) {
		return nil, fmt.Errorf("invalid pack name %q: use letters, digits, '.', '_' and '-'", packName)
	}
	plan.PackFile = packName + ".md"
	plan.PackPath = archiveDirRel + "/" + plan.PackFile
	if _, err := os.Lstat(filepath.Join(root, ".dyad", "archive", plan.PackFile)); err == nil {
		return nil, fmt.Errorf("archive pack %s already exists", plan.PackPath)
	}

	// Referrers: hot tasks outside the candidate set that reference one.
	plan.Referrers = archiveReferrers(snapshot.Documents, candidateIDs)

	manifestRaw, manifestBefore, afterBytes, afterDigest, err := s.nextManifestBytes(root, ArchivePackEntry{
		File:        plan.PackFile,
		ReleaseTag:  opts.ReleaseTag,
		ReleaseID:   releaseID,
		SealedAt:    s.now().UTC().Format(time.RFC3339),
		RecordCount: len(refs),
		SHA256:      plan.PackSHA256,
		Records:     refs,
	}, true)
	if err != nil {
		return nil, err
	}
	_ = manifestRaw
	plan.ManifestBefore = manifestBefore
	plan.ManifestAfter = afterDigest
	plan.manifestAfterBytes = afterBytes
	return plan, nil
}

func archiveReferrers(docs []document.Document, candidateIDs map[string]bool) []string {
	seen := make(map[string]bool)
	var referrers []string
	for _, doc := range docs {
		if candidateIDs[doc.ID] {
			continue
		}
		references := stringValues(doc.Fields["depends_on"])
		if parent, _ := doc.Fields["parent_id"].(string); parent != "" {
			references = append(references, parent)
		}
		for _, target := range references {
			if candidateIDs[target] && !seen[doc.ID] {
				seen[doc.ID] = true
				referrers = append(referrers, doc.ID)
			}
		}
	}
	sort.Strings(referrers)
	return referrers
}

// nextManifestBytes loads the current archive manifest (if any) and returns
// the digest before, the rendered after bytes, and its digest. When append
// is true the entry is appended; otherwise an existing entry is replaced by
// file name (or dropped when entry.File is set and Records replaced via
// replaceEntry — see ApplyUnpack's dedicated path).
func (s *Service) nextManifestBytes(root string, entry ArchivePackEntry, appendEntry bool) (beforeRaw []byte, beforeDigest string, afterBytes []byte, afterDigest string, err error) {
	return s.manifestTransition(root, func(manifest ArchiveManifest) ArchiveManifest {
		if appendEntry {
			manifest.Packs = append(manifest.Packs, entry)
		}
		return manifest
	})
}

func (s *Service) manifestTransition(root string, mutate func(ArchiveManifest) ArchiveManifest) (beforeRaw []byte, beforeDigest string, afterBytes []byte, afterDigest string, err error) {
	manifestPath := filepath.Join(root, ".dyad", "archive", archiveManifestName)
	beforeRaw, readErr := readRegular(manifestPath)
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return nil, "", nil, "", fmt.Errorf("read archive manifest: %w", readErr)
	}
	var manifest ArchiveManifest
	if readErr == nil {
		beforeDigest = digestBytes(beforeRaw)
		parsed, diags := parseArchiveManifest(beforeRaw)
		if hasErrors(diags) {
			return nil, "", nil, "", fmt.Errorf("archive manifest is invalid: %s", diags[0].Code)
		}
		manifest = parsed
	}
	afterBytes = marshalArchiveManifest(mutate(manifest))
	return beforeRaw, beforeDigest, afterBytes, digestBytes(afterBytes), nil
}

// ApplySeal executes a previously previewed seal plan after revalidating
// every candidate digest. It writes the pack, then the manifest, then
// deletes the hot files; a failure mid-way leaves validation-detectable
// duplicate state rather than guessing at a rollback.
func (s *Service) ApplySeal(ctx context.Context, start string, plan *SealPlan) (*SealPlan, error) {
	current, err := s.PlanSeal(ctx, start, SealOptions{ReleaseTag: plan.ReleaseTag, AllTerminal: plan.AllTerminal})
	if err != nil {
		return nil, err
	}
	if err := compareSealPlans(plan, current); err != nil {
		return nil, err
	}
	root := current.Root
	if err := ensureArchiveDir(root); err != nil {
		return nil, err
	}
	packAbs := filepath.Join(root, filepath.FromSlash(current.PackPath))
	if err := writeNewFile(packAbs, current.packBytes); err != nil {
		return nil, fmt.Errorf("write archive pack: %w", err)
	}
	if err := s.writeManifest(root, current.ManifestBefore, current.manifestAfterBytes); err != nil {
		return nil, fmt.Errorf("write archive manifest: %w", err)
	}
	for _, candidate := range current.Candidates {
		abs := filepath.Join(root, filepath.FromSlash(candidate.Path))
		raw, readErr := readRegular(abs)
		if readErr != nil {
			return nil, fmt.Errorf("recheck candidate %s before sealing: %w", candidate.Path, readErr)
		}
		if digestBytes(packSegmentBytes(raw)) != candidate.Digest {
			return nil, fmt.Errorf("%w: candidate %s changed during apply", ErrArchivePlanStale, candidate.Path)
		}
		if err := os.Remove(abs); err != nil {
			return nil, fmt.Errorf("remove sealed hot file %s: %w", candidate.Path, err)
		}
	}
	if err := syncDirectory(filepath.Join(root, ".dyad", "tasks")); err != nil {
		return nil, fmt.Errorf("sync tasks directory: %w", err)
	}
	return current, nil
}

func compareSealPlans(planned, current *SealPlan) error {
	if planned.PackPath != current.PackPath || planned.PackSHA256 != current.PackSHA256 || planned.ManifestAfter != current.ManifestAfter {
		return fmt.Errorf("%w: pack or manifest changed since preview; re-run the preview", ErrArchivePlanStale)
	}
	if len(planned.Candidates) != len(current.Candidates) {
		return fmt.Errorf("%w: candidate set changed since preview; re-run the preview", ErrArchivePlanStale)
	}
	for i := range planned.Candidates {
		if planned.Candidates[i] != current.Candidates[i] {
			return fmt.Errorf("%w: candidate %s changed since preview; re-run the preview", ErrArchivePlanStale, planned.Candidates[i].ID)
		}
	}
	return nil
}

func ensureArchiveDir(root string) error {
	dir := filepath.Join(root, ".dyad")
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("inspect .dyad directory: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%w: .dyad must be a real directory", ErrManagedPath)
	}
	archiveDir := filepath.Join(dir, "archive")
	if info, err := os.Lstat(archiveDir); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("%w: .dyad/archive must be a real directory", ErrManagedPath)
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect archive directory: %w", err)
	}
	if err := os.Mkdir(archiveDir, 0o755); err != nil {
		return fmt.Errorf("create archive directory: %w", err)
	}
	return syncDirectory(dir)
}

func (s *Service) writeManifest(root, expectedBefore string, after []byte) error {
	manifestPath := filepath.Join(root, ".dyad", "archive", archiveManifestName)
	if expectedBefore == "" {
		return writeNewFile(manifestPath, after)
	}
	_, err := writeGuardedFile(context.Background(), manifestPath, expectedBefore, after, "archive manifest", ".dyad-archive-manifest-*")
	return err
}

// writeNewFile creates a regular file atomically (same-directory temp,
// sync, rename, directory sync) and refuses to overwrite an existing path.
func writeNewFile(path string, contents []byte) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("%s already exists", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect %s: %w", path, err)
	}
	dir := filepath.Dir(path)
	temporary, err := os.CreateTemp(dir, ".dyad-archive-write-*")
	if err != nil {
		return fmt.Errorf("create temporary file in %s: %w", dir, err)
	}
	tempPath := temporary.Name()
	defer os.Remove(tempPath)
	if _, err := temporary.Write(contents); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("sync %s: %w", path, err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("rename into place %s: %w", path, err)
	}
	return syncDirectory(dir)
}

// UnpackPlan is the digest-bound preview of removing one sealed record.
type UnpackPlan struct {
	Root               string `json:"root"`
	ID                 string `json:"id"`
	PackPath           string `json:"pack_path"`
	PackFile           string `json:"pack_file"`
	DestinationPath    string `json:"destination_path"`
	SegmentDigest      string `json:"segment_digest"`
	PackDigestBefore   string `json:"pack_digest_before"`
	PackDigestAfter    string `json:"pack_digest_after,omitempty"`
	ManifestBefore     string `json:"manifest_digest_before,omitempty"`
	ManifestAfter      string `json:"manifest_digest_after"`
	segmentBytes       []byte
	remainingPackBytes []byte
	manifestAfterBytes []byte
	removePack         bool
}

// PlanUnarchive builds an unpack preview for one sealed task ID without
// writing. It verifies pack and record digests against the manifest.
func (s *Service) PlanUnarchive(ctx context.Context, start, id string) (*UnpackPlan, error) {
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return nil, err
	}
	root := snapshot.Report.Root
	var record *SealedRecord
	for i := range snapshot.Sealed {
		if snapshot.Sealed[i].ID == id {
			record = &snapshot.Sealed[i]
			break
		}
	}
	if record == nil {
		return nil, fmt.Errorf("sealed task %s not found", id)
	}
	if !record.Valid {
		return nil, ErrArchiveUnsafe
	}
	if record.Name == "" || strings.Contains(record.Name, "/") || strings.Contains(record.Name, "\\") {
		return nil, fmt.Errorf("%w: sealed record %s has no usable original filename in the manifest", ErrArchiveUnsafe, id)
	}
	packRaw, err := readRegular(filepath.Join(root, filepath.FromSlash(record.PackPath)))
	if err != nil {
		return nil, fmt.Errorf("read archive pack: %w", err)
	}
	segStart := record.SentinelOffset
	segEnd := record.Offset + record.Length
	if segStart < 0 || segEnd > int64(len(packRaw)) || segStart > segEnd {
		return nil, fmt.Errorf("%w: sealed record offsets are inconsistent", ErrArchiveUnsafe)
	}
	segment := packRaw[record.Offset:segEnd]
	if digestBytes(segment) != record.Digest {
		return nil, fmt.Errorf("%w: sealed record digest mismatch", ErrArchivePlanStale)
	}
	remaining := make([]byte, 0, int64(len(packRaw))-(segEnd-segStart))
	remaining = append(remaining, packRaw[:segStart]...)
	remaining = append(remaining, packRaw[segEnd:]...)

	plan := &UnpackPlan{
		Root:               root,
		ID:                 id,
		PackPath:           record.PackPath,
		PackFile:           record.PackFile,
		DestinationPath:    ".dyad/tasks/" + record.Name,
		SegmentDigest:      record.Digest,
		PackDigestBefore:   digestBytes(packRaw),
		segmentBytes:       append([]byte(nil), segment...),
		remainingPackBytes: remaining,
		removePack:         len(bytes.TrimSpace(remaining)) == 0,
	}
	if !plan.removePack {
		plan.PackDigestAfter = digestBytes(remaining)
	}
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(plan.DestinationPath))); err == nil {
		return nil, fmt.Errorf("destination %s already exists", plan.DestinationPath)
	}
	_, beforeDigest, afterBytes, afterDigest, err := s.manifestTransition(root, func(manifest ArchiveManifest) ArchiveManifest {
		keptPacks := manifest.Packs[:0]
		for _, pack := range manifest.Packs {
			if pack.File != record.PackFile {
				keptPacks = append(keptPacks, pack)
				continue
			}
			var kept []ArchiveRecordRef
			for _, ref := range pack.Records {
				if ref.ID != id {
					kept = append(kept, ref)
				}
			}
			if len(kept) == 0 {
				continue // emptied pack entry is dropped below with the file
			}
			pack.Records = kept
			pack.RecordCount = len(kept)
			pack.SHA256 = plan.PackDigestAfter
			keptPacks = append(keptPacks, pack)
		}
		manifest.Packs = keptPacks
		return manifest
	})
	if err != nil {
		return nil, err
	}
	plan.ManifestBefore = beforeDigest
	plan.ManifestAfter = afterDigest
	plan.manifestAfterBytes = afterBytes
	return plan, nil
}

// ApplyUnarchive executes a previewed unpack after revalidating digests:
// write the hot file, rewrite or remove the pack, then update the manifest.
func (s *Service) ApplyUnarchive(ctx context.Context, start string, plan *UnpackPlan) (*UnpackPlan, error) {
	current, err := s.PlanUnarchive(ctx, start, plan.ID)
	if err != nil {
		return nil, err
	}
	if current.PackDigestBefore != plan.PackDigestBefore || current.SegmentDigest != plan.SegmentDigest || current.ManifestAfter != plan.ManifestAfter {
		return nil, fmt.Errorf("%w: archive changed since preview; re-run the preview", ErrArchivePlanStale)
	}
	root := current.Root
	destAbs := filepath.Join(root, filepath.FromSlash(current.DestinationPath))
	tasksDir := filepath.Join(root, ".dyad", "tasks")
	if _, err := os.Lstat(tasksDir); errors.Is(err, os.ErrNotExist) {
		if err := os.Mkdir(tasksDir, 0o755); err != nil {
			return nil, fmt.Errorf("create tasks directory: %w", err)
		}
	}
	if err := writeNewFile(destAbs, current.segmentBytes); err != nil {
		return nil, fmt.Errorf("restore hot task file: %w", err)
	}
	packAbs := filepath.Join(root, filepath.FromSlash(current.PackPath))
	if current.removePack {
		raw, readErr := readRegular(packAbs)
		if readErr != nil {
			return nil, fmt.Errorf("recheck archive pack: %w", readErr)
		}
		if digestBytes(raw) != current.PackDigestBefore {
			return nil, fmt.Errorf("%w: archive pack changed during apply", ErrArchivePlanStale)
		}
		if err := os.Remove(packAbs); err != nil {
			return nil, fmt.Errorf("remove emptied archive pack: %w", err)
		}
	} else {
		if _, err := writeGuardedFile(ctx, packAbs, current.PackDigestBefore, current.remainingPackBytes, "archive pack", ".dyad-archive-pack-*"); err != nil {
			return nil, fmt.Errorf("rewrite archive pack: %w", err)
		}
	}
	if err := s.writeManifest(root, current.ManifestBefore, current.manifestAfterBytes); err != nil {
		return nil, fmt.Errorf("write archive manifest: %w", err)
	}
	return current, nil
}

// ReadSealedRecord returns the parsed document and record metadata for one
// sealed task ID from the current checkout.
func (s *Service) ReadSealedRecord(ctx context.Context, start, id string) (document.Document, SealedRecord, error) {
	snapshot, err := s.Read(ctx, start)
	if err != nil {
		return document.Document{}, SealedRecord{}, err
	}
	for _, doc := range snapshot.SealedDocuments {
		if doc.ID == id {
			for _, record := range snapshot.Sealed {
				if record.ID == id {
					return doc, record, nil
				}
			}
			return doc, SealedRecord{ID: id}, nil
		}
	}
	return document.Document{}, SealedRecord{}, fmt.Errorf("sealed task %s not found", id)
}
