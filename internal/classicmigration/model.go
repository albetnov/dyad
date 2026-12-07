// Package classicmigration exports Classic project records into the new
// repository-native workspace protocol.
package classicmigration

import (
	"context"
	"encoding/json"
	"io"
	"time"
)

// Source is a read-only session over a Classic ledger. Implementations must
// not migrate, repair, or otherwise mutate the source database or payloads.
type Source interface {
	Snapshot(context.Context, map[string]string) (Snapshot, error)
	CopyAttachment(context.Context, int64, io.Writer) error
	Close() error
}

// Snapshot is one consistent set of Classic records and local-only metadata.
type Snapshot struct {
	Source        SourceInfo      `json:"source"`
	Projects      []Project       `json:"projects"`
	ReplayRows    []ReplayRow     `json:"replay_rows,omitempty"`
	SyncRows      []SyncSetting   `json:"sync_rows,omitempty"`
	SearchRows    []SearchRow     `json:"search_rows,omitempty"`
	SchemaMarkers []SchemaMarker  `json:"schema_markers,omitempty"`
	ConfigKeys    []string        `json:"config_keys,omitempty"`
	UnknownRows   []UnknownTable  `json:"unknown_tables,omitempty"`
	Warnings      []SourceWarning `json:"warnings,omitempty"`
}

// SourceInfo contains locations that may only be written to the ignored local
// migration manifest, never to tracked workspace documents.
type SourceInfo struct {
	DatabasePath   string `json:"database_path"`
	AttachmentsDir string `json:"attachments_dir"`
	ConfigPath     string `json:"config_path,omitempty"`
}

// Project contains all durable Classic records owned by one project.
type Project struct {
	ID                int64             `json:"id"`
	Name              string            `json:"name"`
	Description       string            `json:"description"`
	RootPath          string            `json:"root_path"`
	LegacyMirrorPath  string            `json:"legacy_mirror_path,omitempty"`
	CreatedAt         time.Time         `json:"created_at"`
	Tasks             []Task            `json:"tasks"`
	Decisions         []Decision        `json:"decisions"`
	Questions         []Question        `json:"questions"`
	Releases          []Release         `json:"releases"`
	Attachments       []Attachment      `json:"attachments"`
	TaskScopeRows     []ScopeRow        `json:"task_scope_rows,omitempty"`
	TaskCriterionRows []CriterionRow    `json:"task_criterion_rows,omitempty"`
	DecisionScopeRows []ScopeRow        `json:"decision_scope_rows,omitempty"`
	QuestionScopeRows []ScopeRow        `json:"question_scope_rows,omitempty"`
	TaskDecisionRefs  []TaskDecisionRef `json:"task_decision_refs,omitempty"`
}

// Task is a Classic task without active-lease semantics.
type Task struct {
	ID                      int64       `json:"id"`
	Number                  int64       `json:"number"`
	ParentID                *int64      `json:"parent_id,omitempty"`
	Title                   string      `json:"title"`
	Description             string      `json:"description"`
	Status                  string      `json:"status"`
	ClaimedBy               *string     `json:"claimed_by,omitempty"`
	ClaimedByHarness        *string     `json:"claimed_by_harness,omitempty"`
	ClaimedByModel          *string     `json:"claimed_by_model,omitempty"`
	ClaimedBySession        *string     `json:"claimed_by_session,omitempty"`
	ClaimedAt               *time.Time  `json:"claimed_at,omitempty"`
	LastSummary             string      `json:"last_summary"`
	CreatedAt               time.Time   `json:"created_at"`
	UpdatedAt               time.Time   `json:"updated_at"`
	CompletionRatio         *float64    `json:"completion_ratio,omitempty"`
	PartialReasonDecisionID *int64      `json:"partial_reason_decision_id,omitempty"`
	ReleaseID               *int64      `json:"release_id,omitempty"`
	PathScopes              []string    `json:"path_scopes"`
	AcceptanceCriteria      []Criterion `json:"acceptance_criteria"`
	DecisionIDs             []int64     `json:"decision_ids"`
}

// Criterion is one ordered task acceptance criterion.
type Criterion struct {
	Text      string `json:"text"`
	Satisfied bool   `json:"satisfied"`
}

