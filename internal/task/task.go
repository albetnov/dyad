package task

import (
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// AcceptanceCriterion is a structured requirement for a task.
type AcceptanceCriterion struct {
	Text      string
	Satisfied bool
}

// Task is a unit of work in a Dyad project.
type Task struct {
	ID                 core.TaskID
	ProjectID          core.ProjectID
	ParentID           *core.TaskID
	Title              string
	Description        string
	PathScopes         []string
	AcceptanceCriteria []AcceptanceCriterion
	ReleaseID          *core.ReleaseID
	Status             Status

	// CompletionRatio tracks partial delivery between 0.1 and 0.9. It is nil
	// when the task carries no partial tracking.
	CompletionRatio *float64
	// PartialReasonDecisionID is the accepted ADR that documents why remaining
	// scope was deferred. It is required whenever CompletionRatio is set.
	PartialReasonDecisionID *core.DecisionID

	// Claim fields are self-reported audit metadata. They are display hints,
	// not an authorization boundary.
	ClaimedBy        *string
	ClaimedByHarness *string
	ClaimedByModel   *string
	ClaimedBySession *string
	ClaimedAt        *time.Time

	LastSummary string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
