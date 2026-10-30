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

// Create inserts a task and returns its persisted representation.
func (r *TaskRepository) Create(ctx context.Context, t task.Task) (task.Task, error) {
	row := taskRowFromTask(t)
	if err := gorm.G[taskRow](r.db).Create(ctx, &row); err != nil {
		return task.Task{}, translateError(err)
	}
	return taskFromRow(row), nil
}

// Get returns a task by ID.
func (r *TaskRepository) Get(ctx context.Context, id core.TaskID) (task.Task, error) {
	row, err := gorm.G[taskRow](r.db).
		Where("id = ?", int64(id)).
		First(ctx)
	if err != nil {
		return task.Task{}, translateError(err)
	}
	return taskFromRow(row), nil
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
	return tasks, nil
}

// Claim records self-reported ownership metadata. It moves an unassigned task
// to in_progress, leaves other active statuses unchanged, and allows duplicate
// claims: the latest claim wins as display metadata.
func (r *TaskRepository) Claim(ctx context.Context, id core.TaskID, agent task.AgentInfo, at time.Time) (task.Task, error) {
	result := r.db.WithContext(ctx).
		Model(&taskRow{}).
		Where("id = ? AND status NOT IN (?, ?)", int64(id), string(task.StatusDone), string(task.StatusCancelled)).
		UpdateColumns(map[string]any{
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
		if _, err := r.Get(ctx, id); err != nil {
			return task.Task{}, err
		}
		return task.Task{}, fmt.Errorf("%w: task %s is finished", core.ErrConflict, id)
	}
	return r.Get(ctx, id)
}

// UpdateStatus atomically applies an expected-status transition.
func (r *TaskRepository) UpdateStatus(ctx context.Context, id core.TaskID, from task.Status, to task.Status, summary string, at time.Time) (task.Task, error) {
	result := r.db.WithContext(ctx).
		Model(&taskRow{}).
		Where("id = ? AND status = ?", int64(id), string(from)).
		UpdateColumns(map[string]any{
			"status":       string(to),
			"last_summary": summary,
			"updated_at":   at,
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

// UpdateInfo applies metadata changes without touching status, claim metadata,
// or the last status summary.
func (r *TaskRepository) UpdateInfo(ctx context.Context, id core.TaskID, update task.InfoUpdate, at time.Time) (task.Task, error) {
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

	result := r.db.WithContext(ctx).
		Model(&taskRow{}).
		Where("id = ?", int64(id)).
		UpdateColumns(columns)
	if result.Error != nil {
		return task.Task{}, translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		if _, err := r.Get(ctx, id); err != nil {
			return task.Task{}, err
		}
		return task.Task{}, fmt.Errorf("%w: task %s was not updated", core.ErrConflict, id)
	}
	return r.Get(ctx, id)
}

// Delete removes a task by ID.
func (r *TaskRepository) Delete(ctx context.Context, id core.TaskID) error {
	rows, err := gorm.G[taskRow](r.db).
		Where("id = ?", int64(id)).
		Delete(ctx)
	if err != nil {
		return translateError(err)
	}
	if rows == 0 {
		return core.ErrNotFound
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
