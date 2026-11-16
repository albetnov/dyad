package question

import (
	"context"
	"fmt"
	"strings"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/pathscope"
	"github.com/albetnov/dyad/internal/release"
	"github.com/albetnov/dyad/internal/task"
)

// TaskLookup resolves task anchors for questions.
type TaskLookup interface {
	Get(ctx context.Context, id core.TaskID) (task.Task, error)
}

// ReleaseLookup resolves release anchors for questions.
type ReleaseLookup interface {
	Get(ctx context.Context, id core.ReleaseID) (release.Release, error)
}

// DecisionPromoter creates accepted ADRs for resolved questions.
type DecisionPromoter interface {
	CreateAccepted(ctx context.Context, input decision.CreateInput) (decision.Decision, error)
}

// Service implements question use cases.
type Service struct {
	repo      Repository
	tasks     TaskLookup
	releases  ReleaseLookup
	decisions DecisionPromoter
	clock     core.Clock
	onChange  core.ChangeHook
}

// NewService constructs a question service.
func NewService(repo Repository, tasks TaskLookup, releases ReleaseLookup, decisions DecisionPromoter, clock core.Clock) *Service {
	if clock == nil {
		clock = core.SystemClock{}
	}
	return &Service{repo: repo, tasks: tasks, releases: releases, decisions: decisions, clock: clock}
}

// SetChangeHook installs a callback invoked after successful ledger writes.
func (s *Service) SetChangeHook(hook core.ChangeHook) { s.onChange = hook }

// CreateInput describes a new open question.
type CreateInput struct {
	ProjectID  core.ProjectID
	TaskID     *core.TaskID
	ReleaseID  *core.ReleaseID
	PathScopes []string
	Question   string
	Context    string
	Priority   Priority
}

// ListInput filters questions in a project.
type ListInput struct {
	ProjectID core.ProjectID
	Status    *Status
	ReleaseID *core.ReleaseID
}

// ResolveInput describes the ADR that resolves a question.
type ResolveInput struct {
	QuestionID   core.QuestionID
	Decision     string
	Consequences string
}

// Resolution is the resolved question and the accepted ADR it produced.
type Resolution struct {
	Question Question
	Decision decision.Decision
}

