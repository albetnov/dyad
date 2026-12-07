// Package classic opens the preserved Classic ledger through a strictly
// read-only SQLite connection and its existing domain read services.
package classic

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/classicmigration"
	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/project"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
	store "github.com/albetnov/dyad/internal/store/sqlite"
	"github.com/albetnov/dyad/internal/task"
	"github.com/pelletier/go-toml/v2"
	"gorm.io/gorm"
)

// Open starts a read-only session. It does not create directories, run schema
// migrations, or write Classic's derived attachment caches.
func Open(ctx context.Context, databasePath, attachmentsPath, configPath string) (*Session, error) {
	db, err := store.OpenReadOnly(ctx, store.Options{Path: databasePath})
	if err != nil {
		return nil, fmt.Errorf("open Classic ledger read-only: %w", err)
	}
	tx := db.Gorm.Begin()
	if tx.Error != nil {
		_ = db.Close()
		return nil, fmt.Errorf("begin Classic read snapshot: %w", tx.Error)
	}
	clock := core.SystemClock{}
	projects := project.NewService(store.NewProjectRepository(tx))
	decisions := decision.NewService(store.NewDecisionRepository(tx), clock)
	releases := release.NewService(store.NewReleaseRepository(tx), nil, clock)
	tasks := task.NewService(store.NewTaskRepository(tx), decisions, releases, clock)
	questions := question.NewService(store.NewQuestionRepository(tx), tasks, releases, decisions, clock)
	attachments := attachment.NewService(store.NewAttachmentRepository(tx), tasks, clock, attachmentsPath)
	return &Session{
		db: db, tx: tx, projects: projects, tasks: tasks, decisions: decisions,
		questions: questions, releases: releases, attachments: attachments,
		databasePath: databasePath, attachmentsPath: attachmentsPath, configPath: configPath,
	}, nil
}

// Session keeps one read snapshot open until its caller finishes hashing or
// copying attachment revisions.
type Session struct {
	db              *store.DB
	tx              *gorm.DB
	projects        *project.Service
	tasks           *task.Service
	decisions       *decision.Service
	questions       *question.Service
	releases        *release.Service
	attachments     *attachment.Service
	databasePath    string
	attachmentsPath string
	configPath      string
	closed          bool
}

