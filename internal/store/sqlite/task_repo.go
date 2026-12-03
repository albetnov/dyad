package sqlite

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/task"
)

// TaskRepository is the GORM-backed task repository.
type TaskRepository struct {
	db *gorm.DB
}

// NewTaskRepository constructs a task repository.
func NewTaskRepository(db *gorm.DB) *TaskRepository {
	return &TaskRepository{db: db}
}

var _ task.Repository = (*TaskRepository)(nil)

// Create inserts a task and its structured context atomically.
func (r *TaskRepository) Create(ctx context.Context, t task.Task) (task.Task, error) {
	var createdID core.TaskID
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		row := taskRowFromTask(t)
		number, err := nextProjectNumber(ctx, tx, "tasks", int64(t.ProjectID))
		if err != nil {
			return err
		}
		row.Number = number
		if err := gorm.G[taskRow](tx).Create(ctx, &row); err != nil {
			return err
		}
		if err := replaceTaskContext(ctx, tx, row.ID, t.PathScopes, t.AcceptanceCriteria); err != nil {
			return err
		}
		createdID = core.TaskID(row.ID)
		return nil
	})
	if err != nil {
		return task.Task{}, translateError(err)
	}
	return r.Get(ctx, createdID)
}

// Get returns a task by ID, including its structured context.
func (r *TaskRepository) Get(ctx context.Context, id core.TaskID) (task.Task, error) {
	row, err := gorm.G[taskRow](r.db).
		Where("id = ?", int64(id)).
		First(ctx)
	if err != nil {
		return task.Task{}, translateError(err)
	}

	tasks := []task.Task{taskFromRow(row)}
	if err := attachTaskContext(ctx, r.db, tasks); err != nil {
		return task.Task{}, translateError(err)
	}
	if err := attachTaskNumbers(ctx, r.db, tasks); err != nil {
		return task.Task{}, err
	}
	return tasks[0], nil
}

// GetByNumber returns a project's task by its project-local number.
func (r *TaskRepository) GetByNumber(ctx context.Context, projectID core.ProjectID, number core.TaskNumber) (task.Task, error) {
	row, err := gorm.G[taskRow](r.db).
		Where("project_id = ? AND number = ?", int64(projectID), int64(number)).
		First(ctx)
	if err != nil {
		return task.Task{}, translateError(err)
	}

	tasks := []task.Task{taskFromRow(row)}
	if err := attachTaskContext(ctx, r.db, tasks); err != nil {
		return task.Task{}, translateError(err)
	}
	if err := attachTaskNumbers(ctx, r.db, tasks); err != nil {
		return task.Task{}, err
	}
	return tasks[0], nil
}

