package classicmigration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/albetnov/dyad/internal/document"
	"github.com/albetnov/dyad/internal/workspace"
	"github.com/google/uuid"
)

var ErrNoProjects = errors.New("no Classic projects selected")
var ErrPlanNotReady = errors.New("Classic migration plan is not ready to apply")

// Options selects source projects, destinations, and explicit unknown-table
// archives. SelectionPath chooses the unique registered project containing
// that path. With neither SelectionPath nor ProjectIDs, every project is used.
type Options struct {
	ProjectIDs    []int64
	SelectionPath string
	Destination   string
	ArchiveTables map[string]string
}

// Report is the reviewable coverage and safety report. It contains no local
// absolute paths, user configuration values, or attachment payload bytes.
type Report struct {
	SchemaVersion  int                  `json:"schema_version"`
	GeneratedAt    string               `json:"generated_at"`
	SourceProjects int                  `json:"source_projects"`
	Ready          bool                 `json:"ready"`
	Complete       bool                 `json:"complete"`
	Projects       []ProjectReport      `json:"projects"`
	GlobalCoverage []Coverage           `json:"global_coverage,omitempty"`
	GlobalMappings []RecordMapping      `json:"global_mappings,omitempty"`
	UnknownTables  []UnknownTableReport `json:"unknown_tables,omitempty"`
	Warnings       []SourceWarning      `json:"warnings,omitempty"`
}

// ProjectReport summarizes one Classic project export.
type ProjectReport struct {
	LegacyProjectID string                `json:"legacy_project_id"`
	Name            string                `json:"name"`
	SourceDigest    string                `json:"source_digest"`
	WorkspaceID     string                `json:"workspace_id"`
	Target          string                `json:"target"`
	MigrationReport string                `json:"migration_report"`
	LocalManifest   string                `json:"local_manifest"`
	Files           []FileEvidence        `json:"files"`
	Coverage        []Coverage            `json:"coverage"`
	Mappings        []RecordMapping       `json:"mappings"`
	Attachments     []AttachmentEvidence  `json:"attachments"`
	Diagnostics     []document.Diagnostic `json:"diagnostics,omitempty"`
	Conflicts       []string              `json:"conflicts,omitempty"`
	AlreadyApplied  bool                  `json:"already_applied,omitempty"`
}

// Coverage states where every source row goes.
type Coverage struct {
	Family           string `json:"family"`
	SourceCount      int64  `json:"source_count"`
	MigratedCount    int64  `json:"migrated_count"`
	ArchivedCount    int64  `json:"archived_count"`
	ExcludedCount    int64  `json:"excluded_count"`
	UnsupportedCount int64  `json:"unsupported_count"`
	Balanced         bool   `json:"balanced"`
}

// RecordMapping preserves source identity and disposition for one source row.
type RecordMapping struct {
	Family            string `json:"family"`
	SourceID          string `json:"source_id"`
	CanonicalID       string `json:"canonical_id,omitempty"`
	Disposition       string `json:"disposition"`
	Reason            string `json:"reason,omitempty"`
	RetrievalLocation string `json:"retrieval_location,omitempty"`
	TargetPath        string `json:"target_path,omitempty"`
	SHA256            string `json:"sha256,omitempty"`
}

// FileEvidence records the hash of one generated workspace document.
type FileEvidence struct {
	Path        string `json:"path"`
	Kind        string `json:"kind"`
	LegacyID    string `json:"legacy_id,omitempty"`
	CanonicalID string `json:"canonical_id,omitempty"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
}

// AttachmentEvidence describes one quarantined Classic revision.
type AttachmentEvidence struct {
	LegacyID     string `json:"legacy_id"`
	Owner        string `json:"owner"`
	Path         string `json:"path"`
	Size         int64  `json:"size"`
	MediaType    string `json:"media_type"`
	SHA256       string `json:"sha256"`
	SupersededBy string `json:"superseded_by,omitempty"`
	DeltaBase    string `json:"delta_base,omitempty"`
}

// UnknownTableReport calls out a table not handled by this migration version.
type UnknownTableReport struct {
	Name        string `json:"name"`
	Count       int64  `json:"count"`
	Disposition string `json:"disposition"`
	Reason      string `json:"reason,omitempty"`
	Retrieval   string `json:"retrieval_location,omitempty"`
}

// Plan holds the public report plus private bytes and paths required to apply
// it. Private execution data is never marshaled to stdout.
type Plan struct {
	Report   Report `json:"report"`
	projects []ProjectPlan
	source   Source
}

// DestinationRoots returns the project directories selected by the plan.
func (p Plan) DestinationRoots() []string {
	roots := make([]string, 0, len(p.projects))
	for _, project := range p.projects {
		roots = append(roots, project.Root)
	}
	return roots
}

type ProjectPlan struct {
	Root              string              `json:"-"`
	RunID             string              `json:"-"`
	SourceDigest      string              `json:"-"`
	Report            ProjectReport       `json:"-"`
	DocumentFiles     []PlannedFile       `json:"-"`
	AttachmentFiles   []PlannedAttachment `json:"-"`
	LocalManifest     []byte              `json:"-"`
	ReportBytes       []byte              `json:"-"`
	ReportPath        string              `json:"-"`
	LocalManifestPath string              `json:"-"`
}

type PlannedFile struct {
	Path        string
	Kind        string
	LegacyID    string
	CanonicalID string
	Content     []byte
}

type PlannedAttachment struct {
	SourceID     int64
	LegacyID     string
	Filename     string
	Path         string
	Size         int64
	SHA256       string
	MediaType    string
	Caption      string
	CreatedAt    time.Time
	Owner        string
	StorageKind  string
	SupersededBy string
	DeltaBase    string
}

type localManifest struct {
	SchemaVersion      int                `json:"schema_version"`
	Source             SourceInfo         `json:"source"`
	LegacyProjectID    string             `json:"legacy_project_id"`
	ProjectRoot        string             `json:"project_root"`
	TaskSessions       []localTaskSession `json:"task_sessions,omitempty"`
	SyncSettings       []SyncSetting      `json:"sync_settings,omitempty"`
	ConfigKeys         []string           `json:"config_keys,omitempty"`
	UnknownTables      []UnknownTable     `json:"unknown_tables,omitempty"`
	AttachmentMetadata []localAttachment  `json:"attachment_metadata,omitempty"`
	ExcludedFields     []RecordMapping    `json:"excluded_fields,omitempty"`
}

type localTaskSession struct {
	LegacyID  string     `json:"legacy_id"`
	ClaimedBy string     `json:"claimed_by,omitempty"`
	Harness   string     `json:"harness,omitempty"`
	Model     string     `json:"model,omitempty"`
	Session   string     `json:"session,omitempty"`
	ClaimedAt *time.Time `json:"claimed_at,omitempty"`
}

type localAttachment struct {
	LegacyID     string    `json:"legacy_id"`
	TaskID       string    `json:"task_id,omitempty"`
	Filename     string    `json:"filename"`
	MediaType    string    `json:"media_type"`
	Size         int64     `json:"size"`
	Caption      string    `json:"caption,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	SupersededBy string    `json:"superseded_by,omitempty"`
	StorageKind  string    `json:"storage_kind"`
	DeltaBase    string    `json:"delta_base,omitempty"`
	SHA256       string    `json:"sha256"`
	Path         string    `json:"path"`
}