// Snapshot reads all projects and their records from the current read-only
// transaction. Unknown tables are reported and only copied into the local
// archive when the caller supplies an explicit exclusion reason.
func (s *Session) Snapshot(ctx context.Context, excludedTables map[string]string) (classicmigration.Snapshot, error) {
	projects, err := s.projects.List(ctx)
	if err != nil {
		return classicmigration.Snapshot{}, fmt.Errorf("list Classic projects: %w", err)
	}
	snapshot := classicmigration.Snapshot{
		Source:   classicmigration.SourceInfo{DatabasePath: s.databasePath, AttachmentsDir: s.attachmentsPath, ConfigPath: s.configPath},
		Projects: make([]classicmigration.Project, 0, len(projects)),
	}
	for _, current := range projects {
		projectID := current.ID
		p := classicmigration.Project{
			ID: int64(projectID), Name: current.Name, Description: current.Description,
			RootPath: current.RootPath, CreatedAt: current.CreatedAt.UTC(),
		}
		legacyMirror := filepath.Join(current.RootPath, ".dyad", "ledger")
		if _, statErr := os.Lstat(legacyMirror); statErr == nil {
			p.LegacyMirrorPath = legacyMirror
		} else if !os.IsNotExist(statErr) {
			snapshot.Warnings = append(snapshot.Warnings, classicmigration.SourceWarning{
				Code: "legacy_mirror_unavailable", SourceID: fmt.Sprintf("PROJ-%d", projectID),
				Message:     "the existing Classic raw mirror could not be inspected",
				Remediation: "Keep the original project files intact and inspect .dyad/ledger before cutover.",
			})
		}
		legacyTasks, err := s.tasks.List(ctx, task.ListInput{ProjectID: projectID})
		if err != nil {
			return snapshot, fmt.Errorf("list Classic tasks for PROJ-%d: %w", projectID, err)
		}
		for _, item := range legacyTasks {
			converted := classicmigration.Task{
				ID: int64(item.ID), Number: int64(item.Number), Title: item.Title,
				Description: item.Description, Status: item.Status.String(),
				ClaimedBy: item.ClaimedBy, ClaimedByHarness: item.ClaimedByHarness,
				ClaimedByModel: item.ClaimedByModel, ClaimedBySession: item.ClaimedBySession,
				ClaimedAt: utcPointer(item.ClaimedAt), LastSummary: item.LastSummary,
				CreatedAt: item.CreatedAt.UTC(), UpdatedAt: item.UpdatedAt.UTC(),
				CompletionRatio: item.CompletionRatio, PathScopes: append([]string(nil), item.PathScopes...),
				DecisionIDs:        make([]int64, 0, len(item.DecisionIDs)),
				AcceptanceCriteria: make([]classicmigration.Criterion, 0, len(item.AcceptanceCriteria)),
			}
			if item.ParentID != nil {
				converted.ParentID = ptr(int64(*item.ParentID))
			}
			if item.ReleaseID != nil {
				converted.ReleaseID = ptr(int64(*item.ReleaseID))
			}
			if item.PartialReasonDecisionID != nil {
				converted.PartialReasonDecisionID = ptr(int64(*item.PartialReasonDecisionID))
			}
			for _, id := range item.DecisionIDs {
				converted.DecisionIDs = append(converted.DecisionIDs, int64(id))
			}
			for _, criterion := range item.AcceptanceCriteria {
				converted.AcceptanceCriteria = append(converted.AcceptanceCriteria, classicmigration.Criterion{Text: criterion.Text, Satisfied: criterion.Satisfied})
			}
			p.Tasks = append(p.Tasks, converted)
		}
		legacyDecisions, err := s.decisions.List(ctx, decision.ListInput{ProjectID: projectID})
		if err != nil {
			return snapshot, fmt.Errorf("list Classic decisions for PROJ-%d: %w", projectID, err)
		}
		for _, item := range legacyDecisions {
			p.Decisions = append(p.Decisions, classicmigration.Decision{
				ID: int64(item.ID), Number: int64(item.Number), Title: item.Title,
				Context: item.Context, Options: append([]string(nil), item.OptionsConsidered...),
				Decision: item.Decision, Consequences: item.Consequences, Status: item.Status.String(),
				SupersedesID: decisionID(item.SupersedesID), SupersededByID: decisionID(item.SupersededByID),
				DecidedAt: utcPointer(item.DecidedAt), SupersededAt: utcPointer(item.SupersededAt),
				CreatedAt: item.CreatedAt.UTC(), UpdatedAt: item.UpdatedAt.UTC(), PathScopes: append([]string(nil), item.PathScopes...),
			})
		}
		legacyQuestions, err := s.questions.List(ctx, question.ListInput{ProjectID: projectID})
		if err != nil {
			return snapshot, fmt.Errorf("list Classic questions for PROJ-%d: %w", projectID, err)
		}
		for _, item := range legacyQuestions {
			p.Questions = append(p.Questions, classicmigration.Question{
				ID: int64(item.ID), Number: int64(item.Number), TaskID: taskID(item.TaskID),
				ReleaseID: releaseID(item.ReleaseID), Text: item.Question, Context: item.Context,
				Priority: item.Priority.String(), Status: item.Status.String(),
				ResolutionDecisionID: decisionID(item.ResolutionDecisionID), ResolvedAt: utcPointer(item.ResolvedAt),
				CreatedAt: item.CreatedAt.UTC(), UpdatedAt: item.UpdatedAt.UTC(), PathScopes: append([]string(nil), item.PathScopes...),
			})
		}
		legacyReleases, err := s.releases.List(ctx, release.ListInput{ProjectID: projectID})
		if err != nil {
			return snapshot, fmt.Errorf("list Classic releases for PROJ-%d: %w", projectID, err)
		}
		for _, item := range legacyReleases {
			p.Releases = append(p.Releases, classicmigration.Release{
				ID: int64(item.ID), Number: int64(item.Number), Name: item.Name, VersionTag: item.VersionTag,
				GitCommit: item.GitCommit, GitTag: item.GitTag, GitRemoteURL: item.GitRemoteURL,
				Status: item.Status.String(), Forced: item.Forced, CutAt: utcPointer(item.CutAt),
				CreatedAt: item.CreatedAt.UTC(), UpdatedAt: item.UpdatedAt.UTC(),
			})
		}
		legacyAttachments, err := s.attachments.List(ctx, attachment.ListInput{ProjectID: projectID, IncludeSuperseded: true})
		if err != nil {
			return snapshot, fmt.Errorf("list Classic attachments for PROJ-%d: %w", projectID, err)
		}
		for _, item := range legacyAttachments {
			p.Attachments = append(p.Attachments, classicmigration.Attachment{
				ID: int64(item.ID), TaskID: taskID(item.TaskID), Filename: item.Filename,
				MediaType: item.MediaType, Size: item.Size, Caption: item.Caption,
				CreatedAt: item.CreatedAt.UTC(), SupersededByID: attachmentID(item.SupersededByID),
				StorageKind: string(item.StorageKind), DeltaBaseID: attachmentID(item.DeltaBaseID),
			})
		}
		if err := s.loadChildRows(ctx, &p); err != nil {
			return snapshot, err
		}
		snapshot.Projects = append(snapshot.Projects, p)
	}
	if err := s.loadOperationalRows(ctx, &snapshot); err != nil {
		return snapshot, err
	}
	if err := s.loadConfigKeys(&snapshot); err != nil {
		snapshot.Warnings = append(snapshot.Warnings, classicmigration.SourceWarning{
			Code: "config_unreadable", Message: "Classic user configuration could not be inventoried",
			Remediation: "Keep the original XDG configuration intact and inspect it before cutover.",
		})
	}
	if err := s.loadUnknownTables(ctx, &snapshot, excludedTables); err != nil {
		return snapshot, err
	}
	return snapshot, nil
}

