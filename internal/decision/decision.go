package decision

import (
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// Decision is an immutable architectural decision record.
type Decision struct {
	ID                core.DecisionID
	ProjectID         core.ProjectID
	Title             string
	Context           string
	OptionsConsidered []string
	Decision          string
	Consequences      string
	PathScopes        []string
	Status            Status

	SupersedesID   *core.DecisionID
	SupersededByID *core.DecisionID
	DecidedAt      *time.Time
	SupersededAt   *time.Time

	CreatedAt time.Time
	UpdatedAt time.Time
}
