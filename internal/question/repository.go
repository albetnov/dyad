package question

import (
	"context"
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// Repository persists open questions.
type Repository interface {
	Create(ctx context.Context, question Question) (Question, error)
	Get(ctx context.Context, id core.QuestionID) (Question, error)
	GetByNumber(ctx context.Context, projectID core.ProjectID, number core.QuestionNumber) (Question, error)
	List(ctx context.Context, projectID core.ProjectID, status *Status) ([]Question, error)

	// Resolve atomically marks an open question resolved and links its ADR.
	Resolve(ctx context.Context, id core.QuestionID, decisionID core.DecisionID, at time.Time) (Question, error)

	// CriticalOpenForRelease returns open critical questions tagged to the
	// release or anchored to tasks assigned to it.
	CriticalOpenForRelease(ctx context.Context, projectID core.ProjectID, releaseID core.ReleaseID) ([]Question, error)
}
