package release

import (
	"context"
	"fmt"
	"strings"

	"github.com/albetnov/dyad/internal/core"
)

// BlockerLookup finds open critical questions that prevent a release cut.
type BlockerLookup interface {
	CriticalOpenForRelease(ctx context.Context, projectID core.ProjectID, releaseID core.ReleaseID) ([]Blocker, error)
}

// Service implements release use cases.
type Service struct {
	repo     Repository
	blockers BlockerLookup
	clock    core.Clock
	onChange core.ChangeHook
}

// NewService constructs a release service.
func NewService(repo Repository, blockers BlockerLookup, clock core.Clock) *Service {
	if clock == nil {
		clock = core.SystemClock{}
	}
	return &Service{repo: repo, blockers: blockers, clock: clock}
}

// SetChangeHook installs a callback invoked after successful ledger writes.
func (s *Service) SetChangeHook(hook core.ChangeHook) { s.onChange = hook }

// DeclareInput describes a planned milestone.
type DeclareInput struct {
	ProjectID    core.ProjectID
	Name         string
	VersionTag   string
	GitCommit    string
	GitTag       string
	GitRemoteURL string
}

// ListInput filters releases in a project.
type ListInput struct {
	ProjectID core.ProjectID
	Status    *Status
}

// CutInput describes a guarded release cut. Nil Git fields keep the value
// declared earlier.
type CutInput struct {
	ReleaseID    core.ReleaseID
	GitCommit    *string
	GitTag       *string
	GitRemoteURL *string

	// Force overrides open critical questions and records the override.
	Force bool
}

// BlockedError reports a release cut stopped by open critical questions.
type BlockedError struct {
	ReleaseID core.ReleaseID
	Blockers  []Blocker
}

// Error describes the blocking questions.
func (e *BlockedError) Error() string {
	ids := make([]string, 0, len(e.Blockers))
	for _, blocker := range e.Blockers {
		ids = append(ids, blocker.QuestionID.String())
	}
	return fmt.Sprintf(
		"%s: release %s has %d open critical question(s): %s",
		core.ErrConflict,
		e.ReleaseID,
		len(e.Blockers),
		strings.Join(ids, ", "),
	)
}

// Unwrap makes BlockedError a conflict.
func (e *BlockedError) Unwrap() error {
	return core.ErrConflict
}

// Declare records a planned release milestone.
func (s *Service) Declare(ctx context.Context, input DeclareInput) (Release, error) {
	if !input.ProjectID.Valid() {
		return Release{}, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		return Release{}, fmt.Errorf("%w: release name is required", core.ErrInvalidInput)
	}
	version := strings.TrimSpace(input.VersionTag)
	if version == "" {
		return Release{}, fmt.Errorf("%w: release version tag is required", core.ErrInvalidInput)
	}

	now := s.clock.Now()
	created, err := s.repo.Create(ctx, Release{
		ProjectID:    input.ProjectID,
		Name:         name,
		VersionTag:   version,
		GitCommit:    strings.TrimSpace(input.GitCommit),
		GitTag:       strings.TrimSpace(input.GitTag),
		GitRemoteURL: strings.TrimSpace(input.GitRemoteURL),
		Status:       StatusPlanned,
		CreatedAt:    now,
		UpdatedAt:    now,
	})
	if err != nil {
		return Release{}, fmt.Errorf("declare release: %w", err)
	}
	s.onChange.Notify(ctx, created.ProjectID)
	return created, nil
}

// Get returns a single release.
func (s *Service) Get(ctx context.Context, id core.ReleaseID) (Release, error) {
	if !id.Valid() {
		return Release{}, fmt.Errorf("%w: release id is required", core.ErrInvalidInput)
	}

	found, err := s.repo.Get(ctx, id)
	if err != nil {
		return Release{}, fmt.Errorf("get release: %w", err)
	}
	return found, nil
}

