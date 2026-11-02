package release

import (
	"context"
	"time"

	"github.com/albetnov/dyad/internal/core"
)

// CutUpdate applies a planned-to-cut transition. Nil Git fields keep the value
// declared earlier.
type CutUpdate struct {
	GitCommit    *string
	GitTag       *string
	GitRemoteURL *string
	Forced       bool
}

// Repository persists release milestones.
type Repository interface {
	Create(ctx context.Context, release Release) (Release, error)
	Get(ctx context.Context, id core.ReleaseID) (Release, error)
	GetByNumber(ctx context.Context, projectID core.ProjectID, number core.ReleaseNumber) (Release, error)
	List(ctx context.Context, projectID core.ProjectID, status *Status) ([]Release, error)

	// Cut atomically applies a planned-to-cut transition from the expected
	// status. It returns a conflict if the release status changed.
	Cut(ctx context.Context, id core.ReleaseID, from Status, update CutUpdate, at time.Time) (Release, error)
}