// CopyAttachment exports one revision without writing or consulting derived
// .final cache files.
func (s *Session) CopyAttachment(ctx context.Context, id int64, dst io.Writer) error {
	_, _, err := s.attachments.ExportRevision(ctx, core.AttachmentID(id), dst)
	return err
}

// Close ends the read-only transaction and releases the SQLite handle.
func (s *Session) Close() error {
	if s == nil || s.closed {
		return nil
	}
	s.closed = true
	rollbackErr := s.tx.Rollback().Error
	closeErr := s.db.Close()
	if rollbackErr != nil {
		return fmt.Errorf("close Classic read snapshot: %w", rollbackErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close Classic read-only ledger: %w", closeErr)
	}
	return nil
}

func (s *Session) loadChildRows(ctx context.Context, p *classicmigration.Project) error {
	var scopes []classicmigration.ScopeRow
	if err := s.tx.WithContext(ctx).Raw("SELECT id, task_id AS owner_id, scope FROM task_path_scopes ORDER BY id").Scan(&scopes).Error; err != nil {
		return fmt.Errorf("read Classic task path scopes: %w", err)
	}
	for _, row := range scopes {
		if hasTask(p.Tasks, row.OwnerID) {
			p.TaskScopeRows = append(p.TaskScopeRows, row)
		}
	}
	var criteria []classicmigration.CriterionRow
	if err := s.tx.WithContext(ctx).Raw("SELECT id, task_id, text, satisfied FROM task_acceptance_criteria ORDER BY id").Scan(&criteria).Error; err != nil {
		return fmt.Errorf("read Classic task criteria: %w", err)
	}
	for _, row := range criteria {
		if hasTask(p.Tasks, row.TaskID) {
			p.TaskCriterionRows = append(p.TaskCriterionRows, row)
		}
	}
	var decisionScopes []classicmigration.ScopeRow
	if err := s.tx.WithContext(ctx).Raw("SELECT id, decision_id AS owner_id, scope FROM decision_path_scopes ORDER BY id").Scan(&decisionScopes).Error; err != nil {
		return fmt.Errorf("read Classic decision scopes: %w", err)
	}
	for _, row := range decisionScopes {
		if hasDecision(p.Decisions, row.OwnerID) {
			p.DecisionScopeRows = append(p.DecisionScopeRows, row)
		}
	}
	var questionScopes []classicmigration.ScopeRow
	if err := s.tx.WithContext(ctx).Raw("SELECT id, question_id AS owner_id, scope FROM question_path_scopes ORDER BY id").Scan(&questionScopes).Error; err != nil {
		return fmt.Errorf("read Classic question scopes: %w", err)
	}
	for _, row := range questionScopes {
		if hasQuestion(p.Questions, row.OwnerID) {
			p.QuestionScopeRows = append(p.QuestionScopeRows, row)
		}
	}
	var refs []struct {
		TaskID     int64
		DecisionID int64
	}
	if err := s.tx.WithContext(ctx).Raw("SELECT task_id, decision_id FROM task_decision_refs ORDER BY task_id, position").Scan(&refs).Error; err != nil {
		return fmt.Errorf("read Classic task decision references: %w", err)
	}
	for _, ref := range refs {
		if hasTask(p.Tasks, ref.TaskID) {
			p.TaskDecisionRefs = append(p.TaskDecisionRefs, classicmigration.TaskDecisionRef{TaskID: ref.TaskID, DecisionID: ref.DecisionID})
		}
	}
	return nil
}

func (s *Session) loadOperationalRows(ctx context.Context, snapshot *classicmigration.Snapshot) error {
	var replayRows []classicmigration.ReplayRow
	if err := s.tx.WithContext(ctx).Raw("SELECT rowid AS id, project_id, version, operation, request_id FROM mcp_replays ORDER BY rowid").Scan(&replayRows).Error; err != nil {
		return fmt.Errorf("read Classic MCP replay rows: %w", err)
	}
	snapshot.ReplayRows = replayRows
	var syncRows []classicmigration.SyncSetting
	if err := s.tx.WithContext(ctx).Raw("SELECT project_id, mirror_path FROM sync_settings ORDER BY project_id").Scan(&syncRows).Error; err != nil {
		return fmt.Errorf("read Classic sync settings: %w", err)
	}
	snapshot.SyncRows = syncRows
	var searchRows []classicmigration.SearchRow
	if err := s.tx.WithContext(ctx).Raw("SELECT rowid AS id, project_id FROM search_index ORDER BY rowid").Scan(&searchRows).Error; err != nil {
		return fmt.Errorf("read Classic search index counts: %w", err)
	}
	snapshot.SearchRows = searchRows
	var markerTableCount int64
	if err := s.tx.WithContext(ctx).Raw("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='dyad_relationship_migration'").Scan(&markerTableCount).Error; err != nil {
		return fmt.Errorf("check Classic schema migration marker: %w", err)
	}
	if markerTableCount > 0 {
		var markers []classicmigration.SchemaMarker
		if err := s.tx.WithContext(ctx).Raw("SELECT version FROM dyad_relationship_migration ORDER BY version").Scan(&markers).Error; err != nil {
			return fmt.Errorf("read Classic schema migration markers: %w", err)
		}
		snapshot.SchemaMarkers = markers
	}
	return nil
}

func (s *Session) loadConfigKeys(snapshot *classicmigration.Snapshot) error {
	if s.configPath == "" {
		return nil
	}
	raw, err := os.ReadFile(s.configPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var data map[string]any
	if err := toml.Unmarshal(raw, &data); err != nil {
		return err
	}
	snapshot.ConfigKeys = flattenKeys(data, "")
	sort.Strings(snapshot.ConfigKeys)
	return nil
}

func (s *Session) loadUnknownTables(ctx context.Context, snapshot *classicmigration.Snapshot, exclusions map[string]string) error {
	rows, err := s.tx.WithContext(ctx).Raw("SELECT name FROM sqlite_master WHERE type='table' ORDER BY name").Rows()
	if err != nil {
		return fmt.Errorf("list Classic SQLite tables: %w", err)
	}
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			_ = rows.Close()
			return fmt.Errorf("read Classic SQLite table name: %w", err)
		}
		names = append(names, name)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate Classic SQLite tables: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close Classic SQLite table inventory: %w", err)
	}
	known := map[string]bool{
		"projects": true, "tasks": true, "task_path_scopes": true, "task_acceptance_criteria": true,
		"task_decision_refs": true, "decisions": true, "decision_path_scopes": true,
		"questions": true, "question_path_scopes": true, "releases": true,
		"attachments": true, "sync_settings": true, "mcp_replays": true, "search_index": true,
		"dyad_relationship_migration": true,
		"sqlite_sequence":             true,
	}
	for _, name := range names {
		if known[name] || strings.HasPrefix(name, "sqlite_") || strings.HasPrefix(name, "search_index_") {
			continue
		}
		quoted := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
		var count int64
		if err := s.tx.WithContext(ctx).Raw("SELECT count(*) FROM " + quoted).Scan(&count).Error; err != nil {
			return fmt.Errorf("count unknown Classic table %q: %w", name, err)
		}
		unknown := classicmigration.UnknownTable{Name: name, Count: count}
		if reason := strings.TrimSpace(exclusions[name]); reason != "" {
			unknown.Exclusion = reason
			unknown.Rows, err = readUnknownRows(ctx, s.tx, quoted)
			if err != nil {
				return fmt.Errorf("archive explicitly excluded table %q: %w", name, err)
			}
		}
		snapshot.UnknownRows = append(snapshot.UnknownRows, unknown)
	}
	return nil
}