// GetByNumber resolves a project-local release number.
func (s *Service) GetByNumber(ctx context.Context, projectID core.ProjectID, number core.ReleaseNumber) (Release, error) {
	if !projectID.Valid() {
		return Release{}, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	if !number.Valid() {
		return Release{}, fmt.Errorf("%w: release number is required", core.ErrInvalidInput)
	}
	found, err := s.repo.GetByNumber(ctx, projectID, number)
	if err != nil {
		return Release{}, fmt.Errorf("get release %s: %w", number, err)
	}
	return found, nil
}

// List returns releases for a project, optionally filtered by status.
func (s *Service) List(ctx context.Context, input ListInput) ([]Release, error) {
	if !input.ProjectID.Valid() {
		return nil, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	if input.Status != nil && !input.Status.Valid() {
		return nil, fmt.Errorf("%w: invalid release status %q", core.ErrInvalidInput, *input.Status)
	}

	releases, err := s.repo.List(ctx, input.ProjectID, input.Status)
	if err != nil {
		return nil, fmt.Errorf("list releases: %w", err)
	}
	return releases, nil
}

// Blockers returns the open critical questions that would stop a cut.
func (s *Service) Blockers(ctx context.Context, id core.ReleaseID) ([]Blocker, error) {
	if !id.Valid() {
		return nil, fmt.Errorf("%w: release id is required", core.ErrInvalidInput)
	}

	found, err := s.repo.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get release: %w", err)
	}
	return s.blockersFor(ctx, found)
}

// Details returns every release in a project with its current blockers.
func (s *Service) Details(ctx context.Context, projectID core.ProjectID) ([]Detail, error) {
	releases, err := s.List(ctx, ListInput{ProjectID: projectID})
	if err != nil {
		return nil, err
	}

	details := make([]Detail, 0, len(releases))
	for _, item := range releases {
		blockers, err := s.blockersFor(ctx, item)
		if err != nil {
			return nil, err
		}
		details = append(details, Detail{Release: item, Blockers: blockers})
	}
	return details, nil
}

// Cut moves a planned release to cut and captures or refreshes Git metadata.
// Open critical questions tagged to the release or anchored to its tasks reject
// the cut unless input.Force is set.
func (s *Service) Cut(ctx context.Context, input CutInput) (Release, error) {
	if !input.ReleaseID.Valid() {
		return Release{}, fmt.Errorf("%w: release id is required", core.ErrInvalidInput)
	}

	if runner, ok := s.repo.(interface {
		WithinCut(context.Context, func(Repository, BlockerLookup) error) error
	}); ok {
		var result Release
		err := runner.WithinCut(ctx, func(repo Repository, blockers BlockerLookup) error {
			inner := *s
			inner.repo, inner.blockers, inner.onChange = repo, blockers, nil
			var err error
			result, err = inner.cut(ctx, input)
			return err
		})
		if err != nil {
			return Release{}, err
		}
		s.onChange.Notify(ctx, result.ProjectID)
		return result, nil
	}
	return s.cut(ctx, input)
}

func (s *Service) cut(ctx context.Context, input CutInput) (Release, error) {
	current, err := s.repo.Get(ctx, input.ReleaseID)
	if err != nil {
		return Release{}, fmt.Errorf("load release: %w", err)
	}
	if current.Status != StatusPlanned {
		return Release{}, fmt.Errorf(
			"%w: %s -> %s",
			core.ErrInvalidTransition,
			current.Status,
			StatusCut,
		)
	}

	blockers, err := s.blockersFor(ctx, current)
	if err != nil {
		return Release{}, err
	}
	if len(blockers) > 0 && !input.Force {
		return Release{}, &BlockedError{ReleaseID: current.ID, Blockers: blockers}
	}

	forced := len(blockers) > 0 && input.Force
	cut, err := s.repo.Cut(ctx, input.ReleaseID, current.Status, CutUpdate{
		GitCommit:    trimPointer(input.GitCommit),
		GitTag:       trimPointer(input.GitTag),
		GitRemoteURL: trimPointer(input.GitRemoteURL),
		Forced:       forced,
	}, s.clock.Now())
	if err != nil {
		return Release{}, fmt.Errorf("cut release: %w", err)
	}
	s.onChange.Notify(ctx, cut.ProjectID)
	return cut, nil
}

func (s *Service) blockersFor(ctx context.Context, found Release) ([]Blocker, error) {
	if s.blockers == nil {
		return nil, fmt.Errorf("release blocker lookup is not configured")
	}
	blockers, err := s.blockers.CriticalOpenForRelease(ctx, found.ProjectID, found.ID)
	if err != nil {
		return nil, fmt.Errorf("find release blockers: %w", err)
	}
	return blockers, nil
}

func trimPointer(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	return &trimmed
}