// Decision is one Classic architectural decision.
type Decision struct {
	ID             int64      `json:"id"`
	Number         int64      `json:"number"`
	Title          string     `json:"title"`
	Context        string     `json:"context"`
	Options        []string   `json:"options"`
	Decision       string     `json:"decision"`
	Consequences   string     `json:"consequences"`
	Status         string     `json:"status"`
	SupersedesID   *int64     `json:"supersedes_id,omitempty"`
	SupersededByID *int64     `json:"superseded_by_id,omitempty"`
	DecidedAt      *time.Time `json:"decided_at,omitempty"`
	SupersededAt   *time.Time `json:"superseded_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	PathScopes     []string   `json:"path_scopes"`
}

// Question is one Classic open or resolved question.
type Question struct {
	ID                   int64      `json:"id"`
	Number               int64      `json:"number"`
	TaskID               *int64     `json:"task_id,omitempty"`
	ReleaseID            *int64     `json:"release_id,omitempty"`
	Text                 string     `json:"question"`
	Context              string     `json:"context"`
	Priority             string     `json:"priority"`
	Status               string     `json:"status"`
	ResolutionDecisionID *int64     `json:"resolution_decision_id,omitempty"`
	ResolvedAt           *time.Time `json:"resolved_at,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
	PathScopes           []string   `json:"path_scopes"`
}

// Release is one Classic milestone and its passive Git metadata.
type Release struct {
	ID           int64      `json:"id"`
	Number       int64      `json:"number"`
	Name         string     `json:"name"`
	VersionTag   string     `json:"version_tag"`
	GitCommit    string     `json:"git_commit"`
	GitTag       string     `json:"git_tag"`
	GitRemoteURL string     `json:"git_remote_url"`
	Status       string     `json:"status"`
	Forced       bool       `json:"forced"`
	CutAt        *time.Time `json:"cut_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// Attachment is one Classic attachment revision. Payload bytes are streamed
// from Source.CopyAttachment and are never embedded in the tracked report.
type Attachment struct {
	ID             int64     `json:"id"`
	TaskID         *int64    `json:"task_id,omitempty"`
	Filename       string    `json:"filename"`
	MediaType      string    `json:"media_type"`
	Size           int64     `json:"size"`
	Caption        string    `json:"caption"`
	CreatedAt      time.Time `json:"created_at"`
	SupersededByID *int64    `json:"superseded_by_id,omitempty"`
	StorageKind    string    `json:"storage_kind"`
	DeltaBaseID    *int64    `json:"delta_base_id,omitempty"`
}

// ScopeRow identifies a persisted ordered path-scope row for coverage reports.
type ScopeRow struct {
	ID      int64  `json:"id"`
	OwnerID int64  `json:"owner_id"`
	Scope   string `json:"scope"`
}

// CriterionRow identifies a persisted acceptance-criterion row.
type CriterionRow struct {
	ID        int64  `json:"id"`
	TaskID    int64  `json:"task_id"`
	Text      string `json:"text"`
	Satisfied bool   `json:"satisfied"`
}

// TaskDecisionRef identifies one ordered task-to-decision edge.
type TaskDecisionRef struct {
	TaskID     int64 `json:"task_id"`
	DecisionID int64 `json:"decision_id"`
}

// ReplayRow is a Classic MCP replay record. It remains local operational data
// and is explicitly excluded from the new workspace.
type ReplayRow struct {
	ID        int64  `json:"id"`
	ProjectID int64  `json:"project_id"`
	Version   string `json:"version"`
	Operation string `json:"operation"`
	RequestID string `json:"request_id"`
}

// SyncSetting is a local raw-ledger mirror setting that remains outside Git.
type SyncSetting struct {
	ProjectID  int64  `json:"project_id"`
	MirrorPath string `json:"mirror_path"`
}

// SearchRow represents a derived Classic search record, which is not migrated.
type SearchRow struct {
	ID        int64 `json:"id"`
	ProjectID int64 `json:"project_id"`
}

// SchemaMarker is a completed Classic schema migration marker. It is local
// implementation metadata, not a collaborative record.
type SchemaMarker struct {
	Version int64 `json:"version"`
}

// UnknownTable reports a source table not understood by this migration version.
type UnknownTable struct {
	Name      string            `json:"name"`
	Count     int64             `json:"count"`
	Exclusion string            `json:"exclusion,omitempty"`
	Rows      []json.RawMessage `json:"rows,omitempty"`
}

// SourceWarning reports a condition that needs review but does not silently
// remove a source record.
type SourceWarning struct {
	Code        string `json:"code"`
	SourceID    string `json:"source_id,omitempty"`
	Message     string `json:"message"`
	Remediation string `json:"remediation"`
}
