package task

import (
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// Task is a unit of work in a Dyad project.
type Task struct {
	ID          core.TaskID
	ProjectID   core.ProjectID
	ParentID    *core.TaskID
	Title       string
	Description string
	Status      Status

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
