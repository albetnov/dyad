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
	List(ctx context.Context, projectID core.ProjectID, status *Status) ([]Question, error)

	// Resolve atomically marks an open question resolved and links its ADR.
	Resolve(ctx context.Context, id core.QuestionID, decisionID core.DecisionID, at time.Time) (Question, error)
}
