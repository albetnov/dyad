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

// Claim atomically claims an unassigned, unclaimed task.
func (r *TaskRepository) Claim(ctx context.Context, id core.TaskID, agentID string, at time.Time) (task.Task, error) {
	result := r.db.WithContext(ctx).
		Model(&taskRow{}).
		Where("id = ? AND status = ?", int64(id), string(task.StatusUnassigned)).
		Where("claimed_by IS NULL").
		UpdateColumns(map[string]any{
			"status":     string(task.StatusInProgress),
			"claimed_by": agentID,
			"updated_at": at,
		})
	if result.Error != nil {
		return task.Task{}, translateError(result.Error)
	}
	if result.RowsAffected == 0 {
		if _, err := r.Get(ctx, id); err != nil {
			return task.Task{}, err
		}
		return task.Task{}, fmt.Errorf("%w: task %s is not unassigned", core.ErrConflict, id)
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

func taskRowFromTask(t task.Task) taskRow {
	row := taskRow{
		ID:          int64(t.ID),
		ProjectID:   int64(t.ProjectID),
		Title:       t.Title,
		Description: t.Description,
		Status:      string(t.Status),
		LastSummary: t.LastSummary,
		CreatedAt:   t.CreatedAt,
		UpdatedAt:   t.UpdatedAt,
	}
	if t.ParentID != nil {
		id := int64(*t.ParentID)
		row.ParentID = &id
	}
	if t.ClaimedBy != nil {
		claimedBy := *t.ClaimedBy
		row.ClaimedBy = &claimedBy
	}
	return row
}

func taskFromRow(row taskRow) task.Task {
	t := task.Task{
		ID:          core.TaskID(row.ID),
		ProjectID:   core.ProjectID(row.ProjectID),
		Title:       row.Title,
		Description: row.Description,
		Status:      task.Status(row.Status),
		LastSummary: row.LastSummary,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
	if row.ParentID != nil {
		id := core.TaskID(*row.ParentID)
		t.ParentID = &id
	}
	if row.ClaimedBy != nil {
		claimedBy := *row.ClaimedBy
		t.ClaimedBy = &claimedBy
	}
	return t
}
