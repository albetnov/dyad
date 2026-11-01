package question

import (
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// Question is a contextual open question anchored to a task or path scopes.
type Question struct {
	ID         core.QuestionID
	ProjectID  core.ProjectID
	TaskID     *core.TaskID
	ReleaseID  *core.ReleaseID
	PathScopes []string
	Question   string
	Context    string
	Priority   Priority
	Status     Status

	ResolutionDecisionID *core.DecisionID
	ResolvedAt           *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}
