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
	"strconv"
	"strings"

	"github.com/albetnov/dyad/internal/document"
	"github.com/google/uuid"
)

const (
	archiveDirRel       = ".dyad/archive"
	archiveManifestRel  = ".dyad/archive/manifest.yaml"
	archiveManifestName = "manifest.yaml"
	archiveSchema       = "dyad/archive-manifest@1"
)

var archiveSentinelPattern = regexp.MustCompile(`^<!-- dyad:record id=([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}) sha256=([0-9a-f]{64}) -->$`)

// SealedRecord locates one sealed task record inside an archive pack. The
// disposable index and context resolution use it to find a record without
// parsing every pack body; the record bytes themselves live in the pack.
type SealedRecord struct {
	ID             string `json:"id"`
	PackPath       string `json:"pack_path"`
	PackFile       string `json:"pack_file"`
	Name           string `json:"name,omitempty"`
	Digest         string `json:"digest"`
	Offset         int64  `json:"offset"`
	SentinelOffset int64  `json:"sentinel_offset"`
	Length         int64  `json:"length"`
	Valid          bool   `json:"valid"`
}

// ArchiveRecordRef is one manifest entry for a sealed record: its stable ID,
// the original hot filename (for deterministic unpacking), and the digest of
// the stored record bytes.
type ArchiveRecordRef struct {
	ID     string
	Name   string
	SHA256 string
}

// ArchivePackEntry registers one pack file in the archive manifest.
type ArchivePackEntry struct {
	File        string
	ReleaseTag  string
	ReleaseID   string
	SealedAt    string
	RecordCount int
	SHA256      string
	Records     []ArchiveRecordRef
}

// ArchiveManifest is the tracked registry of sealed packs
// (.dyad/archive/manifest.yaml, schema dyad/archive-manifest@1).
type ArchiveManifest struct {
	Packs []ArchivePackEntry
}

type archiveSegment struct {
	id             string
	sentinelDigest string
	sentinelOffset int64
	offset         int64
	content        []byte
	contentLine    int // 1-based pack line of the first content line
}

// parsePackSegments splits pack bytes into sealed record segments. Content
// before the first sentinel, other than blank lines, is an error.
func parsePackSegments(rel string, raw []byte) ([]archiveSegment, []document.Diagnostic) {
	var segments []archiveSegment
	var diagnostics []document.Diagnostic
	var current *archiveSegment
	lineStart := int64(0)
	lineNumber := 1
	flush := func(end int64) {
		if current == nil {
			return
		}
		current.content = raw[current.offset:end]
		segments = append(segments, *current)
		current = nil
	}
	for lineStart <= int64(len(raw)) {
		lineEnd := int64(len(raw))
		if idx := bytes.IndexByte(raw[lineStart:], '\n'); idx >= 0 {
			lineEnd = lineStart + int64(idx)
		}
		line := bytes.TrimSuffix(raw[lineStart:lineEnd], []byte{'\r'})
		if match := archiveSentinelPattern.FindSubmatch(line); match != nil {
			flush(lineStart)
			contentOffset := lineEnd + 1
			if contentOffset > int64(len(raw)) {
				contentOffset = int64(len(raw))
			}
			current = &archiveSegment{
				id:             string(match[1]),
				sentinelDigest: string(match[2]),
				sentinelOffset: lineStart,
				offset:         contentOffset,
				contentLine:    lineNumber + 1,
			}
		} else if current == nil && len(bytes.TrimSpace(line)) > 0 {
			diagnostics = append(diagnostics, document.Diagnostic{
				Code: "archive_pack_invalid", Severity: document.SeverityError, Path: rel, Line: lineNumber,
				Message:     "archive pack content appears before the first dyad:record sentinel",
				Remediation: "Restore the pack from Git or re-seal its records with `dyad task archive`.",
			})
		}
		if lineEnd >= int64(len(raw)) {
			break
		}
		lineStart = lineEnd + 1
		lineNumber++
	}
	flush(int64(len(raw)))
	return segments, diagnostics
}

