// Package export writes and reads portable Dyad project snapshots and derived
// raw ledger directories.
package export

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/project"
)

const (
	// FormatName identifies a Dyad snapshot document.
	FormatName = "dyad-snapshot"
	// FormatVersion is the snapshot graph version this package writes and reads.
	FormatVersion = 1
	// ArchiveExtension is the portable compressed snapshot extension.
	ArchiveExtension = ".dyadpack"
	// JSONExtension is the extension used for sanitized graph exports.
	JSONExtension = ".json"

	// RawFormat identifies a per-record raw ledger directory.
	RawFormat = "dyad-ledger"
	// RawVersion is the raw ledger layout version this package writes.
	RawVersion = 1

	snapshotEntry    = "snapshot.json"
	attachmentsEntry = "attachments/"
)

// RawManifest is the header of a per-record raw ledger directory.
type RawManifest struct {
	Format  string          `json:"format"`
	Version int             `json:"version"`
	Project ProjectSnapshot `json:"project"`
}

// Strategy selects how import treats an existing record with the same ID in
// the target project.
type Strategy string

const (
	// StrategyUpsert inserts missing records and updates conflicting target
	// records while keeping local-only records.
	StrategyUpsert Strategy = "upsert"
	// StrategyOverwrite replaces the target project's graph with the snapshot.
	StrategyOverwrite Strategy = "overwrite"
	// StrategySkip inserts missing records and leaves conflicting target
	// records untouched.
	StrategySkip Strategy = "skip"
)

// String returns the persisted strategy value.
func (s Strategy) String() string {
	return string(s)
}

// Valid reports whether s is a known import strategy.
func (s Strategy) Valid() bool {
	switch s {
	case StrategyUpsert, StrategyOverwrite, StrategySkip:
		return true
	default:
		return false
	}
}

// ParseStrategy parses a case-insensitive import strategy.
func ParseStrategy(value string) (Strategy, error) {
	strategy := Strategy(strings.ToLower(strings.TrimSpace(value)))
	if !strategy.Valid() {
		return "", fmt.Errorf("%w: invalid import strategy %q", core.ErrInvalidInput, value)
	}
	return strategy, nil
}

// Counts summarizes the records in a project snapshot.
type Counts struct {
	Releases    int `json:"releases"`
	Decisions   int `json:"decisions"`
	Tasks       int `json:"tasks"`
	Questions   int `json:"questions"`
	Attachments int `json:"attachments"`
}

// Snapshot is the versioned JSON graph stored in a .dyadpack or written by a
// sanitized JSON export.
type Snapshot struct {
	Format      string               `json:"format"`
	Version     int                  `json:"version"`
	ExportedAt  time.Time            `json:"exported_at"`
	Project     ProjectSnapshot      `json:"project"`
	Releases    []ReleaseSnapshot    `json:"releases"`
	Decisions   []DecisionSnapshot   `json:"decisions"`
	Tasks       []TaskSnapshot       `json:"tasks"`
	Questions   []QuestionSnapshot   `json:"questions"`
	Attachments []AttachmentSnapshot `json:"attachments"`
}

// ProjectSnapshot carries portable project identity. The repository root is
// deliberately absent: import re-anchors the project from the working
// directory.
type ProjectSnapshot struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// ReleaseSnapshot is one milestone in a snapshot.
type ReleaseSnapshot struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	VersionTag   string     `json:"version_tag"`
	GitCommit    string     `json:"git_commit,omitempty"`
	GitTag       string     `json:"git_tag,omitempty"`
	GitRemoteURL string     `json:"git_remote_url,omitempty"`
	Status       string     `json:"status"`
	Forced       bool       `json:"forced"`
	CutAt        *time.Time `json:"cut_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// DecisionSnapshot is one architectural decision in a snapshot.
type DecisionSnapshot struct {
	ID                string     `json:"id"`
	Title             string     `json:"title"`
	Context           string     `json:"context,omitempty"`
	OptionsConsidered []string   `json:"options_considered"`
	Decision          string     `json:"decision"`
	Consequences      string     `json:"consequences,omitempty"`
	PathScopes        []string   `json:"path_scopes"`
	Status            string     `json:"status"`
	SupersedesID      *string    `json:"supersedes_id,omitempty"`
	SupersededByID    *string    `json:"superseded_by_id,omitempty"`
	DecidedAt         *time.Time `json:"decided_at,omitempty"`
	SupersededAt      *time.Time `json:"superseded_at,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