// Build creates a write-free migration plan and computes hashes for every
// source attachment revision.
func Build(ctx context.Context, source Source, options Options) (Plan, error) {
	if source == nil {
		return Plan{}, fmt.Errorf("build Classic migration: source is required")
	}
	snapshot, err := source.Snapshot(ctx, options.ArchiveTables)
	if err != nil {
		return Plan{}, fmt.Errorf("read Classic migration source: %w", err)
	}
	if options.SelectionPath != "" && len(options.ProjectIDs) != 0 {
		return Plan{}, fmt.Errorf("select Classic project: selection path and project IDs cannot be combined")
	}
	projects := selectProjects(snapshot.Projects, options.ProjectIDs)
	if options.SelectionPath != "" {
		projects, err = selectProjectByPath(snapshot.Projects, options.SelectionPath)
		if err != nil {
			return Plan{}, err
		}
	}
	if len(projects) == 0 {
		return Plan{}, ErrNoProjects
	}
	for name := range options.ArchiveTables {
		found := false
		for _, table := range snapshot.UnknownRows {
			if table.Name == name {
				found = true
				break
			}
		}
		if !found {
			return Plan{}, fmt.Errorf("unknown Classic table %q cannot be archived", name)
		}
	}
	report := Report{
		SchemaVersion:  1,
		GeneratedAt:    time.Now().UTC().Format(time.RFC3339Nano),
		SourceProjects: len(projects),
		Ready:          true,
		Complete:       true,
		Projects:       make([]ProjectReport, 0, len(projects)),
		Warnings:       append([]SourceWarning(nil), snapshot.Warnings...),
	}
	plan := Plan{Report: report, source: source}
	for _, project := range projects {
		projectSnapshot := snapshotForProject(snapshot, project)
		root := project.RootPath
		if options.Destination != "" {
			if len(projects) == 1 {
				root = options.Destination
			} else {
				root = filepath.Join(options.Destination, projectAlias(project.ID))
			}
		}
		built, err := buildProject(ctx, source, project, projectSnapshot, root)
		if err != nil {
			return Plan{}, err
		}
		plan.projects = append(plan.projects, built.plan)
		plan.Report.Projects = append(plan.Report.Projects, built.report)
		if !projectReportComplete(built.report) {
			plan.Report.Complete = false
			plan.Report.Ready = false
		}
	}
	plan.Report.GlobalCoverage, plan.Report.UnknownTables, plan.Report.GlobalMappings = buildGlobalCoverage(snapshot)
	for _, coverage := range plan.Report.GlobalCoverage {
		if !coverage.Balanced {
			plan.Report.Complete = false
			plan.Report.Ready = false
		}
	}
	for _, unknown := range plan.Report.UnknownTables {
		if unknown.Disposition == "unsupported" {
			plan.Report.Complete = false
			plan.Report.Ready = false
		}
	}
	for _, mapping := range plan.Report.GlobalMappings {
		if mapping.Disposition == "unsupported" {
			plan.Report.Complete = false
			plan.Report.Ready = false
		}
	}
	return plan, nil
}

type builtProject struct {
	plan   ProjectPlan
	report ProjectReport
}

