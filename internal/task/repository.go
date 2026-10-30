package task

import (
	"context"
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// Repository persists tasks.
type Repository interface {
	Create(ctx context.Context, task Task) (Task, error)
	Get(ctx context.Context, id core.TaskID) (Task, error)
	List(ctx context.Context, projectID core.ProjectID, status *Status) ([]Task, error)

	// Claim atomically moves an unassigned task to in_progress. It returns a
	// conflict if another caller won the race.
	Claim(ctx context.Context, id core.TaskID, agentID string, at time.Time) (Task, error)

	// UpdateStatus atomically applies a transition from the expected status.
	// It returns a conflict if the task's status changed since it was read.
	UpdateStatus(ctx context.Context, id core.TaskID, from Status, to Status, summary string, at time.Time) (Task, error)
}
