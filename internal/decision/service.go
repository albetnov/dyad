package decision

import (
	"context"
	"fmt"
	"strings"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/pathscope"
)

// Service implements decision use cases.
type Service struct {
	repo     Repository
	clock    core.Clock
	onChange core.ChangeHook
}

// NewService constructs a decision service.
func NewService(repo Repository, clock core.Clock) *Service {
	if clock == nil {
		clock = core.SystemClock{}
	}
	return &Service{repo: repo, clock: clock}
}

// SetChangeHook installs a callback invoked after successful ledger writes.
func (s *Service) SetChangeHook(hook core.ChangeHook) { s.onChange = hook }

// CreateInput describes a new proposed decision.
type CreateInput struct {
	ProjectID         core.ProjectID
	Title             string
	Context           string
	OptionsConsidered []string
	Decision          string
	Consequences      string
	PathScopes        []string
}

// ListInput filters decisions in a project.
type ListInput struct {
	ProjectID core.ProjectID
	Status    *Status
}

// Create records a proposed decision. Decision content is immutable after
// creation; lifecycle changes only affect status and supersession links.
func (s *Service) Create(ctx context.Context, input CreateInput) (Decision, error) {
	if !input.ProjectID.Valid() {
		return Decision{}, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}

	title := strings.TrimSpace(input.Title)
	if title == "" {
		return Decision{}, fmt.Errorf("%w: title is required", core.ErrInvalidInput)
	}
	chosen := strings.TrimSpace(input.Decision)
	if chosen == "" {
		return Decision{}, fmt.Errorf("%w: decision is required", core.ErrInvalidInput)
	}

	options, err := normalizeOptions(input.OptionsConsidered)
	if err != nil {
		return Decision{}, err
	}
	scopes, err := pathscope.Normalize(input.PathScopes)
	if err != nil {
		return Decision{}, err
	}

	now := s.clock.Now()
	created, err := s.repo.Create(ctx, Decision{
		ProjectID:         input.ProjectID,
		Title:             title,
		Context:           strings.TrimSpace(input.Context),
		OptionsConsidered: options,
		Decision:          chosen,
		Consequences:      strings.TrimSpace(input.Consequences),
		PathScopes:        scopes,
		Status:            StatusProposed,
		CreatedAt:         now,
		UpdatedAt:         now,
	})
	if err != nil {
		return Decision{}, fmt.Errorf("create decision: %w", err)
	}
	s.onChange.Notify(ctx, created.ProjectID)
	return created, nil
}

// CreateAccepted creates a decision and immediately accepts it.
func (s *Service) CreateAccepted(ctx context.Context, input CreateInput) (Decision, error) {
	created, err := s.Create(ctx, input)
	if err != nil {
		return Decision{}, err
	}
	accepted, err := s.Accept(ctx, created.ID)
	if err != nil {
		return Decision{}, fmt.Errorf("accept created decision: %w", err)
	}
	return accepted, nil
}

// Get returns a single decision.
func (s *Service) Get(ctx context.Context, id core.DecisionID) (Decision, error) {
	if !id.Valid() {
		return Decision{}, fmt.Errorf("%w: decision id is required", core.ErrInvalidInput)
	}
	found, err := s.repo.Get(ctx, id)
	if err != nil {
		return Decision{}, fmt.Errorf("get decision: %w", err)
	}
	return found, nil
}

