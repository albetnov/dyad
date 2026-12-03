package task

import (
	"context"
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// AgentInfo is self-reported claim metadata. It is recorded for display and
// audit purposes only; it never authorizes or blocks an update.
type AgentInfo struct {
	Label     string
	Harness   string
	Model     string
	SessionID string
	// Takeover explicitly replaces another recorded claimant.
	Takeover bool `json:"Takeover,omitempty"`
}

// InfoUpdate describes editable task metadata. Nil fields are unchanged.
type InfoUpdate struct {
	Title              *string
	Description        *string
	PathScopes         *[]string
	AcceptanceCriteria *[]AcceptanceCriterion
	DecisionIDs        *[]core.DecisionID
	ParentID           *core.TaskID
	ClearParent        bool
	ReleaseID          *core.ReleaseID
	ClearRelease       bool
}

// StatusUpdate is the state applied by a status transition.
type StatusUpdate struct {
	Status  Status
	Summary string

	// CompletionRatio and PartialReasonDecisionID are the resulting partial
	// tracking values. Nil clears the field.
	CompletionRatio         *float64
	PartialReasonDecisionID *core.DecisionID
}

// Repository persists tasks.
type Repository interface {
	Create(ctx context.Context, task Task) (Task, error)
	Get(ctx context.Context, id core.TaskID) (Task, error)
	GetByNumber(ctx context.Context, projectID core.ProjectID, number core.TaskNumber) (Task, error)
	List(ctx context.Context, projectID core.ProjectID, status *Status) ([]Task, error)

	// Claim records self-reported ownership metadata. It may move an
	// unassigned task to in_progress. It rejects another claimant unless takeover is explicit.
	Claim(ctx context.Context, id core.TaskID, agent AgentInfo, at time.Time) (Task, error)

	// Unclaim clears self-reported ownership metadata and returns a
	// non-terminal task to unassigned. It must reject finished tasks.
	Unclaim(ctx context.Context, id core.TaskID, at time.Time) (Task, error)

	// UpdateStatus atomically applies a transition from the expected status.
	// It returns a conflict if the task's status changed since it was read.
	UpdateStatus(ctx context.Context, id core.TaskID, from Status, update StatusUpdate, at time.Time) (Task, error)

	// Reopen atomically returns a completed task to unassigned and records the
	// supplied reason as its current status summary.
	Reopen(ctx context.Context, id core.TaskID, reason string, criteria []AcceptanceCriterion, at time.Time) (Task, error)

	// UpdateInfo applies metadata changes without touching status, claim
	// metadata, or the last status summary.
	UpdateInfo(ctx context.Context, id core.TaskID, update InfoUpdate, at time.Time) (Task, error)

	// Delete removes a task by ID.
	Delete(ctx context.Context, id core.TaskID) error

	// HasChildren reports whether any task references id as its parent.
	HasChildren(ctx context.Context, id core.TaskID) (bool, error)
}