// Create records an open question.
func (s *Service) Create(ctx context.Context, input CreateInput) (Question, error) {
	if !input.ProjectID.Valid() {
		return Question{}, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	text := strings.TrimSpace(input.Question)
	if text == "" {
		return Question{}, fmt.Errorf("%w: question is required", core.ErrInvalidInput)
	}

	priority := input.Priority
	if priority == "" {
		priority = PriorityMedium
	}
	if !priority.Valid() {
		return Question{}, fmt.Errorf("%w: invalid question priority %q", core.ErrInvalidInput, priority)
	}

	scopes, err := pathscope.Normalize(input.PathScopes)
	if err != nil {
		return Question{}, err
	}

	if input.TaskID != nil {
		if !input.TaskID.Valid() {
			return Question{}, fmt.Errorf("%w: task id is invalid", core.ErrInvalidInput)
		}
		if s.tasks == nil {
			return Question{}, fmt.Errorf("task lookup is not configured")
		}
		anchor, err := s.tasks.Get(ctx, *input.TaskID)
		if err != nil {
			return Question{}, fmt.Errorf("load task anchor: %w", err)
		}
		if anchor.ProjectID != input.ProjectID {
			return Question{}, fmt.Errorf("%w: task anchor belongs to another project", core.ErrInvalidInput)
		}
	}
	if input.ReleaseID != nil {
		if !input.ReleaseID.Valid() {
			return Question{}, fmt.Errorf("%w: release id is invalid", core.ErrInvalidInput)
		}
		if s.releases == nil {
			return Question{}, fmt.Errorf("release lookup is not configured")
		}
		anchor, err := s.releases.Get(ctx, *input.ReleaseID)
		if err != nil {
			return Question{}, fmt.Errorf("load release anchor: %w", err)
		}
		if anchor.ProjectID != input.ProjectID {
			return Question{}, fmt.Errorf("%w: release anchor belongs to another project", core.ErrInvalidInput)
		}
	}

	now := s.clock.Now()
	created, err := s.repo.Create(ctx, Question{
		ProjectID:  input.ProjectID,
		TaskID:     input.TaskID,
		ReleaseID:  cloneReleaseID(input.ReleaseID),
		PathScopes: scopes,
		Question:   text,
		Context:    strings.TrimSpace(input.Context),
		Priority:   priority,
		Status:     StatusOpen,
		CreatedAt:  now,
		UpdatedAt:  now,
	})
	if err != nil {
		return Question{}, fmt.Errorf("create question: %w", err)
	}
	s.onChange.Notify(ctx, created.ProjectID)
	return created, nil
}

// Get returns a single question.
func (s *Service) Get(ctx context.Context, id core.QuestionID) (Question, error) {
	if !id.Valid() {
		return Question{}, fmt.Errorf("%w: question id is required", core.ErrInvalidInput)
	}
	found, err := s.repo.Get(ctx, id)
	if err != nil {
		return Question{}, fmt.Errorf("get question: %w", err)
	}
	return found, nil
}

// GetByNumber resolves a project-local question number.
func (s *Service) GetByNumber(ctx context.Context, projectID core.ProjectID, number core.QuestionNumber) (Question, error) {
	if !projectID.Valid() {
		return Question{}, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	if !number.Valid() {
		return Question{}, fmt.Errorf("%w: question number is required", core.ErrInvalidInput)
	}
	found, err := s.repo.GetByNumber(ctx, projectID, number)
	if err != nil {
		return Question{}, fmt.Errorf("get question %s: %w", number, err)
	}
	return found, nil
}

// List returns questions for a project, optionally filtered by status.
func (s *Service) List(ctx context.Context, input ListInput) ([]Question, error) {
	if !input.ProjectID.Valid() {
		return nil, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	if input.Status != nil && !input.Status.Valid() {
		return nil, fmt.Errorf("%w: invalid question status %q", core.ErrInvalidInput, *input.Status)
	}
	if input.ReleaseID != nil && !input.ReleaseID.Valid() {
		return nil, fmt.Errorf("%w: release id is invalid", core.ErrInvalidInput)
	}

	questions, err := s.repo.List(ctx, input.ProjectID, input.Status)
	if err != nil {
		return nil, fmt.Errorf("list questions: %w", err)
	}
	if input.ReleaseID == nil {
		return questions, nil
	}

	filtered := make([]Question, 0, len(questions))
	for _, candidate := range questions {
		if candidate.ReleaseID != nil && *candidate.ReleaseID == *input.ReleaseID {
			filtered = append(filtered, candidate)
		}
	}
	return filtered, nil
}

// Resolve promotes an open question into an accepted ADR and links it back.
func (s *Service) Resolve(ctx context.Context, input ResolveInput) (Resolution, error) {
	if !input.QuestionID.Valid() {
		return Resolution{}, fmt.Errorf("%w: question id is required", core.ErrInvalidInput)
	}
	chosen := strings.TrimSpace(input.Decision)
	if chosen == "" {
		return Resolution{}, fmt.Errorf("%w: decision is required", core.ErrInvalidInput)
	}

	if runner, ok := s.repo.(interface {
		WithinResolution(context.Context, core.Clock, func(Repository, DecisionPromoter) error) error
	}); ok {
		var result Resolution
		err := runner.WithinResolution(ctx, s.clock, func(repo Repository, decisions DecisionPromoter) error {
			inner := *s
			inner.repo, inner.decisions, inner.onChange = repo, decisions, nil
			var err error
			result, err = inner.resolve(ctx, input, chosen)
			return err
		})
		if err != nil {
			return Resolution{}, err
		}
		s.onChange.Notify(ctx, result.Question.ProjectID)
		return result, nil
	}
	return s.resolve(ctx, input, chosen)
}

func (s *Service) resolve(ctx context.Context, input ResolveInput, chosen string) (Resolution, error) {
	current, err := s.repo.Get(ctx, input.QuestionID)
	if err != nil {
		return Resolution{}, fmt.Errorf("load question: %w", err)
	}
	if current.Status != StatusOpen {
		return Resolution{}, fmt.Errorf("%w: question %s is %s", core.ErrInvalidTransition, current.Number, current.Status)
	}
	if current.ResolutionDecisionID != nil {
		return Resolution{}, fmt.Errorf("%w: question %s already has a resolution", core.ErrConflict, current.Number)
	}
	if s.decisions == nil {
		return Resolution{}, fmt.Errorf("decision promoter is not configured")
	}

	promoted, err := s.decisions.CreateAccepted(ctx, decision.CreateInput{
		ProjectID:    current.ProjectID,
		Title:        current.Question,
		Context:      current.Context,
		Decision:     chosen,
		Consequences: strings.TrimSpace(input.Consequences),
		PathScopes:   current.PathScopes,
	})
	if err != nil {
		return Resolution{}, fmt.Errorf("promote question to decision: %w", err)
	}

	resolved, err := s.repo.Resolve(ctx, input.QuestionID, promoted.ID, s.clock.Now())
	if err != nil {
		return Resolution{}, fmt.Errorf("resolve question: %w", err)
	}
	s.onChange.Notify(ctx, resolved.ProjectID)
	return Resolution{Question: resolved, Decision: promoted}, nil
}

// Matching returns open questions anchored to the task or its release, or
// unanchored questions with overlapping scopes. Unanchored unscoped questions
// are project-wide.
func (s *Service) Matching(ctx context.Context, projectID core.ProjectID, taskID core.TaskID, releaseID *core.ReleaseID, scopes []string) ([]Question, error) {
	if !projectID.Valid() {
		return nil, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}

	open := StatusOpen
	questions, err := s.repo.List(ctx, projectID, &open)
	if err != nil {
		return nil, fmt.Errorf("list open questions: %w", err)
	}

	matches := make([]Question, 0)
	for _, candidate := range questions {
		if candidate.TaskID != nil {
			if taskID.Valid() && *candidate.TaskID == taskID {
				matches = append(matches, candidate)
			}
			continue
		}
		if candidate.ReleaseID != nil {
			if releaseID != nil && *candidate.ReleaseID == *releaseID {
				matches = append(matches, candidate)
			}
			continue
		}
		if len(candidate.PathScopes) == 0 || pathscope.Overlaps(candidate.PathScopes, scopes) {
			matches = append(matches, candidate)
		}
	}
	return matches, nil
}

// CriticalOpenForRelease returns open critical questions that block a release
// cut.
func (s *Service) CriticalOpenForRelease(ctx context.Context, projectID core.ProjectID, releaseID core.ReleaseID) ([]release.Blocker, error) {
	if !projectID.Valid() {
		return nil, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	if !releaseID.Valid() {
		return nil, fmt.Errorf("%w: release id is required", core.ErrInvalidInput)
	}

	questions, err := s.repo.CriticalOpenForRelease(ctx, projectID, releaseID)
	if err != nil {
		return nil, fmt.Errorf("find release blockers: %w", err)
	}

	blockers := make([]release.Blocker, 0, len(questions))
	for _, q := range questions {
		blockers = append(blockers, release.Blocker{
			QuestionID:     q.ID,
			TaskID:         cloneTaskID(q.TaskID),
			Question:       q.Question,
			QuestionNumber: q.Number,
			TaskNumber:     cloneTaskNumber(q.TaskNumber),
		})
	}
	return blockers, nil
}

func cloneReleaseID(value *core.ReleaseID) *core.ReleaseID {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneTaskID(value *core.TaskID) *core.TaskID {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneTaskNumber(value *core.TaskNumber) *core.TaskNumber {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}