// List returns tasks for a project, optionally filtered by status.
func (r *TaskRepository) List(ctx context.Context, projectID core.ProjectID, status *task.Status) ([]task.Task, error) {
	query := gorm.G[taskRow](r.db).
		Where("project_id = ?", int64(projectID))
	if status != nil {
		query = query.Where("status = ?", string(*status))
	}

	rows, err := query.Order("id ASC").Find(ctx)
	if err != nil {
		return nil, translateError(err)
	}

	tasks := make([]task.Task, 0, len(rows))
	for _, row := range rows {
		tasks = append(tasks, taskFromRow(row))
	}
	if err := attachTaskContext(ctx, r.db, tasks); err != nil {
		return nil, translateError(err)
	}
	if err := attachTaskNumbers(ctx, r.db, tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}

// Claim records self-reported ownership metadata. It moves an unassigned task
// to in_progress and rejects a different claimant unless takeover is explicit.
func (r *TaskRepository) Claim(ctx context.Context, id core.TaskID, agent task.AgentInfo, at time.Time) (task.Task, error) {
	query := r.db.WithContext(ctx).Model(&taskRow{}).
		Where("id = ? AND status NOT IN (?, ?)", int64(id), string(task.StatusDone), string(task.StatusCancelled))
	if !agent.Takeover {
		query = query.Where(`(claimed_by IS NULL AND claimed_by_harness IS NULL AND claimed_by_model IS NULL AND claimed_by_session IS NULL AND claimed_at IS NULL) OR (claimed_by_session IS NOT NULL AND claimed_by_session = ? AND ? <> '' AND COALESCE(claimed_by, '') = ?) OR (claimed_by_session IS NULL AND ? = '' AND claimed_by = ? AND ? <> '')`, agent.SessionID, agent.SessionID, agent.Label, agent.SessionID, agent.Label, agent.Label)
	}
	result := query.UpdateColumns(map[string]any{
		"status": gorm.Expr(
			"CASE WHEN status = ? THEN ? ELSE status END",
			string(task.StatusUnassigned),
			string(task.StatusInProgress),
		),
		"claimed_by":         nullableString(agent.Label),
		"claimed_by_harness": nullableString(agent.Harness),
		"claimed_by_model":   nullableString(agent.Model),
		"claimed_by_session": nullableString(agent.SessionID),
		"claimed_at":         at,
		"updated_at":         at,
	})
	if result.Error != nil {
		return task.Task{}, translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		current, err := r.Get(ctx, id)
		if err != nil {
			return task.Task{}, err
		}
		if task.IsTerminal(current.Status) {
			return task.Task{}, fmt.Errorf("%w: task %s is finished", core.ErrConflict, id)
		}
		return task.Task{}, fmt.Errorf("%w: task %s already has a claimant; explicit takeover required", core.ErrConflict, id)
	}
	return r.Get(ctx, id)
}

// Unclaim clears self-reported ownership metadata and returns a non-terminal
// task to unassigned.
func (r *TaskRepository) Unclaim(ctx context.Context, id core.TaskID, at time.Time) (task.Task, error) {
	result := r.db.WithContext(ctx).
		Model(&taskRow{}).
		Where("id = ? AND status NOT IN (?, ?)", int64(id), string(task.StatusDone), string(task.StatusCancelled)).
		UpdateColumns(map[string]any{
			"status":             string(task.StatusUnassigned),
			"claimed_by":         nil,
			"claimed_by_harness": nil,
			"claimed_by_model":   nil,
			"claimed_by_session": nil,
			"claimed_at":         nil,
			"updated_at":         at,
		})
	if result.Error != nil {
		return task.Task{}, translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		if _, err := r.Get(ctx, id); err != nil {
			return task.Task{}, err
		}
		return task.Task{}, fmt.Errorf("%w: task %s is finished", core.ErrConflict, id)
	}
	return r.Get(ctx, id)
}

// UpdateStatus atomically applies an expected-status transition.
func (r *TaskRepository) UpdateStatus(ctx context.Context, id core.TaskID, from task.Status, update task.StatusUpdate, at time.Time) (task.Task, error) {
	result := r.db.WithContext(ctx).
		Model(&taskRow{}).
		Where("id = ? AND status = ?", int64(id), string(from)).
		UpdateColumns(map[string]any{
			"status":                     string(update.Status),
			"last_summary":               update.Summary,
			"completion_ratio":           nullableFloat(update.CompletionRatio),
			"partial_reason_decision_id": nullableDecisionID(update.PartialReasonDecisionID),
			"updated_at":                 at,
		})
	if result.Error != nil {
		return task.Task{}, translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		if _, err := r.Get(ctx, id); err != nil {
			return task.Task{}, err
		}
		return task.Task{}, fmt.Errorf("%w: task %s status changed", core.ErrConflict, id)
	}
	return r.Get(ctx, id)
}

// Reopen returns a completed task to unassigned, clearing stale claims and
// partial-delivery metadata in one guarded write.
func (r *TaskRepository) Reopen(ctx context.Context, id core.TaskID, reason string, criteria []task.AcceptanceCriterion, at time.Time) (task.Task, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&taskRow{}).
			Where("id = ? AND status = ?", int64(id), string(task.StatusDone)).
			UpdateColumns(map[string]any{
				"status":                     string(task.StatusUnassigned),
				"claimed_by":                 nil,
				"claimed_by_harness":         nil,
				"claimed_by_model":           nil,
				"claimed_by_session":         nil,
				"claimed_at":                 nil,
				"last_summary":               reason,
				"completion_ratio":           nil,
				"partial_reason_decision_id": nil,
				"updated_at":                 at,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			if _, err := gorm.G[taskRow](tx).Where("id = ?", int64(id)).First(ctx); err != nil {
				return translateError(err)
			}
			return fmt.Errorf("%w: task %s is no longer done", core.ErrConflict, id)
		}
		return replaceTaskAcceptanceCriteria(ctx, tx, int64(id), criteria)
	})
	if err != nil {
		return task.Task{}, translateError(err)
	}
	return r.Get(ctx, id)
}

// UpdateInfo applies metadata changes without touching status, claim metadata,
// or the last status summary.
func (r *TaskRepository) UpdateInfo(ctx context.Context, id core.TaskID, update task.InfoUpdate, at time.Time) (task.Task, error) {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		columns := map[string]any{"updated_at": at}
		if update.Title != nil {
			columns["title"] = *update.Title
		}
		if update.Description != nil {
			columns["description"] = *update.Description
		}
		switch {
		case update.ClearParent:
			columns["parent_id"] = nil
		case update.ParentID != nil:
			columns["parent_id"] = int64(*update.ParentID)
		}
		switch {
		case update.ClearRelease:
			columns["release_id"] = nil
		case update.ReleaseID != nil:
			columns["release_id"] = int64(*update.ReleaseID)
		}

		result := tx.Model(&taskRow{}).
			Where("id = ?", int64(id)).
			UpdateColumns(columns)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			var count int64
			if err := tx.Model(&taskRow{}).Where("id = ?", int64(id)).Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				return core.ErrNotFound
			}
			return fmt.Errorf("%w: task %s was not updated", core.ErrConflict, id)
		}

		if update.PathScopes != nil {
			if err := replaceTaskPathScopes(ctx, tx, int64(id), *update.PathScopes); err != nil {
				return err
			}
		}
		if update.AcceptanceCriteria != nil {
			if err := replaceTaskAcceptanceCriteria(ctx, tx, int64(id), *update.AcceptanceCriteria); err != nil {
				return err
			}
		}
		if update.DecisionIDs != nil {
			var row taskRow
			if err := tx.Select("project_id").First(&row, int64(id)).Error; err != nil {
				return err
			}
			if err := replaceTaskDecisionRefs(ctx, tx, row.ProjectID, int64(id), *update.DecisionIDs); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return task.Task{}, translateError(err)
	}
	return r.Get(ctx, id)
}

