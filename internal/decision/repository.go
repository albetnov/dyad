package decision

import (
	"context"
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// Repository persists architectural decisions.
type Repository interface {
	Create(ctx context.Context, decision Decision) (Decision, error)
	Get(ctx context.Context, id core.DecisionID) (Decision, error)
	GetByNumber(ctx context.Context, projectID core.ProjectID, number core.DecisionNumber) (Decision, error)
	List(ctx context.Context, projectID core.ProjectID, status *Status) ([]Decision, error)

	// UpdateStatus atomically applies a lifecycle transition from the expected
	// status and records the decision time.
	UpdateStatus(ctx context.Context, id core.DecisionID, from Status, to Status, at time.Time) (Decision, error)

	// Supersede atomically marks oldID as superseded by newID and links the
	// replacement back to oldID. Both decisions must be accepted.
	Supersede(ctx context.Context, oldID core.DecisionID, newID core.DecisionID, at time.Time) (Decision, error)
}