func buildProject(ctx context.Context, source Source, p Project, snapshot Snapshot, targetRoot string) (builtProject, error) {
	legacyProjectID := projectAlias(p.ID)
	sortProject(&p)
	attachmentHashes := make(map[int64]string, len(p.Attachments))
	attachmentErrors := make(map[int64]string)
	for _, item := range p.Attachments {
		hash, size, err := hashAttachment(ctx, source, item.ID)
		if err != nil {
			attachmentErrors[item.ID] = "source payload could not be read"
			continue
		}
		attachmentHashes[item.ID] = hash
		if size != item.Size {
			attachmentErrors[item.ID] = "source payload size did not match its Classic metadata"
			delete(attachmentHashes, item.ID)
		}
	}
	projectDigest, err := digestProject(p, snapshot, attachmentHashes)
	if err != nil {
		return builtProject{}, err
	}
	runID := projectDigest[:16]
	workspaceID := migratedUUIDv7(projectDigest, "workspace:"+legacyProjectID, p.CreatedAt)
	projectDocID := migratedUUIDv7(projectDigest, "project:"+legacyProjectID, p.CreatedAt)
	contextID := migratedUUIDv7(projectDigest, "context:"+legacyProjectID, p.CreatedAt)
	ids := map[string]string{"project:" + legacyProjectID: projectDocID}
	for _, item := range p.Tasks {
		id := migratedUUIDv7(projectDigest, "task:"+strconv.FormatInt(item.ID, 10), item.CreatedAt)
		ids[taskAlias(item)] = id
		ids[sourceIDKey("TSK", item.ID)] = id
	}
	for _, item := range p.Decisions {
		id := migratedUUIDv7(projectDigest, "decision:"+strconv.FormatInt(item.ID, 10), item.CreatedAt)
		ids[decisionAlias(item)] = id
		ids[sourceIDKey("DEC", item.ID)] = id
	}
	for _, item := range p.Questions {
		id := migratedUUIDv7(projectDigest, "question:"+strconv.FormatInt(item.ID, 10), item.CreatedAt)
		ids[questionAlias(item)] = id
		ids[sourceIDKey("Q", item.ID)] = id
	}
	for _, item := range p.Releases {
		id := migratedUUIDv7(projectDigest, "release:"+strconv.FormatInt(item.ID, 10), item.CreatedAt)
		ids[releaseAlias(item)] = id
		ids[sourceIDKey("REL", item.ID)] = id
	}

	attachmentPlans := make([]PlannedAttachment, 0, len(p.Attachments))
	attachmentRefs := make(map[string][]PlannedAttachment)
	for _, item := range p.Attachments {
		if attachmentErrors[item.ID] != "" {
			continue
		}
		legacyID := attachmentAlias(item)
		owner := projectDocID
		ownerAlias := legacyProjectID
		if item.TaskID != nil {
			ownerAlias = taskAliasByID(p.Tasks, *item.TaskID)
			owner = ids[ownerAlias]
			if owner == "" {
				attachmentErrors[item.ID] = "attachment owner was not exported"
				continue
			}
		}
		relative := filepath.ToSlash(filepath.Join(".dyad/local/migrations", runID, "attachments", safeFileComponent(legacyID)+"-"+safeFilename(item.Filename)))
		plan := PlannedAttachment{
			SourceID: item.ID, LegacyID: legacyID, Filename: item.Filename, Path: relative, Size: item.Size,
			SHA256: attachmentHashes[item.ID], MediaType: item.MediaType, Caption: item.Caption,
			CreatedAt: item.CreatedAt, Owner: ownerAlias, StorageKind: item.StorageKind,
			SupersededBy: attachmentAliasByID(p.Attachments, item.SupersededByID),
			DeltaBase:    attachmentAliasByID(p.Attachments, item.DeltaBaseID),
		}
		attachmentPlans = append(attachmentPlans, plan)
		attachmentRefs[owner] = append(attachmentRefs[owner], plan)
	}
	files := []PlannedFile{
		{Path: "manifest.yaml", Kind: "manifest", Content: []byte(renderManifest(workspaceID, p.CreatedAt))},
		{Path: "PROJECT.md", Kind: "project", LegacyID: legacyProjectID, CanonicalID: projectDocID, Content: []byte(renderProject(projectDocID, legacyProjectID, p))},
		{Path: "CONTEXT.md", Kind: "context", CanonicalID: contextID, Content: []byte(renderRootContext(contextID, p.Name))},
		{Path: ".gitignore", Kind: "ignore", Content: []byte(renderIgnore())},
	}
	for _, item := range p.Tasks {
		alias := taskAlias(item)
		content := renderTask(ids[alias], alias, item, ids, attachmentRefs[ids[alias]])
		files = append(files, PlannedFile{Path: "tasks/" + safeFileComponent(alias) + ".md", Kind: "task", LegacyID: alias, CanonicalID: ids[alias], Content: []byte(content)})
	}
	for _, item := range p.Decisions {
		alias := decisionAlias(item)
		content := renderDecision(ids[alias], alias, item, ids, attachmentRefs[ids[alias]])
		files = append(files, PlannedFile{Path: "decisions/" + safeFileComponent(alias) + ".md", Kind: "decision", LegacyID: alias, CanonicalID: ids[alias], Content: []byte(content)})
	}
	for _, item := range p.Questions {
		alias := questionAlias(item)
		content := renderQuestion(ids[alias], alias, item, ids, attachmentRefs[ids[alias]])
		files = append(files, PlannedFile{Path: "questions/" + safeFileComponent(alias) + ".md", Kind: "question", LegacyID: alias, CanonicalID: ids[alias], Content: []byte(content)})
	}
	for _, item := range p.Releases {
		alias := releaseAlias(item)
		content := renderRelease(ids[alias], alias, item, p, ids)
		files = append(files, PlannedFile{Path: "releases/" + safeFileComponent(alias) + ".md", Kind: "release", LegacyID: alias, CanonicalID: ids[alias], Content: []byte(content)})
	}

	projectReport := ProjectReport{
		LegacyProjectID: legacyProjectID, Name: p.Name, SourceDigest: projectDigest,
		WorkspaceID: workspaceID, Target: destinationLabel(optionsRootLabel(targetRoot, p.RootPath)),
		MigrationReport: filepath.ToSlash(filepath.Join(".dyad/migrations", "classic-"+safeFileComponent(legacyProjectID)+"-"+runID+".json")),
		LocalManifest:   filepath.ToSlash(filepath.Join(".dyad/local/migrations", runID, "source.json")),
		Coverage:        buildProjectCoverage(p, attachmentPlans, attachmentErrors, snapshot),
		Mappings:        buildRecordMappings(p, legacyProjectID, ids, files, attachmentPlans, attachmentErrors, snapshot),
		Attachments:     make([]AttachmentEvidence, 0, len(attachmentPlans)),
		Files:           make([]FileEvidence, 0, len(files)),
	}
	seenPaths := make(map[string]bool, len(files))
	for _, file := range files {
		workspacePath := filepath.ToSlash(filepath.Join(".dyad", file.Path))
		if seenPaths[workspacePath] {
			projectReport.Diagnostics = append(projectReport.Diagnostics, document.Diagnostic{
				Code: "migration_path_collision", Severity: document.SeverityError, Path: workspacePath,
				Message:     "multiple Classic records map to the same workspace path",
				Remediation: "Resolve duplicate Classic sequence numbers before applying this migration.",
			})
		}
		seenPaths[workspacePath] = true
	}
	for _, attachment := range attachmentPlans {
		projectReport.Attachments = append(projectReport.Attachments, AttachmentEvidence{
			LegacyID: attachment.LegacyID, Owner: attachment.Owner, Path: attachment.Path,
			Size: attachment.Size, MediaType: attachment.MediaType, SHA256: attachment.SHA256,
			SupersededBy: attachment.SupersededBy, DeltaBase: attachment.DeltaBase,
		})
		projectReport.Files = append(projectReport.Files, FileEvidence{
			Path: attachment.Path, Kind: "attachment", LegacyID: attachment.LegacyID,
			Size: attachment.Size, SHA256: attachment.SHA256,
		})
	}
	parsedDocs := make([]document.Document, 0, len(files))
	for _, file := range files {
		workspacePath := filepath.ToSlash(filepath.Join(".dyad", file.Path))
		if file.Kind != "manifest" && file.Kind != "ignore" {
			doc, diagnostics := document.ParseMarkdown(workspacePath, file.Content)
			projectReport.Diagnostics = append(projectReport.Diagnostics, diagnostics...)
			if doc.ID != "" {
				parsedDocs = append(parsedDocs, doc)
			}
		}
		projectReport.Files = append(projectReport.Files, FileEvidence{
			Path: workspacePath, Kind: file.Kind, LegacyID: file.LegacyID, CanonicalID: file.CanonicalID,
			Size: int64(len(file.Content)), SHA256: hashBytes(file.Content),
		})
	}
	projectReport.Diagnostics = append(projectReport.Diagnostics, workspace.ValidateDocuments(parsedDocs)...)
	for _, item := range p.Attachments {
		message := attachmentErrors[item.ID]
		if message == "" {
			continue
		}
		projectReport.Diagnostics = append(projectReport.Diagnostics, document.Diagnostic{
			Code: "attachment_export_failed", Severity: document.SeverityError, Path: ".dyad/local/migrations/" + runID,
			Message:     fmt.Sprintf("Classic attachment %s could not be read", attachmentAlias(item)),
			Remediation: "Restore the Classic attachment revision and rerun the migration dry run; do not exclude it silently.",
		})
	}
	for _, attachment := range attachmentPlans {
		if attachment.Size <= workspace.MaxDurableArtifactBytes {
			continue
		}
		projectReport.Diagnostics = append(projectReport.Diagnostics, document.Diagnostic{
			Code: "artifact_too_large", Severity: document.SeverityWarning, Path: attachment.Path,
			Message:     fmt.Sprintf("Classic attachment %s is %d bytes, larger than the %d MiB tracked-artifact limit; it stays quarantined as a local-only artifact", attachment.LegacyID, attachment.Size, workspace.MaxDurableArtifactBytes>>20),
			Remediation: "Shrink, compress, or split a copy under the limit and promote that derivative, or store the original in operator-managed external storage and link its URL plus sha256.",
		})
	}
	for _, warning := range snapshot.Warnings {
		projectReport.Diagnostics = append(projectReport.Diagnostics, document.Diagnostic{
			Code: warning.Code, Severity: document.SeverityWarning, Path: ".dyad", Message: warning.Message, Remediation: warning.Remediation,
		})
	}
	for _, file := range files {
		if file.Kind == "manifest" || file.Kind == "ignore" {
			continue
		}
		if !utf8.Valid(file.Content) {
			projectReport.Diagnostics = append(projectReport.Diagnostics, document.Diagnostic{
				Code: "invalid_utf8", Severity: document.SeverityError, Path: filepath.ToSlash(filepath.Join(".dyad", file.Path)),
				Message:     "Classic content is not valid UTF-8 and cannot be represented by protocol v1",
				Remediation: "Preserve the source record in Classic and resolve its encoding before applying migration.",
			})
		}
	}
	for _, item := range p.Releases {
		if _, hidden := redactRemote(item.GitRemoteURL); hidden {
			projectReport.Mappings = append(projectReport.Mappings, RecordMapping{
				Family: "release_git_remote_url", SourceID: releaseAlias(item), Disposition: "excluded",
				Reason:            "credential-bearing remote URL is not copied; the Classic source remains preserved",
				RetrievalLocation: "original Classic database, release record " + releaseAlias(item),
			})
		}
	}
	local := buildLocalManifest(p, snapshot, projectReport, attachmentPlans)
	localBytes, err := json.MarshalIndent(local, "", "  ")
	if err != nil {
		return builtProject{}, fmt.Errorf("encode local migration manifest for %s: %w", legacyProjectID, err)
	}
	projectReport.Files = append(projectReport.Files, FileEvidence{
		Path: projectReport.LocalManifest, Kind: "local-manifest", Size: int64(len(localBytes)), SHA256: hashBytes(localBytes),
	})
	for _, coverage := range projectReport.Coverage {
		if !coverage.Balanced || coverage.UnsupportedCount > 0 {
			projectReport.Diagnostics = append(projectReport.Diagnostics, document.Diagnostic{
				Code: "migration_coverage_incomplete", Severity: document.SeverityError, Path: projectReport.MigrationReport,
				Message:     fmt.Sprintf("%s has %d unaccounted source row(s)", coverage.Family, coverage.UnsupportedCount),
				Remediation: "Add a correct mapping or explicitly archive/exclude every unsupported source record with a reason.",
			})
		}
	}
	mirrorUnavailable := false
	for _, warning := range snapshot.Warnings {
		if warning.Code == "legacy_mirror_unavailable" && warning.SourceID == projectAlias(p.ID) {
			mirrorUnavailable = true
		}
	}
	if mirrorUnavailable {
		projectReport.Mappings = append(projectReport.Mappings, RecordMapping{
			Family: "legacy_raw_mirror", SourceID: legacyProjectID + ":ledger", Disposition: "unsupported",
			Reason:            "the existing Classic raw mirror could not be inspected",
			RetrievalLocation: "existing .dyad/ledger in the registered project root",
		})
	} else if p.LegacyMirrorPath != "" {
		projectReport.Mappings = append(projectReport.Mappings, RecordMapping{
			Family: "legacy_raw_mirror", SourceID: legacyProjectID + ":ledger", Disposition: "excluded",
			Reason:            "existing Classic raw mirror is left in place and is not interpreted as the new protocol",
			RetrievalLocation: "existing .dyad/ledger in the registered project root",
		})
	}
	projectReport.AlreadyApplied, projectReport.Conflicts = inspectDestination(targetRoot, projectReport)
	reportBytes, err := projectReportBytes(projectReport)
	if err != nil {
		return builtProject{}, fmt.Errorf("encode migration report for %s: %w", legacyProjectID, err)
	}
	return builtProject{
		plan: ProjectPlan{
			Root: targetRoot, RunID: runID, SourceDigest: projectDigest,
			Report:        projectReport,
			DocumentFiles: files, AttachmentFiles: attachmentPlans,
			LocalManifest: localBytes, ReportBytes: reportBytes,
			ReportPath: projectReport.MigrationReport, LocalManifestPath: projectReport.LocalManifest,
		},
		report: projectReport,
	}, nil
}

// projectReportComplete is filled in after the report bytes are attached by
// the caller; this helper checks only evidence that exists at planning time.
func projectReportComplete(report ProjectReport) bool {
	if len(report.Conflicts) > 0 && !report.AlreadyApplied {
		return false
	}
	for _, coverage := range report.Coverage {
		if !coverage.Balanced || coverage.UnsupportedCount != 0 {
			return false
		}
	}
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Severity == document.SeverityError {
			return false
		}
	}
	return true
}