// GetByNumber resolves a project-local decision number.
func (s *Service) GetByNumber(ctx context.Context, projectID core.ProjectID, number core.DecisionNumber) (Decision, error) {
	if !projectID.Valid() {
		return Decision{}, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	if !number.Valid() {
		return Decision{}, fmt.Errorf("%w: decision number is required", core.ErrInvalidInput)
	}
	found, err := s.repo.GetByNumber(ctx, projectID, number)
	if err != nil {
		return Decision{}, fmt.Errorf("get decision %s: %w", number, err)
	}
	return found, nil
}

// List returns decisions for a project, optionally filtered by status.
func (s *Service) List(ctx context.Context, input ListInput) ([]Decision, error) {
	if !input.ProjectID.Valid() {
		return nil, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	if input.Status != nil && !input.Status.Valid() {
		return nil, fmt.Errorf("%w: invalid decision status %q", core.ErrInvalidInput, *input.Status)
	}

	decisions, err := s.repo.List(ctx, input.ProjectID, input.Status)
	if err != nil {
		return nil, fmt.Errorf("list decisions: %w", err)
	}
	return decisions, nil
}

// Accept moves a proposed decision to accepted.
func (s *Service) Accept(ctx context.Context, id core.DecisionID) (Decision, error) {
	return s.transition(ctx, id, StatusAccepted)
}

// Reject moves a proposed decision to rejected.
func (s *Service) Reject(ctx context.Context, id core.DecisionID) (Decision, error) {
	return s.transition(ctx, id, StatusRejected)
}

// Supersede marks oldID as superseded by newID. Both records must be accepted.
func (s *Service) Supersede(ctx context.Context, oldID, newID core.DecisionID) (Decision, error) {
	if !oldID.Valid() {
		return Decision{}, fmt.Errorf("%w: decision id is required", core.ErrInvalidInput)
	}
	if !newID.Valid() {
		return Decision{}, fmt.Errorf("%w: replacement decision id is required", core.ErrInvalidInput)
	}
	if oldID == newID {
		return Decision{}, fmt.Errorf("%w: a decision cannot supersede itself", core.ErrInvalidInput)
	}

	oldDecision, err := s.repo.Get(ctx, oldID)
	if err != nil {
		return Decision{}, fmt.Errorf("load superseded decision: %w", err)
	}
	if oldDecision.Status != StatusAccepted {
		return Decision{}, fmt.Errorf("%w: %s -> %s", core.ErrInvalidTransition, oldDecision.Status, StatusSuperseded)
	}
	if oldDecision.SupersededByID != nil {
		return Decision{}, fmt.Errorf("%w: decision %s is already superseded", core.ErrConflict, oldID)
	}

	replacement, err := s.repo.Get(ctx, newID)
	if err != nil {
		return Decision{}, fmt.Errorf("load replacement decision: %w", err)
	}
	if replacement.Status != StatusAccepted {
		return Decision{}, fmt.Errorf("%w: replacement decision is %s, want accepted", core.ErrInvalidTransition, replacement.Status)
	}
	if replacement.SupersedesID != nil {
		return Decision{}, fmt.Errorf("%w: decision %s already supersedes another decision", core.ErrConflict, newID)
	}

	updated, err := s.repo.Supersede(ctx, oldID, newID, s.clock.Now())
	if err != nil {
		return Decision{}, fmt.Errorf("supersede decision: %w", err)
	}
	s.onChange.Notify(ctx, updated.ProjectID)
	return updated, nil
}

// Matching returns accepted decisions relevant to the supplied task path
// scopes. Decisions without path scopes apply project-wide.
func (s *Service) Matching(ctx context.Context, projectID core.ProjectID, taskPathScopes []string) ([]Decision, error) {
	if !projectID.Valid() {
		return nil, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}

	accepted := StatusAccepted
	decisions, err := s.repo.List(ctx, projectID, &accepted)
	if err != nil {
		return nil, fmt.Errorf("list accepted decisions: %w", err)
	}

	matches := make([]Decision, 0)
	for _, candidate := range decisions {
		if len(candidate.PathScopes) == 0 || pathscope.Overlaps(candidate.PathScopes, taskPathScopes) {
			matches = append(matches, candidate)
		}
	}
	return matches, nil
}

func (s *Service) transition(ctx context.Context, id core.DecisionID, to Status) (Decision, error) {
	if !id.Valid() {
		return Decision{}, fmt.Errorf("%w: decision id is required", core.ErrInvalidInput)
	}

	current, err := s.repo.Get(ctx, id)
	if err != nil {
		return Decision{}, fmt.Errorf("load decision: %w", err)
	}
	if !CanTransition(current.Status, to) {
		return Decision{}, fmt.Errorf("%w: %s -> %s", core.ErrInvalidTransition, current.Status, to)
	}

	updated, err := s.repo.UpdateStatus(ctx, id, current.Status, to, s.clock.Now())
	if err != nil {
		return Decision{}, fmt.Errorf("update decision status: %w", err)
	}
	s.onChange.Notify(ctx, updated.ProjectID)
	return updated, nil
}

func normalizeOptions(values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}

	normalized := make([]string, 0, len(values))
	for _, value := range values {
		option := strings.TrimSpace(value)
		if option == "" {
			return nil, fmt.Errorf("%w: considered option text is required", core.ErrInvalidInput)
		}
		normalized = append(normalized, option)
	}
	return normalized, nil
}