// packSegmentBytes returns the stored bytes for one record built at seal
// time: the original file bytes, with a trailing newline appended when the
// source lacked one so the next sentinel starts on its own line.
func packSegmentBytes(raw []byte) []byte {
	if len(raw) == 0 || raw[len(raw)-1] == '\n' {
		return append([]byte(nil), raw...)
	}
	return append(append([]byte(nil), raw...), '\n')
}

func archiveRecordUnsafe(raw []byte) bool {
	for len(raw) > 0 {
		line := raw
		if idx := bytes.IndexByte(raw, '\n'); idx >= 0 {
			line = raw[:idx]
			raw = raw[idx+1:]
		} else {
			raw = nil
		}
		line = bytes.TrimSuffix(line, []byte{'\r'})
		if archiveSentinelPattern.Match(line) {
			return true
		}
	}
	return false
}

func archiveDiag(code, path, message, remediation string) document.Diagnostic {
	return document.Diagnostic{Code: code, Severity: document.SeverityError, Path: path, Message: message, Remediation: remediation}
}

func parseArchiveManifest(raw []byte) (ArchiveManifest, []document.Diagnostic) {
	var manifest ArchiveManifest
	fields, _, diagnostics := document.ParseYAMLMapping(archiveManifestRel, raw)
	if hasErrors(diagnostics) {
		return manifest, diagnostics
	}
	bad := func(message string) (ArchiveManifest, []document.Diagnostic) {
		return ArchiveManifest{}, append(diagnostics, archiveDiag("archive_manifest_invalid", archiveManifestRel, message, "Restore .dyad/archive/manifest.yaml from Git or repair it to schema dyad/archive-manifest@1."))
	}
	if fields["schema"] != archiveSchema {
		return bad(fmt.Sprintf("unsupported archive manifest schema %q", fields["schema"]))
	}
	rawPacks, ok := fields["packs"].([]any)
	if !ok {
		if _, present := fields["packs"]; present {
			return bad("archive manifest packs must be a list")
		}
		rawPacks = nil
	}
	seenFiles := make(map[string]bool)
	seenIDs := make(map[string]bool)
	for _, rawPack := range rawPacks {
		packMap, ok := rawPack.(map[string]any)
		if !ok {
			return bad("archive manifest pack entries must be mappings")
		}
		entry := ArchivePackEntry{
			ReleaseTag: stringField(packMap, "release_tag"),
			ReleaseID:  stringField(packMap, "release_id"),
			SealedAt:   stringField(packMap, "sealed_at"),
			SHA256:     stringField(packMap, "sha256"),
		}
		file, _ := packMap["file"].(string)
		if file == "" || strings.Contains(file, "/") || !strings.HasSuffix(file, ".md") {
			return bad("archive manifest pack file must be a plain .md file name")
		}
		if seenFiles[file] {
			return bad(fmt.Sprintf("archive manifest lists pack %s more than once", file))
		}
		seenFiles[file] = true
		entry.File = file
		if entry.SealedAt == "" {
			return bad(fmt.Sprintf("archive manifest pack %s is missing sealed_at", file))
		}
		if !isHexDigest(entry.SHA256) {
			return bad(fmt.Sprintf("archive manifest pack %s has an invalid sha256 digest", file))
		}
		switch count := packMap["record_count"].(type) {
		case int:
			entry.RecordCount = count
		case int64:
			entry.RecordCount = int(count)
		default:
			return bad(fmt.Sprintf("archive manifest pack %s is missing record_count", file))
		}
		rawRecords, ok := packMap["records"].([]any)
		if !ok {
			return bad(fmt.Sprintf("archive manifest pack %s is missing its records list", file))
		}
		for _, rawRecord := range rawRecords {
			recordMap, ok := rawRecord.(map[string]any)
			if !ok {
				return bad(fmt.Sprintf("archive manifest pack %s has a non-mapping record entry", file))
			}
			ref := ArchiveRecordRef{
				ID:     stringField(recordMap, "id"),
				Name:   stringField(recordMap, "name"),
				SHA256: stringField(recordMap, "sha256"),
			}
			if !isCanonicalUUIDv7Value(ref.ID) {
				return bad(fmt.Sprintf("archive manifest pack %s lists invalid record id %q", file, ref.ID))
			}
			if !isHexDigest(ref.SHA256) {
				return bad(fmt.Sprintf("archive manifest record %s has an invalid sha256 digest", ref.ID))
			}
			if seenIDs[ref.ID] {
				return bad(fmt.Sprintf("archive manifest lists record %s more than once", ref.ID))
			}
			seenIDs[ref.ID] = true
			entry.Records = append(entry.Records, ref)
		}
		if entry.RecordCount != len(entry.Records) {
			return bad(fmt.Sprintf("archive manifest pack %s record_count does not match its records list", file))
		}
		manifest.Packs = append(manifest.Packs, entry)
	}
	return manifest, diagnostics
}