func hashAttachment(ctx context.Context, source Source, id int64) (string, int64, error) {
	h := sha256.New()
	counter := &countWriter{writer: h}
	if err := source.CopyAttachment(ctx, id, counter); err != nil {
		return "", counter.count, err
	}
	return hex.EncodeToString(h.Sum(nil)), counter.count, nil
}

type countWriter struct {
	writer io.Writer
	count  int64
}

func (w *countWriter) Write(data []byte) (int, error) {
	count, err := w.writer.Write(data)
	w.count += int64(count)
	return count, err
}

func digestProject(p Project, snapshot Snapshot, attachmentHashes map[int64]string) (string, error) {
	private := p
	private.RootPath = ""
	private.LegacyMirrorPath = ""
	data := struct {
		Project       Project          `json:"project"`
		Attachments   map[int64]string `json:"attachment_hashes"`
		ReplayRows    []ReplayRow      `json:"replay_rows,omitempty"`
		SyncRows      []SyncSetting    `json:"sync_rows,omitempty"`
		ConfigKeys    []string         `json:"config_keys,omitempty"`
		UnknownRows   []UnknownTable   `json:"unknown_tables,omitempty"`
		SchemaMarkers []SchemaMarker   `json:"schema_markers,omitempty"`
	}{
		Project:       private,
		Attachments:   attachmentHashes,
		ReplayRows:    filterReplayRows(snapshot.ReplayRows, p.ID),
		SyncRows:      filterSyncRows(snapshot.SyncRows, p.ID),
		ConfigKeys:    snapshot.ConfigKeys,
		UnknownRows:   snapshot.UnknownRows,
		SchemaMarkers: snapshot.SchemaMarkers,
	}
	encoded, err := json.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("encode Classic project digest: %w", err)
	}
	return hashBytes(encoded), nil
}

func buildProjectCoverage(p Project, attachments []PlannedAttachment, attachmentErrors map[int64]string, snapshot Snapshot) []Coverage {
	claimHistoryCount := 0
	credentialRemoteCount := 0
	for _, item := range p.Tasks {
		if hasClaimHistory(item) {
			claimHistoryCount++
		}
	}
	for _, item := range p.Releases {
		if _, hidden := redactRemote(item.GitRemoteURL); hidden {
			credentialRemoteCount++
		}
	}
	coverage := []Coverage{
		coverageOf("project", 1, 1, 0, 0, 0),
		coverageOf("tasks", int64(len(p.Tasks)), int64(len(p.Tasks)), 0, 0, 0),
		coverageOf("task_path_scopes", int64(len(p.TaskScopeRows)), int64(len(p.TaskScopeRows)), 0, 0, 0),
		coverageOf("task_acceptance_criteria", int64(len(p.TaskCriterionRows)), int64(len(p.TaskCriterionRows)), 0, 0, 0),
		coverageOf("task_decision_refs", int64(len(p.TaskDecisionRefs)), int64(len(p.TaskDecisionRefs)), 0, 0, 0),
		coverageOf("decisions", int64(len(p.Decisions)), int64(len(p.Decisions)), 0, 0, 0),
		coverageOf("decision_path_scopes", int64(len(p.DecisionScopeRows)), int64(len(p.DecisionScopeRows)), 0, 0, 0),
		coverageOf("questions", int64(len(p.Questions)), int64(len(p.Questions)), 0, 0, 0),
		coverageOf("question_path_scopes", int64(len(p.QuestionScopeRows)), int64(len(p.QuestionScopeRows)), 0, 0, 0),
		coverageOf("releases", int64(len(p.Releases)), int64(len(p.Releases)), 0, 0, 0),
		coverageOf("attachments", int64(len(p.Attachments)), 0, int64(len(attachments)), 0, int64(len(attachmentErrors))),
		coverageOf("explicit_dependency_edges", 0, 0, 0, 0, 0),
		coverageOf("search_index", int64(countSearchRows(snapshot.SearchRows, p.ID)), 0, 0, int64(countSearchRows(snapshot.SearchRows, p.ID)), 0),
		coverageOf("mcp_replays", int64(countReplayRows(snapshot.ReplayRows, p.ID)), 0, 0, int64(countReplayRows(snapshot.ReplayRows, p.ID)), 0),
		coverageOf("sync_settings", int64(countSyncRows(snapshot.SyncRows, p.ID)), 0, int64(countSyncRows(snapshot.SyncRows, p.ID)), 0, 0),
		coverageOf("task_claim_history", int64(claimHistoryCount), 0, int64(claimHistoryCount), 0, 0),
		coverageOf("credential_bearing_release_remotes", int64(credentialRemoteCount), 0, 0, int64(credentialRemoteCount), 0),
	}
	mirrorUnavailable := false
	for _, warning := range snapshot.Warnings {
		if warning.Code == "legacy_mirror_unavailable" && warning.SourceID == projectAlias(p.ID) {
			mirrorUnavailable = true
		}
	}
	if mirrorUnavailable {
		coverage = append(coverage, coverageOf("classic_raw_mirror", 1, 0, 0, 0, 1))
	} else if p.LegacyMirrorPath != "" {
		coverage = append(coverage, coverageOf("classic_raw_mirror", 1, 0, 0, 1, 0))
	} else {
		coverage = append(coverage, coverageOf("classic_raw_mirror", 0, 0, 0, 0, 0))
	}
	return coverage
}

func buildGlobalCoverage(snapshot Snapshot) ([]Coverage, []UnknownTableReport, []RecordMapping) {
	coverage := []Coverage{
		coverageOf("user_configuration_keys", int64(len(snapshot.ConfigKeys)), 0, 0, int64(len(snapshot.ConfigKeys)), 0),
		coverageOf("schema_migration_markers", int64(len(snapshot.SchemaMarkers)), 0, 0, int64(len(snapshot.SchemaMarkers)), 0),
	}
	mappings := make([]RecordMapping, 0, len(snapshot.ConfigKeys)+len(snapshot.SchemaMarkers)+len(snapshot.UnknownRows))
	for _, marker := range snapshot.SchemaMarkers {
		mappings = append(mappings, RecordMapping{
			Family: "schema_migration_marker", SourceID: fmt.Sprintf("version:%d", marker.Version), Disposition: "excluded",
			Reason:            "Classic SQLite schema bookkeeping is local implementation metadata",
			RetrievalLocation: "original Classic SQLite database (preserved)",
		})
	}
	for _, key := range snapshot.ConfigKeys {
		mappings = append(mappings, RecordMapping{
			Family: "user_configuration_key", SourceID: key, Disposition: "excluded",
			Reason:            "personal configuration values are not copied; the Classic source remains preserved",
			RetrievalLocation: "original Classic config.toml (preserved)",
		})
	}
	for _, warning := range snapshot.Warnings {
		if warning.Code == "config_unreadable" {
			coverage = append(coverage, coverageOf("user_configuration", 1, 0, 0, 0, 1))
		}
	}
	unknown := make([]UnknownTableReport, 0, len(snapshot.UnknownRows))
	for _, table := range snapshot.UnknownRows {
		disposition := "unsupported"
		excluded := int64(0)
		unsupported := table.Count
		archived := int64(0)
		retrieval := "original Classic SQLite database (preserved)"
		if table.Count == 0 {
			disposition = "empty"
			unsupported = 0
			retrieval = "original Classic SQLite database (preserved)"
		} else if strings.TrimSpace(table.Exclusion) != "" {
			disposition = "archived"
			archived = table.Count
			unsupported = 0
			retrieval = ".dyad/local/migrations/<run-id>/source.json#unknown_tables/" + safeFileComponent(table.Name)
		}
		coverage = append(coverage, coverageOf("unknown_table:"+table.Name, table.Count, 0, archived, excluded, unsupported))
		unknown = append(unknown, UnknownTableReport{Name: table.Name, Count: table.Count, Disposition: disposition, Reason: table.Exclusion, Retrieval: retrieval})
		reason := table.Exclusion
		if reason == "" && table.Count == 0 {
			reason = "table has no source rows"
		} else if reason == "" {
			reason = "table schema is not handled; an explicit archive reason is required"
		}
		mappingDisposition := disposition
		if disposition == "empty" {
			mappingDisposition = "excluded"
		}
		mappings = append(mappings, RecordMapping{
			Family: "unknown_table", SourceID: table.Name, Disposition: mappingDisposition,
			Reason: reason, RetrievalLocation: retrieval,
		})
	}
	return coverage, unknown, mappings
}