// Delete removes a task and its structured context by ID.
func (r *TaskRepository) Delete(ctx context.Context, id core.TaskID) error {
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("DELETE FROM task_decision_refs WHERE task_id = ?", int64(id)).Error; err != nil {
			return err
		}
		if _, err := gorm.G[taskPathScopeRow](tx).
			Where("task_id = ?", int64(id)).
			Delete(ctx); err != nil {
			return err
		}
		if _, err := gorm.G[taskAcceptanceCriterionRow](tx).
			Where("task_id = ?", int64(id)).
			Delete(ctx); err != nil {
			return err
		}

		rows, err := gorm.G[taskRow](tx).
			Where("id = ?", int64(id)).
			Delete(ctx)
		if err != nil {
			return err
		}
		if rows == 0 {
			return core.ErrNotFound
		}
		return nil
	})
	if err != nil {
		return translateError(err)
	}
	return nil
}

// HasChildren reports whether any task references id as its parent.
func (r *TaskRepository) HasChildren(ctx context.Context, id core.TaskID) (bool, error) {
	count, err := gorm.G[taskRow](r.db).
		Where("parent_id = ?", int64(id)).
		Count(ctx, "id")
	if err != nil {
		return false, translateError(err)
	}
	return count > 0, nil
}

func taskRowFromTask(t task.Task) taskRow {
	row := taskRow{
		ID:               int64(t.ID),
		ProjectID:        int64(t.ProjectID),
		Number:           int64(t.Number),
		Title:            t.Title,
		Description:      t.Description,
		Status:           string(t.Status),
		ClaimedBy:        cloneString(t.ClaimedBy),
		ClaimedByHarness: cloneString(t.ClaimedByHarness),
		ClaimedByModel:   cloneString(t.ClaimedByModel),
		ClaimedBySession: cloneString(t.ClaimedBySession),
		ClaimedAt:        cloneTime(t.ClaimedAt),
		LastSummary:      t.LastSummary,
		CreatedAt:        t.CreatedAt,
		UpdatedAt:        t.UpdatedAt,

		CompletionRatio:         cloneFloat(t.CompletionRatio),
		PartialReasonDecisionID: cloneDecisionIDValue(t.PartialReasonDecisionID),
		ReleaseID:               cloneReleaseIDValue(t.ReleaseID),
	}
	if t.ParentID != nil {
		id := int64(*t.ParentID)
		row.ParentID = &id
	}
	return row
}

func taskFromRow(row taskRow) task.Task {
	t := task.Task{
		ID:               core.TaskID(row.ID),
		ProjectID:        core.ProjectID(row.ProjectID),
		Number:           core.TaskNumber(row.Number),
		Title:            row.Title,
		Description:      row.Description,
		Status:           task.Status(row.Status),
		ClaimedBy:        cloneString(row.ClaimedBy),
		ClaimedByHarness: cloneString(row.ClaimedByHarness),
		ClaimedByModel:   cloneString(row.ClaimedByModel),
		ClaimedBySession: cloneString(row.ClaimedBySession),
		ClaimedAt:        cloneTime(row.ClaimedAt),
		LastSummary:      row.LastSummary,
		CreatedAt:        row.CreatedAt,
		UpdatedAt:        row.UpdatedAt,

		CompletionRatio:         cloneFloat(row.CompletionRatio),
		PartialReasonDecisionID: decisionIDValue(row.PartialReasonDecisionID),
		ReleaseID:               releaseIDValue(row.ReleaseID),
	}
	if row.ParentID != nil {
		id := core.TaskID(*row.ParentID)
		t.ParentID = &id
	}
	return t
}

func cloneString(value *string) *string {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func cloneFloat(value *float64) *float64 {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneDecisionIDValue(value *core.DecisionID) *int64 {
	if value == nil {
		return nil
	}
	cloned := int64(*value)
	return &cloned
}

func decisionIDValue(value *int64) *core.DecisionID {
	if value == nil {
		return nil
	}
	cloned := core.DecisionID(*value)
	return &cloned
}

func cloneReleaseIDValue(value *core.ReleaseID) *int64 {
	if value == nil {
		return nil
	}
	cloned := int64(*value)
	return &cloned
}

func releaseIDValue(value *int64) *core.ReleaseID {
	if value == nil {
		return nil
	}
	cloned := core.ReleaseID(*value)
	return &cloned
}

func nullableFloat(value *float64) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableDecisionID(value *core.DecisionID) any {
	if value == nil {
		return nil
	}
	return int64(*value)
}