func stringField(mapping map[string]any, field string) string {
	value, _ := mapping[field].(string)
	return value
}

func isHexDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, c := range value {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func isCanonicalUUIDv7Value(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id.Version() == 7 && id.String() == value
}

func yamlPlainSafe(value string) bool {
	if value == "" {
		return false
	}
	for i, c := range value {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			continue
		}
		if i > 0 && (c == '.' || c == '_' || c == '-') {
			continue
		}
		return false
	}
	return true
}

func yamlScalar(value string) string {
	if yamlPlainSafe(value) {
		return value
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, c := range value {
		switch c {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < 0x20 {
				fmt.Fprintf(&b, `\x%02x`, c)
			} else {
				b.WriteRune(c)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// marshalArchiveManifest renders the manifest deterministically. Dyad owns
// this file; ordering is pack insertion order with records sorted by ID at
// construction time.
func marshalArchiveManifest(manifest ArchiveManifest) []byte {
	var b strings.Builder
	b.WriteString("schema: " + archiveSchema + "\n")
	if len(manifest.Packs) == 0 {
		b.WriteString("packs: []\n")
		return []byte(b.String())
	}
	b.WriteString("packs:\n")
	for _, pack := range manifest.Packs {
		fmt.Fprintf(&b, "  - file: %s\n", yamlScalar(pack.File))
		if pack.ReleaseTag == "" {
			b.WriteString("    release_tag: null\n")
		} else {
			fmt.Fprintf(&b, "    release_tag: %s\n", yamlScalar(pack.ReleaseTag))
		}
		if pack.ReleaseID == "" {
			b.WriteString("    release_id: null\n")
		} else {
			fmt.Fprintf(&b, "    release_id: %s\n", yamlScalar(pack.ReleaseID))
		}
		fmt.Fprintf(&b, "    sealed_at: %s\n", strconv.Quote(pack.SealedAt))
		fmt.Fprintf(&b, "    record_count: %d\n", pack.RecordCount)
		fmt.Fprintf(&b, "    sha256: %s\n", pack.SHA256)
		if len(pack.Records) == 0 {
			b.WriteString("    records: []\n")
			continue
		}
		b.WriteString("    records:\n")
		for _, record := range pack.Records {
			fmt.Fprintf(&b, "      - id: %s\n", record.ID)
			fmt.Fprintf(&b, "        name: %s\n", yamlScalar(record.Name))
			fmt.Fprintf(&b, "        sha256: %s\n", record.SHA256)
		}
	}
	return []byte(b.String())
}

func isArchiveSentinelLine(line []byte) bool {
	return archiveSentinelPattern.Match(bytes.TrimSuffix(line, []byte{'\r'}))
}

// loadArchive reads .dyad/archive/ if present: verifies the manifest and
// pack digests, expands sealed segments into parsed task documents, and
// returns sealed records, documents, source files, tracked pack paths, and
// diagnostics. A missing archive directory is not an error.
func loadArchive(ctx context.Context, root string) ([]SealedRecord, []document.Document, []SourceFile, []string, []document.Diagnostic) {
	base := filepath.Join(root, ".dyad", "archive")
	info, err := os.Lstat(base)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil, nil, nil
	}
	if err != nil {
		return nil, nil, nil, nil, []document.Diagnostic{diagForRead(archiveDirRel, err)}
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, nil, nil, nil, []document.Diagnostic{archiveDiag("filesystem_unavailable", archiveDirRel, ".dyad/archive must be a real directory, not a symlink", "Replace it with a normal directory after preserving any needed data.")}
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil, nil, nil, nil, []document.Diagnostic{diagForRead(archiveDirRel, err)}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	var diagnostics []document.Diagnostic
	var manifest ArchiveManifest
	manifestPresent := false
	manifestOK := false
	if _, statErr := os.Lstat(filepath.Join(base, archiveManifestName)); statErr == nil {
		manifestPresent = true
		raw, readErr := readRegular(filepath.Join(base, archiveManifestName))
		if readErr != nil {
			diagnostics = append(diagnostics, archiveDiag("archive_manifest_invalid", archiveManifestRel, "archive manifest cannot be read: "+readErr.Error(), "Restore .dyad/archive/manifest.yaml from Git."))
		} else {
			var manifestDiags []document.Diagnostic
			manifest, manifestDiags = parseArchiveManifest(raw)
			diagnostics = append(diagnostics, manifestDiags...)
			manifestOK = !hasErrors(manifestDiags)
		}
	}
	listed := make(map[string]ArchivePackEntry, len(manifest.Packs))
	refByID := make(map[string]ArchiveRecordRef)
	refPackByID := make(map[string]string)
	for _, pack := range manifest.Packs {
		listed[pack.File] = pack
		for _, record := range pack.Records {
			refByID[record.ID] = record
			refPackByID[record.ID] = pack.File
		}
	}

	presentPacks := make(map[string]bool)
	for _, entry := range entries {
		name := entry.Name()
		if name != archiveManifestName && strings.HasSuffix(strings.ToLower(name), ".md") {
			presentPacks[name] = true
		}
	}
	if !manifestPresent && len(presentPacks) > 0 {
		diagnostics = append(diagnostics, archiveDiag("archive_manifest_invalid", archiveManifestRel, "archive packs exist but .dyad/archive/manifest.yaml is missing", "Restore the archive manifest from Git; packs cannot be trusted without it."))
	}

	var records []SealedRecord
	var docs []document.Document
	var sources []SourceFile
	var packPaths []string
	if manifestPresent {
		packPaths = append(packPaths, archiveManifestRel)
	}
	seenSegmentIDs := make(map[string]string)
	seenRefIDs := make(map[string]bool)

	processPack := func(file string, entry ArchivePackEntry, isListed bool) {
		rel := archiveDirRel + "/" + file
		packPaths = append(packPaths, rel)
		absolute := filepath.Join(root, filepath.FromSlash(rel))
		packInfo, statErr := os.Lstat(absolute)
		if ctx.Err() != nil {
			return
		}
		if entry.File != "" && entry.File != file {
			return
		}
		if statErr != nil || packInfo.Mode()&os.ModeSymlink != 0 || !packInfo.Mode().IsRegular() {
			diagnostics = append(diagnostics, archiveDiag("archive_pack_missing", rel, "listed archive pack is missing or is not a regular file", "Restore the pack from Git or remove its manifest entry by unpacking."))
			return
		}
		if !isListed {
			diagnostics = append(diagnostics, archiveDiag("archive_pack_unlisted", rel, "archive pack is not listed in the archive manifest", "Restore the manifest from Git or remove the unlisted pack."))
		}
		raw, readErr := readRegular(absolute)
		if readErr != nil {
			diagnostics = append(diagnostics, diagForRead(rel, readErr))
			return
		}
		packDigestOK := true
		if isListed && digestBytes(raw) != entry.SHA256 {
			packDigestOK = false
			diagnostics = append(diagnostics, archiveDiag("archive_digest_invalid", rel, "archive pack digest does not match the archive manifest", "Restore the pack or manifest from Git; recompute only by re-sealing from verified hot records."))
		}
		segments, segDiags := parsePackSegments(rel, raw)
		diagnostics = append(diagnostics, segDiags...)
		for _, segment := range segments {
			actualDigest := digestBytes(segment.content)
			pseudoPath := rel + "#" + segment.id
			doc, parseDiags := document.ParseMarkdown(pseudoPath, segment.content)
			for i := range parseDiags {
				if parseDiags[i].Line > 0 {
					parseDiags[i].Line += segment.contentLine - 1
				}
			}
			diagnostics = append(diagnostics, parseDiags...)

			valid := isListed && manifestOK && packDigestOK
			if actualDigest != segment.sentinelDigest {
				valid = false
				diagnostics = append(diagnostics, archiveDiag("archive_record_digest_invalid", pseudoPath, "sealed record digest does not match its sentinel", "Restore the pack from Git."))
			}
			ref, hasRef := refByID[segment.id]
			if refPackByID[segment.id] != file {
				hasRef = false
			}
			if !hasRef {
				valid = false
				diagnostics = append(diagnostics, archiveDiag("archive_manifest_invalid", archiveManifestRel, fmt.Sprintf("sealed record %s is not listed in the archive manifest for pack %s", segment.id, file), "Restore the archive manifest from Git."))
			} else {
				seenRefIDs[segment.id] = true
				if ref.SHA256 != actualDigest {
					valid = false
					diagnostics = append(diagnostics, archiveDiag("archive_record_digest_invalid", pseudoPath, "sealed record digest does not match the archive manifest", "Restore the pack or manifest from Git."))
				}
			}
			if previous, dup := seenSegmentIDs[segment.id]; dup {
				valid = false
				diagnostics = append(diagnostics, document.Diagnostic{Code: "id_duplicate", Severity: document.SeverityError, Path: pseudoPath, Field: "id", Message: fmt.Sprintf("document ID %s is already used by %s", segment.id, previous), Remediation: "Give each document a unique UUIDv7 while preserving IDs for moves and revisions."})
			}
			seenSegmentIDs[segment.id] = pseudoPath

			kindOK := !hasErrors(parseDiags) && doc.Kind == document.KindTask && doc.ID == segment.id
			if !hasErrors(parseDiags) && (!kindOK) {
				valid = false
				diagnostics = append(diagnostics, archiveDiag("archive_kind_invalid", pseudoPath, "sealed record must be a task document whose id matches its sentinel", "Restore the pack from Git; only task records may be sealed in protocol v2."))
			}
			if hasErrors(parseDiags) {
				valid = false
			}
			record := SealedRecord{
				ID:             segment.id,
				PackPath:       rel,
				PackFile:       file,
				Digest:         actualDigest,
				Offset:         segment.offset,
				SentinelOffset: segment.sentinelOffset,
				Length:         int64(len(segment.content)),
				Valid:          valid,
			}
			if hasRef {
				record.Name = ref.Name
			}
			records = append(records, record)
			source := SourceFile{
				Path:             pseudoPath,
				Digest:           actualDigest,
				Size:             int64(len(segment.content)),
				ModifiedAt:       packInfo.ModTime(),
				Document:         doc,
				ParseDiagnostics: append([]document.Diagnostic(nil), parseDiags...),
				Valid:            valid,
				Sealed:           true,
				ArchivePack:      rel,
			}
			sources = append(sources, source)
			if kindOK {
				docs = append(docs, doc)
			}
		}
	}

	for _, pack := range manifest.Packs {
		processPack(pack.File, pack, true)
	}
	var unlisted []string
	for file := range presentPacks {
		if _, ok := listed[file]; !ok {
			unlisted = append(unlisted, file)
		}
	}
	sort.Strings(unlisted)
	for _, file := range unlisted {
		processPack(file, ArchivePackEntry{}, false)
	}
	for _, pack := range manifest.Packs {
		for _, record := range pack.Records {
			if !seenRefIDs[record.ID] {
				diagnostics = append(diagnostics, archiveDiag("archive_manifest_invalid", archiveManifestRel, fmt.Sprintf("record %s is listed in the manifest but missing from pack %s", record.ID, pack.File), "Restore the pack or manifest from Git."))
			}
		}
	}
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	return records, docs, sources, packPaths, diagnostics
}