func buildRecordMappings(p Project, legacyProjectID string, ids map[string]string, files []PlannedFile, attachments []PlannedAttachment, attachmentErrors map[int64]string, snapshot Snapshot) []RecordMapping {
	var result []RecordMapping
	fileByID := make(map[string]PlannedFile, len(files))
	for _, file := range files {
		if file.LegacyID != "" {
			fileByID[file.LegacyID] = file
		}
	}
	result = append(result, RecordMapping{Family: "project", SourceID: legacyProjectID, CanonicalID: ids["project:"+legacyProjectID], Disposition: "migrated", TargetPath: ".dyad/PROJECT.md"})
	for _, item := range p.Tasks {
		alias := taskAlias(item)
		file := fileByID[alias]
		result = append(result, RecordMapping{Family: "task", SourceID: alias, CanonicalID: ids[alias], Disposition: "migrated", TargetPath: filepath.ToSlash(filepath.Join(".dyad", file.Path))})
	}
	for _, row := range p.TaskScopeRows {
		result = append(result, RecordMapping{Family: "task_path_scope", SourceID: fmt.Sprintf("task_path_scope:%d", row.ID), Disposition: "migrated", TargetPath: filepath.ToSlash(filepath.Join(".dyad/tasks", safeFileComponent(taskAliasByID(p.Tasks, row.OwnerID))+".md"))})
	}
	for _, row := range p.TaskCriterionRows {
		result = append(result, RecordMapping{Family: "task_acceptance_criterion", SourceID: fmt.Sprintf("task_acceptance_criterion:%d", row.ID), Disposition: "migrated", TargetPath: filepath.ToSlash(filepath.Join(".dyad/tasks", safeFileComponent(taskAliasByID(p.Tasks, row.TaskID))+".md"))})
	}
	for _, ref := range p.TaskDecisionRefs {
		result = append(result, RecordMapping{Family: "task_decision_ref", SourceID: taskAliasByID(p.Tasks, ref.TaskID) + "/" + decisionAliasByID(p.Decisions, ref.DecisionID), Disposition: "migrated"})
	}
	for _, item := range p.Decisions {
		alias := decisionAlias(item)
		file := fileByID[alias]
		result = append(result, RecordMapping{Family: "decision", SourceID: alias, CanonicalID: ids[alias], Disposition: "migrated", TargetPath: filepath.ToSlash(filepath.Join(".dyad", file.Path))})
	}
	for _, row := range p.DecisionScopeRows {
		result = append(result, RecordMapping{Family: "decision_path_scope", SourceID: fmt.Sprintf("decision_path_scope:%d", row.ID), Disposition: "migrated", TargetPath: filepath.ToSlash(filepath.Join(".dyad/decisions", safeFileComponent(decisionAliasByID(p.Decisions, row.OwnerID))+".md"))})
	}
	for _, item := range p.Questions {
		alias := questionAlias(item)
		file := fileByID[alias]
		result = append(result, RecordMapping{Family: "question", SourceID: alias, CanonicalID: ids[alias], Disposition: "migrated", TargetPath: filepath.ToSlash(filepath.Join(".dyad", file.Path))})
	}
	for _, row := range p.QuestionScopeRows {
		result = append(result, RecordMapping{Family: "question_path_scope", SourceID: fmt.Sprintf("question_path_scope:%d", row.ID), Disposition: "migrated", TargetPath: filepath.ToSlash(filepath.Join(".dyad/questions", safeFileComponent(questionAliasByID(p.Questions, row.OwnerID))+".md"))})
	}
	for _, item := range p.Releases {
		alias := releaseAlias(item)
		file := fileByID[alias]
		result = append(result, RecordMapping{Family: "release", SourceID: alias, CanonicalID: ids[alias], Disposition: "migrated", TargetPath: filepath.ToSlash(filepath.Join(".dyad", file.Path))})
	}
	for _, row := range snapshot.ReplayRows {
		if row.ProjectID == p.ID {
			result = append(result, RecordMapping{
				Family: "mcp_replay", SourceID: fmt.Sprintf("replay:%d", row.ID), Disposition: "excluded",
				Reason:            "operational retry state expires with Classic and is not copied",
				RetrievalLocation: "original Classic SQLite database (preserved)",
			})
		}
	}
	for _, row := range snapshot.SyncRows {
		if row.ProjectID == p.ID {
			result = append(result, RecordMapping{
				Family: "sync_setting", SourceID: "sync:" + legacyProjectID, Disposition: "archived",
				Reason:            "legacy mirror configuration is retained only in the ignored local manifest",
				RetrievalLocation: ".dyad/local/migrations/<run-id>/source.json",
			})
		}
	}
	for _, row := range snapshot.SearchRows {
		if row.ProjectID == p.ID {
			result = append(result, RecordMapping{
				Family: "search_index", SourceID: fmt.Sprintf("search:%d", row.ID), Disposition: "excluded",
				Reason:            "derived search index is rebuilt from the migrated documents",
				RetrievalLocation: "not applicable; the source index is disposable",
			})
		}
	}
	plannedByID := make(map[int64]PlannedAttachment, len(attachments))
	for _, item := range attachments {
		plannedByID[item.SourceID] = item
	}
	for _, source := range p.Attachments {
		legacyID := attachmentAlias(source)
		if attachmentErrors[source.ID] != "" {
			result = append(result, RecordMapping{Family: "attachment", SourceID: legacyID, Disposition: "unsupported", Reason: "source payload could not be read or did not match its recorded size", RetrievalLocation: "original Classic XDG attachment store"})
			continue
		}
		item, exists := plannedByID[source.ID]
		if !exists {
			result = append(result, RecordMapping{Family: "attachment", SourceID: legacyID, Disposition: "unsupported", Reason: "attachment ownership could not be resolved", RetrievalLocation: "original Classic XDG attachment store"})
			continue
		}
		result = append(result, RecordMapping{Family: "attachment", SourceID: item.LegacyID, Disposition: "archived", Reason: "quarantined until a human reviews privacy, size, and promotion", RetrievalLocation: item.Path, TargetPath: item.Path, SHA256: item.SHA256})
	}
	for _, item := range p.Tasks {
		if hasClaimHistory(item) {
			result = append(result, RecordMapping{Family: "task_claim_history", SourceID: taskAlias(item), Disposition: "archived", Reason: "claim and session metadata stays local and is not an active lease", RetrievalLocation: ".dyad/local/migrations/<run-id>/source.json"})
		}
	}
	return result
}

func buildLocalManifest(p Project, snapshot Snapshot, report ProjectReport, attachments []PlannedAttachment) localManifest {
	local := localManifest{
		SchemaVersion: 1, Source: snapshot.Source, LegacyProjectID: projectAlias(p.ID), ProjectRoot: p.RootPath,
		SyncSettings: filterSyncRows(snapshot.SyncRows, p.ID),
		ConfigKeys:   append([]string(nil), snapshot.ConfigKeys...),
	}
	for _, item := range p.Tasks {
		if (item.ClaimedBy != nil && *item.ClaimedBy != "") || (item.ClaimedByHarness != nil && *item.ClaimedByHarness != "") || (item.ClaimedByModel != nil && *item.ClaimedByModel != "") || (item.ClaimedBySession != nil && *item.ClaimedBySession != "") || item.ClaimedAt != nil {
			session := localTaskSession{LegacyID: taskAlias(item), ClaimedAt: utcPointer(item.ClaimedAt)}
			if item.ClaimedBy != nil {
				session.ClaimedBy = *item.ClaimedBy
			}
			if item.ClaimedByHarness != nil {
				session.Harness = *item.ClaimedByHarness
			}
			if item.ClaimedByModel != nil {
				session.Model = *item.ClaimedByModel
			}
			if item.ClaimedBySession != nil {
				session.Session = *item.ClaimedBySession
			}
			local.TaskSessions = append(local.TaskSessions, session)
		}
	}
	for _, item := range attachments {
		localAttachment := localAttachment{LegacyID: item.LegacyID, Filename: item.Filename, MediaType: item.MediaType, Size: item.Size, Caption: item.Caption, CreatedAt: item.CreatedAt.UTC(), SupersededBy: item.SupersededBy, DeltaBase: item.DeltaBase, StorageKind: item.StorageKind, SHA256: item.SHA256, Path: item.Path}
		if item.Owner != projectAlias(p.ID) {
			localAttachment.TaskID = item.Owner
		}
		local.AttachmentMetadata = append(local.AttachmentMetadata, localAttachment)
	}
	for _, mapping := range report.Mappings {
		if mapping.Disposition == "excluded" && mapping.Family == "release_git_remote_url" {
			local.ExcludedFields = append(local.ExcludedFields, mapping)
		}
	}
	for _, unknown := range snapshot.UnknownRows {
		if unknown.Exclusion != "" {
			local.UnknownTables = append(local.UnknownTables, unknown)
		}
	}
	return local
}

