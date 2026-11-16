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
	Number             core.TaskNumber
	ParentID           *core.TaskID
	Title              string
	Description        string
	PathScopes         []string
	AcceptanceCriteria []AcceptanceCriterion
	DecisionIDs        []core.DecisionID
	DecisionNumbers    []core.DecisionNumber
	ReleaseID          *core.ReleaseID
	// ParentNumber, ReleaseNumber, and PartialReasonDecisionNumber are display
	// values resolved by the repository so adapters never format an internal
	// key. They are nil when the corresponding reference is absent.
	ParentNumber                *core.TaskNumber
	ReleaseNumber               *core.ReleaseNumber
	PartialReasonDecisionNumber *core.DecisionNumber

	Status Status

	// CompletionRatio tracks partial delivery between 0.1 and 0.9. It is nil
	// when the task carries no partial tracking.
	CompletionRatio *float64
	// PartialReasonDecisionID is the accepted ADR that documents why remaining
	// scope was deferred. It is optional when CompletionRatio is set.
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
