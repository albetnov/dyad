package question

import (
	"context"
	"fmt"
	"strings"

	"github.com/albetnov/dyad/internal/core"
	"github.com/albetnov/dyad/internal/decision"
	"github.com/albetnov/dyad/internal/pathscope"
	"github.com/albetnov/dyad/internal/task"
)

// TaskLookup resolves task anchors for questions.
type TaskLookup interface {
	Get(ctx context.Context, id core.TaskID) (task.Task, error)
}

// DecisionPromoter creates accepted ADRs for resolved questions.
type DecisionPromoter interface {
	CreateAccepted(ctx context.Context, input decision.CreateInput) (decision.Decision, error)
}

// Service implements question use cases.
type Service struct {
	repo      Repository
	tasks     TaskLookup
	decisions DecisionPromoter
	clock     core.Clock
}

// NewService constructs a question service.
func NewService(repo Repository, tasks TaskLookup, decisions DecisionPromoter, clock core.Clock) *Service {
	if clock == nil {
		clock = core.SystemClock{}
	}
	return &Service{repo: repo, tasks: tasks, decisions: decisions, clock: clock}
}

// CreateInput describes a new open question.
type CreateInput struct {
	ProjectID  core.ProjectID
	TaskID     *core.TaskID
	PathScopes []string
	Question   string
	Context    string
	Priority   Priority
}

// ListInput filters questions in a project.
type ListInput struct {
	ProjectID core.ProjectID
	Status    *Status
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

	now := s.clock.Now()
	created, err := s.repo.Create(ctx, Question{
		ProjectID:  input.ProjectID,
		TaskID:     input.TaskID,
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

// List returns questions for a project, optionally filtered by status.
func (s *Service) List(ctx context.Context, input ListInput) ([]Question, error) {
	if !input.ProjectID.Valid() {
		return nil, fmt.Errorf("%w: project id is required", core.ErrInvalidInput)
	}
	if input.Status != nil && !input.Status.Valid() {
		return nil, fmt.Errorf("%w: invalid question status %q", core.ErrInvalidInput, *input.Status)
	}

	questions, err := s.repo.List(ctx, input.ProjectID, input.Status)
	if err != nil {
		return nil, fmt.Errorf("list questions: %w", err)
	}
	return questions, nil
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

	current, err := s.repo.Get(ctx, input.QuestionID)
	if err != nil {
		return Resolution{}, fmt.Errorf("load question: %w", err)
	}
	if current.Status != StatusOpen {
		return Resolution{}, fmt.Errorf("%w: question %s is %s", core.ErrInvalidTransition, current.ID, current.Status)
	}
	if current.ResolutionDecisionID != nil {
		return Resolution{}, fmt.Errorf("%w: question %s already has a resolution", core.ErrConflict, current.ID)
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
	return Resolution{Question: resolved, Decision: promoted}, nil
}

// Matching returns open questions anchored to the task or relevant path scopes.
func (s *Service) Matching(ctx context.Context, projectID core.ProjectID, taskID core.TaskID, taskPathScopes []string) ([]Question, error) {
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
		if candidate.TaskID != nil && taskID.Valid() && *candidate.TaskID == taskID {
			matches = append(matches, candidate)
			continue
		}
		if candidate.TaskID == nil && len(candidate.PathScopes) == 0 {
			matches = append(matches, candidate)
			continue
		}
		if pathscope.Overlaps(candidate.PathScopes, taskPathScopes) {
			matches = append(matches, candidate)
		}
	}
	return matches, nil
}