func renderManifest(id string, created time.Time) string {
	return "schema: dyad/workspace@1\nid: " + yamlString(id) + "\ncreated_at: " + yamlString(formatTime(created)) + "\n"
}

func renderProject(id, legacyID string, p Project) string {
	var body strings.Builder
	body.WriteString("---\nschema: dyad/project@1\nid: " + yamlString(id) + "\nlegacy_id: " + yamlString(legacyID) + "\ntitle: " + yamlString(p.Name) + "\n---\n")
	if p.Description != "" {
		body.WriteString("\n" + ensureTrailingNewline(p.Description))
	}
	body.WriteString("\n\nClassic project registered at " + formatTime(p.CreatedAt) + ".\n")
	return body.String()
}

func renderRootContext(id, projectName string) string {
	return "---\nschema: dyad/context@1\nid: " + yamlString(id) + "\nscope: workspace\nparent_id: null\n---\n\n# " + markdownHeading(projectName) + " workspace\n\n" +
		"For a fresh assignment, read the repository's agent instructions and this context first. Then run `dyad context resolve <TASK_UUID>` and read the listed task, applicable directory context, and directly linked decisions progressively. The resolver returns paths; it does not combine document bodies or expand every transitive link.\n\n" +
		"Edit shared knowledge as ordinary files. Run `dyad validate` before handoff. Task ownership and lifecycle operations use the guarded `dyad task` commands; Classic claims are historical audit data only.\n"
}

func renderIgnore() string {
	return "/local/\n/cache/\n/index/\n/tmp/\n*.db\n*.sqlite\n*.sqlite-*\n*.log\n*.tmp\n"
}

func renderTask(id, legacyID string, item Task, ids map[string]string, attachments []PlannedAttachment) string {
	var out strings.Builder
	out.WriteString("---\nschema: dyad/task@1\nid: " + yamlString(id) + "\nlegacy_id: " + yamlString(legacyID) + "\ntitle: " + yamlString(item.Title) + "\nstatus: " + yamlString(item.Status) + "\n")
	out.WriteString("parent_id: " + mappedNullable("TSK", item.ParentID, ids) + "\n")
	out.WriteString("depends_on: []\n") // Classic had no explicit dependency-edge table; hierarchy is not inferred.
	refs := make([]string, 0, len(item.DecisionIDs))
	for _, decisionID := range item.DecisionIDs {
		if target := ids[sourceIDKey("DEC", decisionID)]; target != "" {
			refs = append(refs, target)
		}
	}
	out.WriteString(yamlStringList("decision_refs", refs))
	out.WriteString("release_id: " + mappedNullable("REL", item.ReleaseID, ids) + "\n")
	out.WriteString(yamlStringList("path_scopes", item.PathScopes))
	out.WriteString("acceptance_criteria:")
	if len(item.AcceptanceCriteria) == 0 {
		out.WriteString(" []\n")
	} else {
		out.WriteByte('\n')
		for _, criterion := range item.AcceptanceCriteria {
			out.WriteString("  - text: " + yamlString(criterion.Text) + "\n    satisfied: " + strconv.FormatBool(criterion.Satisfied) + "\n")
		}
	}
	if item.CompletionRatio != nil {
		out.WriteString("completion_ratio: " + strconv.FormatFloat(*item.CompletionRatio, 'f', -1, 64) + "\n")
	}
	if item.PartialReasonDecisionID != nil {
		out.WriteString("partial_reason_decision_id: " + mappedNullable("DEC", item.PartialReasonDecisionID, ids) + "\n")
	}
	if item.LastSummary != "" {
		out.WriteString("last_summary: " + yamlString(item.LastSummary) + "\n")
	}
	if len(attachments) == 0 {
		out.WriteString("artifact_refs: []\n")
	} else {
		out.WriteString(renderArtifactRefs(attachments))
	}
	out.WriteString("created_at: " + yamlString(formatTime(item.CreatedAt)) + "\nupdated_at: " + yamlString(formatTime(item.UpdatedAt)) + "\n---\n")
	if item.Description != "" {
		out.WriteString("\n" + ensureTrailingNewline(item.Description))
	}
	return out.String()
}

func renderDecision(id, legacyID string, item Decision, ids map[string]string, attachments []PlannedAttachment) string {
	var out strings.Builder
	out.WriteString("---\nschema: dyad/decision@1\nid: " + yamlString(id) + "\nlegacy_id: " + yamlString(legacyID) + "\ntitle: " + yamlString(item.Title) + "\nstatus: " + yamlString(item.Status) + "\n")
	out.WriteString("context: " + yamlString(item.Context) + "\noptions_considered:")
	if len(item.Options) == 0 {
		out.WriteString(" []\n")
	} else {
		out.WriteByte('\n')
		for _, option := range item.Options {
			out.WriteString("  - " + yamlString(option) + "\n")
		}
	}
	out.WriteString("decision: " + yamlString(item.Decision) + "\nconsequences: " + yamlString(item.Consequences) + "\n")
	out.WriteString("decided_at: " + yamlNullableTime(item.DecidedAt) + "\nsuperseded_at: " + yamlNullableTime(item.SupersededAt) + "\n")
	out.WriteString("supersedes_id: " + mappedNullable("DEC", item.SupersedesID, ids) + "\nsuperseded_by_id: " + mappedNullable("DEC", item.SupersededByID, ids) + "\n")
	out.WriteString(yamlStringList("path_scopes", item.PathScopes))
	if len(attachments) == 0 {
		out.WriteString("artifact_refs: []\n")
	} else {
		out.WriteString(renderArtifactRefs(attachments))
	}
	out.WriteString("created_at: " + yamlString(formatTime(item.CreatedAt)) + "\nupdated_at: " + yamlString(formatTime(item.UpdatedAt)) + "\n---\n")
	return out.String()
}

func renderQuestion(id, legacyID string, item Question, ids map[string]string, attachments []PlannedAttachment) string {
	var out strings.Builder
	out.WriteString("---\nschema: dyad/question@1\nid: " + yamlString(id) + "\nlegacy_id: " + yamlString(legacyID) + "\nquestion: " + yamlString(item.Text) + "\npriority: " + yamlString(item.Priority) + "\nstatus: " + yamlString(item.Status) + "\n")
	out.WriteString("task_id: " + mappedNullable("TSK", item.TaskID, ids) + "\nrelease_id: " + mappedNullable("REL", item.ReleaseID, ids) + "\n")
	out.WriteString(yamlStringList("path_scopes", item.PathScopes))
	out.WriteString("resolution_decision_id: " + mappedNullable("DEC", item.ResolutionDecisionID, ids) + "\nresolved_at: " + yamlNullableTime(item.ResolvedAt) + "\n")
	if len(attachments) == 0 {
		out.WriteString("artifact_refs: []\n")
	} else {
		out.WriteString(renderArtifactRefs(attachments))
	}
	out.WriteString("created_at: " + yamlString(formatTime(item.CreatedAt)) + "\nupdated_at: " + yamlString(formatTime(item.UpdatedAt)) + "\n---\n")
	if item.Context != "" {
		out.WriteString("\n## Context\n\n" + ensureTrailingNewline(item.Context))
	}
	return out.String()
}