func readUnknownRows(ctx context.Context, tx *gorm.DB, quoted string) ([]json.RawMessage, error) {
	rows, err := tx.WithContext(ctx).Raw("SELECT rowid AS _dyad_rowid, * FROM " + quoted + " ORDER BY rowid").Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	result := make([]json.RawMessage, 0)
	for rows.Next() {
		values := make([]any, len(columns))
		dest := make([]any, len(columns))
		for index := range values {
			dest[index] = &values[index]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		entry := make(map[string]any, len(columns))
		for index, column := range columns {
			entry[column] = values[index]
		}
		encoded, err := json.Marshal(entry)
		if err != nil {
			return nil, err
		}
		result = append(result, encoded)
	}
	return result, rows.Err()
}

func (s *Session) dbPath() string { return s.databasePath }

func flattenKeys(value map[string]any, prefix string) []string {
	var result []string
	keys := make([]string, 0, len(value))
	for key := range value {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		full := key
		if prefix != "" {
			full = prefix + "." + key
		}
		if child, ok := value[key].(map[string]any); ok {
			result = append(result, flattenKeys(child, full)...)
		} else {
			result = append(result, full)
		}
	}
	return result
}

func utcPointer(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copy := value.UTC()
	return &copy
}

func taskID(value *core.TaskID) *int64 {
	if value == nil {
		return nil
	}
	return ptr(int64(*value))
}

func releaseID(value *core.ReleaseID) *int64 {
	if value == nil {
		return nil
	}
	return ptr(int64(*value))
}

func decisionID(value *core.DecisionID) *int64 {
	if value == nil {
		return nil
	}
	return ptr(int64(*value))
}

func attachmentID(value *core.AttachmentID) *int64 {
	if value == nil {
		return nil
	}
	return ptr(int64(*value))
}

func ptr[T any](value T) *T { return &value }

func hasTask(tasks []classicmigration.Task, id int64) bool {
	for _, item := range tasks {
		if item.ID == id {
			return true
		}
	}
	return false
}

func hasDecision(decisions []classicmigration.Decision, id int64) bool {
	for _, item := range decisions {
		if item.ID == id {
			return true
		}
	}
	return false
}

func hasQuestion(questions []classicmigration.Question, id int64) bool {
	for _, item := range questions {
		if item.ID == id {
			return true
		}
	}
	return false
}

var _ classicmigration.Source = (*Session)(nil)