// AcceptanceCriterionSnapshot is one ordered task requirement.
type AcceptanceCriterionSnapshot struct {
	Text      string `json:"text"`
	Satisfied bool   `json:"satisfied"`
}

// TaskSnapshot is one task in a snapshot.
type TaskSnapshot struct {
	ID                      string                        `json:"id"`
	ParentID                *string                       `json:"parent_id,omitempty"`
	Title                   string                        `json:"title"`
	Description             string                        `json:"description,omitempty"`
	PathScopes              []string                      `json:"path_scopes"`
	AcceptanceCriteria      []AcceptanceCriterionSnapshot `json:"acceptance_criteria"`
	DecisionIDs             []string                      `json:"decision_ids,omitempty"`
	ReleaseID               *string                       `json:"release_id,omitempty"`
	Status                  string                        `json:"status"`
	CompletionRatio         *float64                      `json:"completion_ratio,omitempty"`
	PartialReasonDecisionID *string                       `json:"partial_reason_decision_id,omitempty"`
	ClaimedBy               *string                       `json:"claimed_by,omitempty"`
	ClaimedByHarness        *string                       `json:"claimed_by_harness,omitempty"`
	ClaimedByModel          *string                       `json:"claimed_by_model,omitempty"`
	ClaimedBySession        *string                       `json:"claimed_by_session,omitempty"`
	ClaimedAt               *time.Time                    `json:"claimed_at,omitempty"`
	LastSummary             string                        `json:"last_summary,omitempty"`
	CreatedAt               time.Time                     `json:"created_at"`
	UpdatedAt               time.Time                     `json:"updated_at"`
}

// QuestionSnapshot is one open question in a snapshot.
type QuestionSnapshot struct {
	ID                   string     `json:"id"`
	TaskID               *string    `json:"task_id,omitempty"`
	ReleaseID            *string    `json:"release_id,omitempty"`
	PathScopes           []string   `json:"path_scopes"`
	Question             string     `json:"question"`
	Context              string     `json:"context,omitempty"`
	Priority             string     `json:"priority"`
	Status               string     `json:"status"`
	ResolutionDecisionID *string    `json:"resolution_decision_id,omitempty"`
	ResolvedAt           *time.Time `json:"resolved_at,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

// AttachmentSnapshot is one stored file in a snapshot. File is set for
// .dyadpack archives and raw directories; it is absent from sanitized JSON
// exports.
type AttachmentSnapshot struct {
	ID string `json:"id"`
	// TaskID is absent for project-owned files.
	TaskID    *string   `json:"task_id,omitempty"`
	Filename  string    `json:"filename"`
	MediaType string    `json:"media_type"`
	Size      int64     `json:"size"`
	Caption   string    `json:"caption,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	File      string    `json:"file,omitempty"`
	// SupersededBy is the newer revision that replaced this one.
	SupersededBy string `json:"superseded_by,omitempty"`
}

// ExportInput selects the project and destination for a snapshot export.
type ExportInput struct {
	ProjectID core.ProjectID
	Path      string
	Writer    io.Writer
	JSON      bool
	// Raw writes a deterministic per-record directory at Path instead of a
	// snapshot. Writer and JSON are not used.
	Raw bool
}

// ExportResult reports what an export wrote. Path is filled by the adapter
// that owns the destination file.
type ExportResult struct {
	Project project.Project
	Path    string
	Counts  Counts
}

// ImportInput selects the snapshot and conflict strategy for an import.
type ImportInput struct {
	ProjectID core.ProjectID
	Path      string
	Strategy  Strategy
}

// ImportResult reports what an import changed.
type ImportResult struct {
	Project     project.Project
	Strategy    Strategy
	Created     int
	Updated     int
	Skipped     int
	Deleted     int
	Attachments int
}

// SnapshotInfo is the metadata available before importing.
type SnapshotInfo struct {
	ProjectName string
	ExportedAt  time.Time
	Counts      Counts
}