func renderRelease(id, legacyID string, item Release, p Project, ids map[string]string) string {
	var out strings.Builder
	out.WriteString("---\nschema: dyad/release@1\nid: " + yamlString(id) + "\nlegacy_id: " + yamlString(legacyID) + "\nname: " + yamlString(item.Name) + "\nversion_tag: " + yamlString(item.VersionTag) + "\nstatus: " + yamlString(item.Status) + "\n")
	var taskIDs, questionIDs []string
	for _, task := range p.Tasks {
		if task.ReleaseID != nil && *task.ReleaseID == item.ID {
			taskIDs = append(taskIDs, ids[taskAlias(task)])
		}
	}
	for _, question := range p.Questions {
		if question.ReleaseID != nil && *question.ReleaseID == item.ID {
			questionIDs = append(questionIDs, ids[questionAlias(question)])
		}
	}
	out.WriteString(yamlStringList("task_ids", taskIDs))
	out.WriteString(yamlStringList("question_ids", questionIDs))
	out.WriteString("forced: " + strconv.FormatBool(item.Forced) + "\ncut_at: " + yamlNullableTime(item.CutAt) + "\n")
	remote, _ := redactRemote(item.GitRemoteURL)
	out.WriteString("git_commit: " + yamlString(item.GitCommit) + "\ngit_tag: " + yamlString(item.GitTag) + "\ngit_remote_url: " + yamlString(remote) + "\n")
	out.WriteString("created_at: " + yamlString(formatTime(item.CreatedAt)) + "\nupdated_at: " + yamlString(formatTime(item.UpdatedAt)) + "\n---\n")
	return out.String()
}

func renderArtifactRefs(items []PlannedAttachment) string {
	items = append([]PlannedAttachment(nil), items...)
	sort.Slice(items, func(i, j int) bool { return items[i].LegacyID < items[j].LegacyID })
	var out strings.Builder
	out.WriteString("artifact_refs:\n")
	for _, item := range items {
		out.WriteString("  - path: " + yamlString(item.Path) + "\n    visibility: local\n    sha256: " + yamlString(item.SHA256) + "\n")
		out.WriteString("    legacy_id: " + yamlString(item.LegacyID) + "\n    media_type: " + yamlString(item.MediaType) + "\n")
		if item.Caption != "" {
			out.WriteString("    caption: " + yamlString(item.Caption) + "\n")
		}
	}
	return out.String()
}

func inspectDestination(root string, report ProjectReport) (bool, []string) {
	if root == "" {
		return false, []string{"destination is not available"}
	}
	info, err := os.Lstat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return false, []string{"destination directory does not exist"}
		}
		return false, []string{"destination cannot be inspected"}
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return false, []string{"destination must be a real directory"}
	}
	workspacePath := filepath.Join(root, ".dyad")
	workspaceInfo, err := os.Lstat(workspacePath)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, []string{".dyad cannot be inspected"}
	}
	if workspaceInfo.Mode()&os.ModeSymlink != 0 || !workspaceInfo.IsDir() {
		return false, []string{".dyad exists and is not a real directory"}
	}
	return inspectExistingMigration(workspacePath, report)
}

func inspectExistingMigration(workspacePath string, report ProjectReport) (bool, []string) {
	reportPath := filepath.Join(workspacePath, filepath.FromSlash(strings.TrimPrefix(report.MigrationReport, ".dyad/")))
	expected := make(map[string]FileEvidence, len(report.Files))
	for _, file := range report.Files {
		expected[file.Path] = file
	}
	raw, err := readRegularFileNoSymlink(workspacePath, reportPath)
	if os.IsNotExist(err) {
		if conflicts := inspectPartialFiles(workspacePath, expected, report.MigrationReport); len(conflicts) > 0 {
			return false, conflicts
		}
		return false, nil
	}
	if err != nil {
		return false, []string{"existing migration report cannot be read"}
	}
	var prior ProjectReport
	if err := json.Unmarshal(raw, &prior); err != nil || prior.SourceDigest != report.SourceDigest {
		return false, []string{"existing migration report has different source content"}
	}
	if len(prior.Files) != len(report.Files) {
		return false, []string{"existing migration report has different output coverage"}
	}
	priorByPath := make(map[string]FileEvidence, len(prior.Files))
	for _, file := range prior.Files {
		if _, duplicate := priorByPath[file.Path]; duplicate {
			return false, []string{"existing migration report has duplicate output paths"}
		}
		priorByPath[file.Path] = file
	}
	for path, current := range expected {
		priorFile, exists := priorByPath[path]
		if !exists || current.SHA256 != priorFile.SHA256 || current.Size != priorFile.Size || current.Kind != priorFile.Kind {
			return false, []string{"existing migration report does not match the current source plan"}
		}
		absolute := filepath.Join(workspacePath, filepath.FromSlash(strings.TrimPrefix(path, ".dyad/")))
		digest, size, readErr := digestRegularFileNoSymlink(workspacePath, absolute)
		if readErr != nil || digest != priorFile.SHA256 || size != priorFile.Size {
			return false, []string{"existing migration output was changed or is incomplete"}
		}
	}
	return true, nil
}

func inspectPartialFiles(workspacePath string, expected map[string]FileEvidence, reportPath string) []string {
	allowed := make(map[string]bool, len(expected)+1)
	for path := range expected {
		allowed[filepath.Clean(filepath.FromSlash(strings.TrimPrefix(path, ".dyad/")))] = true
	}
	allowed[filepath.Clean(filepath.FromSlash(strings.TrimPrefix(reportPath, ".dyad/")))] = true
	var conflicts []string
	err := filepath.WalkDir(workspacePath, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == workspacePath {
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			conflicts = append(conflicts, "existing .dyad contains a symlink")
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(workspacePath, path)
		if err != nil {
			return err
		}
		if !allowed[filepath.Clean(relative)] {
			conflicts = append(conflicts, "existing .dyad contains files outside this migration plan")
		}
		return nil
	})
	if err != nil {
		return []string{"existing .dyad cannot be inspected safely"}
	}
	if len(conflicts) > 0 {
		return []string{conflicts[0]}
	}
	for relative, file := range expected {
		absolute := filepath.Join(workspacePath, filepath.FromSlash(strings.TrimPrefix(relative, ".dyad/")))
		digest, size, err := digestRegularFileNoSymlink(workspacePath, absolute)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || digest != file.SHA256 || size != file.Size {
			return []string{"existing migration output conflicts with the source plan"}
		}
	}
	return nil
}

func readRegularFileNoSymlink(root, absolute string) ([]byte, error) {
	if _, _, err := digestRegularFileNoSymlink(root, absolute); err != nil {
		return nil, err
	}
	return os.ReadFile(absolute)
}

func digestRegularFileNoSymlink(root, absolute string) (string, int64, error) {
	relative, err := filepath.Rel(root, absolute)
	if err != nil || !pathIsSafe(filepath.ToSlash(relative)) {
		return "", 0, fmt.Errorf("migration path escapes workspace")
	}
	current := root
	parts := strings.Split(filepath.ToSlash(relative), "/")
	for index, part := range parts {
		current = filepath.Join(current, filepath.FromSlash(part))
		info, err := os.Lstat(current)
		if err != nil {
			return "", 0, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", 0, fmt.Errorf("migration path contains a symlink")
		}
		if index < len(parts)-1 && !info.IsDir() {
			return "", 0, fmt.Errorf("migration path parent is not a directory")
		}
		if index == len(parts)-1 && !info.Mode().IsRegular() {
			return "", 0, fmt.Errorf("migration output is not a regular file")
		}
	}
	file, err := os.Open(absolute)
	if err != nil {
		return "", 0, err
	}
	h := sha256.New()
	size, copyErr := io.Copy(h, file)
	closeErr := file.Close()
	if copyErr != nil {
		return "", size, copyErr
	}
	if closeErr != nil {
		return "", size, closeErr
	}
	return hex.EncodeToString(h.Sum(nil)), size, nil
}

func projectReportBytes(report ProjectReport) ([]byte, error) {
	report.AlreadyApplied = false
	report.Conflicts = nil
	return json.MarshalIndent(report, "", "  ")
}

func selectProjects(all []Project, filter []int64) []Project {
	if len(filter) == 0 {
		result := append([]Project(nil), all...)
		sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
		return result
	}
	include := make(map[int64]bool, len(filter))
	for _, id := range filter {
		include[id] = true
	}
	var result []Project
	for _, item := range all {
		if include[item.ID] {
			result = append(result, item)
			delete(include, item.ID)
		}
	}
	if len(include) > 0 {
		return nil
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

func snapshotForProject(snapshot Snapshot, p Project) Snapshot {
	return Snapshot{
		Source: snapshot.Source, Projects: []Project{p},
		ReplayRows:    filterReplayRows(snapshot.ReplayRows, p.ID),
		SyncRows:      filterSyncRows(snapshot.SyncRows, p.ID),
		SearchRows:    filterSearchRows(snapshot.SearchRows, p.ID),
		ConfigKeys:    append([]string(nil), snapshot.ConfigKeys...),
		UnknownRows:   append([]UnknownTable(nil), snapshot.UnknownRows...),
		SchemaMarkers: append([]SchemaMarker(nil), snapshot.SchemaMarkers...),
		Warnings:      append([]SourceWarning(nil), snapshot.Warnings...),
	}
}

func sortProject(p *Project) {
	sort.Slice(p.Tasks, func(i, j int) bool { return p.Tasks[i].ID < p.Tasks[j].ID })
	sort.Slice(p.Decisions, func(i, j int) bool { return p.Decisions[i].ID < p.Decisions[j].ID })
	sort.Slice(p.Questions, func(i, j int) bool { return p.Questions[i].ID < p.Questions[j].ID })
	sort.Slice(p.Releases, func(i, j int) bool { return p.Releases[i].ID < p.Releases[j].ID })
	sort.Slice(p.Attachments, func(i, j int) bool { return p.Attachments[i].ID < p.Attachments[j].ID })
}

func coverageOf(family string, source, migrated, archived, excluded, unsupported int64) Coverage {
	balanced := source == migrated+archived+excluded
	return Coverage{Family: family, SourceCount: source, MigratedCount: migrated, ArchivedCount: archived, ExcludedCount: excluded, UnsupportedCount: unsupported, Balanced: balanced && unsupported == 0}
}

func formatTime(value time.Time) string { return value.UTC().Format(time.RFC3339Nano) }

func utcPointer(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copy := value.UTC()
	return &copy
}

func yamlNullableTime(value *time.Time) string {
	if value == nil {
		return "null"
	}
	return yamlString(formatTime(*value))
}

func yamlString(value string) string { return strconv.Quote(value) }

func yamlStringList(name string, values []string) string {
	var out strings.Builder
	out.WriteString(name + ":")
	if len(values) == 0 {
		out.WriteString(" []\n")
		return out.String()
	}
	out.WriteByte('\n')
	for _, value := range values {
		out.WriteString("  - " + yamlString(value) + "\n")
	}
	return out.String()
}

func mappedNullable(prefix string, id *int64, ids map[string]string) string {
	if id == nil {
		return "null"
	}
	if canonical := ids[sourceIDKey(prefix, *id)]; canonical != "" {
		return yamlString(canonical)
	}
	return "null"
}

func sourceIDKey(prefix string, id int64) string {
	return prefix + "-source-id:" + strconv.FormatInt(id, 10)
}

func migratedUUIDv7(sourceDigest, recordKey string, createdAt time.Time) string {
	seed := sha256.Sum256([]byte(sourceDigest + "\x00" + recordKey))
	millis := uint64(createdAt.UTC().UnixMilli()) & ((uint64(1) << 48) - 1)
	var id uuid.UUID
	id[0] = byte(millis >> 40)
	id[1] = byte(millis >> 32)
	id[2] = byte(millis >> 24)
	id[3] = byte(millis >> 16)
	id[4] = byte(millis >> 8)
	id[5] = byte(millis)
	id[6] = 0x70 | (seed[0] & 0x0f)
	id[7] = seed[1]
	id[8] = 0x80 | (seed[2] & 0x3f)
	copy(id[9:], seed[3:10])
	return id.String()
}

func projectAlias(id int64) string { return fmt.Sprintf("PROJ-%d", id) }
func taskAlias(item Task) string   { return fmt.Sprintf("TSK-%d", chooseNumber(item.Number, item.ID)) }
func decisionAlias(item Decision) string {
	return fmt.Sprintf("DEC-%d", chooseNumber(item.Number, item.ID))
}
func questionAlias(item Question) string {
	return fmt.Sprintf("Q-%d", chooseNumber(item.Number, item.ID))
}
func releaseAlias(item Release) string {
	return fmt.Sprintf("REL-%d", chooseNumber(item.Number, item.ID))
}
func attachmentAlias(item Attachment) string { return fmt.Sprintf("ATT-%d", item.ID) }

func chooseNumber(number, fallback int64) int64 {
	if number > 0 {
		return number
	}
	return fallback
}

func taskAliasByID(tasks []Task, id int64) string {
	for _, item := range tasks {
		if item.ID == id {
			return taskAlias(item)
		}
	}
	return ""
}
func decisionAliasByID(decisions []Decision, id int64) string {
	for _, item := range decisions {
		if item.ID == id {
			return decisionAlias(item)
		}
	}
	return ""
}
func questionAliasByID(questions []Question, id int64) string {
	for _, item := range questions {
		if item.ID == id {
			return questionAlias(item)
		}
	}
	return ""
}
func releaseAliasByID(releases []Release, id int64) string {
	for _, item := range releases {
		if item.ID == id {
			return releaseAlias(item)
		}
	}
	return ""
}
func attachmentAliasByID(attachments []Attachment, id *int64) string {
	if id == nil {
		return ""
	}
	for _, item := range attachments {
		if item.ID == *id {
			return attachmentAlias(item)
		}
	}
	return ""
}

func safeFileComponent(value string) string {
	var out strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			out.WriteRune(r)
		}
	}
	if out.Len() == 0 {
		return "record"
	}
	return out.String()
}

func safeFilename(value string) string {
	base := filepath.Base(filepath.Clean(value))
	var out strings.Builder
	for _, r := range base {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune("-_.", r) {
			out.WriteRune(r)
		}
	}
	clean := strings.Trim(out.String(), ".")
	if clean == "" {
		return "attachment.bin"
	}
	return clean
}

func hashBytes(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }

func ensureTrailingNewline(value string) string {
	if strings.HasSuffix(value, "\n") {
		return value
	}
	return value + "\n"
}

func markdownHeading(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "Workspace"
	}
	return strings.ReplaceAll(value, "\n", " ")
}

var credentialPattern = regexp.MustCompile(`(?i)(token|secret|password|api[_-]?key)=`)

func redactRemote(value string) (string, bool) {
	parsed, err := url.Parse(value)
	if err == nil && parsed.User != nil && parsed.User.String() != "" {
		return "", true
	}
	if credentialPattern.MatchString(value) {
		return "", true
	}
	return value, false
}

func filterReplayRows(items []ReplayRow, projectID int64) []ReplayRow {
	var result []ReplayRow
	for _, item := range items {
		if item.ProjectID == projectID {
			result = append(result, item)
		}
	}
	return result
}
func filterSyncRows(items []SyncSetting, projectID int64) []SyncSetting {
	var result []SyncSetting
	for _, item := range items {
		if item.ProjectID == projectID {
			result = append(result, item)
		}
	}
	return result
}
func filterSearchRows(items []SearchRow, projectID int64) []SearchRow {
	var result []SearchRow
	for _, item := range items {
		if item.ProjectID == projectID {
			result = append(result, item)
		}
	}
	return result
}
func countReplayRows(items []ReplayRow, projectID int64) int {
	count := 0
	for _, item := range items {
		if item.ProjectID == projectID {
			count++
		}
	}
	return count
}
func countSyncRows(items []SyncSetting, projectID int64) int {
	count := 0
	for _, item := range items {
		if item.ProjectID == projectID {
			count++
		}
	}
	return count
}
func countSearchRows(items []SearchRow, projectID int64) int {
	count := 0
	for _, item := range items {
		if item.ProjectID == projectID {
			count++
		}
	}
	return count
}

func hasClaimHistory(item Task) bool {
	return (item.ClaimedBy != nil && *item.ClaimedBy != "") ||
		(item.ClaimedByHarness != nil && *item.ClaimedByHarness != "") ||
		(item.ClaimedByModel != nil && *item.ClaimedByModel != "") ||
		(item.ClaimedBySession != nil && *item.ClaimedBySession != "") || item.ClaimedAt != nil
}

func optionsRootLabel(targetRoot, registered string) string {
	if targetRoot == registered {
		return "registered-project-root"
	}
	return "provided-destination"
}

func destinationLabel(value string) string {
	if value == "registered-project-root" {
		return "registered project root"
	}
	if value == "provided-destination" {
		return "provided destination"
	}
	return "project root"
}

func inspectRootPath(root string) bool {
	info, err := os.Lstat(root)
	return err == nil && info.Mode()&os.ModeSymlink == 0 && info.IsDir()
}

func pathIsSafe(relative string) bool {
	clean := path.Clean(relative)
	return relative != "" && !path.IsAbs(relative) && clean != ".." && !strings.HasPrefix(clean, "../") && !strings.Contains(relative, "\\")
}

func digestWriter(writer io.Writer) io.Writer { return writer }
